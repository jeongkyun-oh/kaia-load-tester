package perpcommon

import (
	"context"
	"fmt"
	"log"
	"math/big"
	"math/rand"
	"sync"
	"time"

	"github.com/ethereum/go-ethereum/accounts/abi/bind"
	"github.com/ethereum/go-ethereum/common"
	perptypes "github.com/ethereum/go-ethereum/core/perp/v1/types"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
)

// Position is an open position an account was given during setup.
type Position struct {
	Market uint64
	Long   bool
}

// positions is written once by OpenPositions, before any Run.
var positions = map[common.Address][]Position{}

// PositionsOf returns the positions OpenPositions gave the account.
func PositionsOf(owner common.Address) []Position { return positions[owner] }

// preloadParallel bounds the accounts driven at once during setup.
const preloadParallel = 64

// PositionSize is the units of each preloaded position: large against the
// TCs' 1-unit orders, so their fills rarely close or flip it.
var PositionSize int64 = 100

// OpenPositions gives accounts a PositionSize position in each of the first n
// markets: the even-indexed half bids at the tick-aligned reference, which no
// TC rests at and which outbids the TCs' Low, and the odd half sells into
// those bids. Sides are read back from the fills, so an order that matched
// someone else's liquidity is still accounted for; makers left unfilled have
// their orders cancelled.
func OpenPositions(cli *ethclient.Client, accs []*account.Account, n int) error {
	if n > len(markets) {
		return fmt.Errorf("perp positions: %d markets requested, %d configured", n, len(markets))
	}
	ms := markets[:n]
	var makers, takers []*account.Account
	for i := 0; i+1 < len(accs); i += 2 {
		makers, takers = append(makers, accs[i]), append(takers, accs[i+1])
	}

	place := func(side, tif uint8) func(*account.Account) ([]*types.Receipt, error) {
		return func(acc *account.Account) ([]*types.Receipt, error) {
			var txs []*types.Transaction
			for _, m := range ms {
				tx, err := acc.GenNewPerpOrderTx(m.ID, side, m.Away(0), ScaleUp(PositionSize), tif)
				if err == nil {
					_, err = acc.SendTx(cli, tx)
				}
				if err != nil {
					return nil, fmt.Errorf("market %d: %w", m.ID, err)
				}
				txs = append(txs, tx)
			}
			return waitAll(cli, txs)
		}
	}
	if _, err := forEach(makers, place(SideBuy, TifPost)); err != nil {
		return fmt.Errorf("perp positions: makers: %w", err)
	}
	receipts, err := forEach(takers, place(SideSell, TifIOC))
	if err != nil {
		return fmt.Errorf("perp positions: takers: %w", err)
	}

	net := map[common.Address]map[uint64]*big.Int{}
	add := func(a common.Address, mkt uint64, q *big.Int) {
		if net[a] == nil {
			net[a] = map[uint64]*big.Int{}
		}
		if net[a][mkt] == nil {
			net[a][mkt] = new(big.Int)
		}
		net[a][mkt].Add(net[a][mkt], q)
	}
	for _, r := range receipts {
		for _, l := range r.Logs {
			if l.Address != types.DexAddress || len(l.Topics) == 0 || l.Topics[0] != perptypes.TopicPerpTrades {
				continue
			}
			t, err := perptypes.DecodePerpTradeLog(l.Data)
			if err != nil {
				return fmt.Errorf("perp positions: decode fill: %w", err)
			}
			add(t.BuyerAddress, t.MarketID, t.Quantity)
			add(t.SellerAddress, t.MarketID, new(big.Int).Neg(t.Quantity))
		}
	}
	total := 0
	for _, acc := range accs {
		for _, m := range ms {
			if q := net[acc.GetAddress()][m.ID]; q != nil && q.Sign() != 0 {
				positions[acc.GetAddress()] = append(positions[acc.GetAddress()], Position{Market: m.ID, Long: q.Sign() > 0})
				total++
			}
		}
	}

	var unfilled []*account.Account
	for _, acc := range makers {
		if len(positions[acc.GetAddress()]) < n {
			unfilled = append(unfilled, acc)
		}
	}
	if _, err := forEach(unfilled, func(acc *account.Account) ([]*types.Receipt, error) {
		tx, err := acc.GenPerpCancelAllTx(0)
		if err == nil {
			_, err = acc.SendTx(cli, tx)
		}
		if err != nil {
			return nil, err
		}
		return waitAll(cli, []*types.Transaction{tx})
	}); err != nil {
		return fmt.Errorf("perp positions: cancel unfilled: %w", err)
	}
	log.Printf("Perp positions: %d open over %d account(s) x %d market(s); %d maker(s) left unfilled",
		total, len(accs), n, len(unfilled))
	return nil
}

// forEach runs fn on every account, preloadParallel at a time, and returns
// all receipts; it reports the first error.
func forEach(accs []*account.Account, fn func(*account.Account) ([]*types.Receipt, error)) ([]*types.Receipt, error) {
	var (
		mu       sync.Mutex
		all      []*types.Receipt
		firstErr error
		wg       sync.WaitGroup
		sem      = make(chan struct{}, preloadParallel)
	)
	for _, acc := range accs {
		acc := acc
		wg.Add(1)
		sem <- struct{}{}
		go func() {
			defer func() { <-sem; wg.Done() }()
			rs, err := fn(acc)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && firstErr == nil {
				firstErr = fmt.Errorf("%s: %w", acc.GetAddress().Hex(), err)
			}
			all = append(all, rs...)
		}()
	}
	wg.Wait()
	return all, firstErr
}

// waitAll waits for every tx to be mined and requires success.
func waitAll(cli *ethclient.Client, txs []*types.Transaction) ([]*types.Receipt, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	var rs []*types.Receipt
	for _, tx := range txs {
		r, err := bind.WaitMined(ctx, cli, tx)
		if err != nil {
			return nil, err
		}
		if r.Status != types.ReceiptStatusSuccessful {
			return nil, fmt.Errorf("tx %s failed", tx.Hash().Hex())
		}
		rs = append(rs, r)
	}
	return rs, nil
}

// planned is one setup order: gen builds its tx for the account it is planned on.
type planned struct {
	Order
	gen func(*account.Account) (*types.Transaction, error)
}

// sendPlans sends plans[i] from accs[i] in order, waits for every tx, and
// returns the orders placed with their IDs set and how many the engine
// refused (PerpFailedOrders entries in the receipts).
func sendPlans(cli *ethclient.Client, accs []*account.Account, plans [][]planned) (map[*account.Account][]Order, int, error) {
	idx := map[*account.Account]int{}
	for i, acc := range accs {
		idx[acc] = i
	}
	var mu sync.Mutex
	placed := map[*account.Account][]Order{}
	receipts, err := forEach(accs, func(acc *account.Account) ([]*types.Receipt, error) {
		var txs []*types.Transaction
		var os []Order
		for _, p := range plans[idx[acc]] {
			tx, err := p.gen(acc)
			if err == nil {
				_, err = acc.SendTx(cli, tx)
			}
			if err != nil {
				return nil, err
			}
			o := p.Order
			o.ID, o.At = tx.Hash(), time.Now()
			txs, os = append(txs, tx), append(os, o)
		}
		rs, err := waitAll(cli, txs)
		mu.Lock()
		placed[acc] = os
		mu.Unlock()
		return rs, err
	})
	refused := 0
	for _, r := range receipts {
		for _, l := range r.Logs {
			if l.Address == types.DexAddress && len(l.Topics) > 0 && l.Topics[0] == perptypes.TopicPerpFailedOrders {
				if fs, err := perptypes.DecodePerpFailedOrders(l.Data); err == nil {
					refused += len(fs)
				}
			}
		}
	}
	return placed, refused, err
}

const maxBookLevels = 100

// bookLevels is how many price levels per side RestBook spreads the market
// over: maxBookLevels, fewer on coarse ticks so the deepest stays within 5% of
// the reference (the price band is 10%).
func (m Market) bookLevels() int64 {
	n := new(big.Int).Div(m.Ref, m.Tick).Int64()/20 - 2
	return max(1, min(maxBookLevels, n))
}

// RestBook rests depth 1-unit POST orders on every market, alternating bids
// and asks over bookLevels levels from two ticks behind the touch, clear of
// the levels the TCs rest at (touch and one behind) and cross.
func RestBook(cli *ethclient.Client, accs []*account.Account, depth int) error {
	plans := make([][]planned, len(accs))
	g := 0
	for _, m := range markets {
		m := m
		for j := 0; j < depth; j++ {
			side, k := uint8(j%2), 2+int64(j/2)%m.bookLevels()
			plans[g%len(accs)] = append(plans[g%len(accs)], planned{Order{Market: m.ID, Side: side},
				func(acc *account.Account) (*types.Transaction, error) {
					return acc.GenNewPerpOrderTx(m.ID, side, m.RestingPrice(side, k), ScaleUp(1), TifPost)
				}})
			g++
		}
	}
	_, refused, err := sendPlans(cli, accs, plans)
	if err != nil {
		return fmt.Errorf("perp book: %w", err)
	}
	log.Printf("Perp book: rested %d order(s) per market over %d market(s); %d refused", depth, len(markets), refused)
	return nil
}

// RestTriggers places n entry triggers per market 2-8% from the reference,
// at most TriggerBudget per account, and tracks them so the trigger TCs
// rotate them out rather than overflow the node's per-account cap.
func RestTriggers(cli *ethclient.Client, accs []*account.Account, n int) error {
	if total := n * len(markets); total > TriggerBudget*len(accs) {
		return fmt.Errorf("perp triggers: %d triggers need %d accounts at %d each, have %d",
			total, (total+TriggerBudget-1)/TriggerBudget, TriggerBudget, len(accs))
	}
	plans := make([][]planned, len(accs))
	g := 0
	for _, m := range markets {
		m := m
		for j := 0; j < n; j++ {
			side, bps := uint8(rand.Intn(2)), FarBps()
			if rand.Intn(2) == 0 {
				bps = -bps
			}
			p := m.Away(bps)
			plans[g%len(accs)] = append(plans[g%len(accs)], planned{Order{Market: m.ID, Side: side},
				func(acc *account.Account) (*types.Transaction, error) {
					return acc.GenPerpTriggerTx(m.ID, side, p, ScaleUp(1), p)
				}})
			g++
		}
	}
	placed, refused, err := sendPlans(cli, accs, plans)
	if err != nil {
		return fmt.Errorf("perp triggers: %w", err)
	}
	for acc, os := range placed {
		for _, o := range os {
			TrackTrigger(acc.GetAddress(), o, 1)
		}
	}
	log.Printf("Perp triggers: placed %d per market over %d market(s); %d refused", n, len(markets), refused)
	return nil
}
