// Package perpcommon holds what the perp TCs share: the markets they trade
// (weighted, so one flag spreads a fixed total load over 1..N markets), the
// two price levels every market rests and crosses at, and a tracker of the
// resting orders the cancel / modify / cancel-all TCs place and then consume.
package perpcommon

import (
	"log"
	"math/big"
	"math/rand"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
	"github.com/kaiachain/kaia-load-tester/klayslave/clipool"
	"github.com/myzhan/boomer"
)

// Perp order sides and time-in-force values (see core/types dex_perp.go).
const (
	SideBuy  = uint8(0)
	SideSell = uint8(1)

	TifGTC    = uint8(0)
	TifIOC    = uint8(1)
	TifPost   = uint8(2)
	TifMarket = uint8(3)
)

// Market is one pre-registered perp market and its share of the perp load.
type Market struct {
	ID     uint64
	Ref    *big.Int // reference (~mark) price, 18 decimals
	Tick   *big.Int // price tick, 18 decimals
	Weight int
}

var (
	markets     = []Market{{ID: 1, Ref: ScaleUp(100), Tick: ScaleUp(1), Weight: 1}}
	totalWeight = 1
)

// SetMarkets replaces the market list. Call once during setup, before any Run.
func SetMarkets(ms []Market) {
	if len(ms) == 0 {
		return
	}
	markets, totalWeight = ms, 0
	for _, m := range ms {
		totalWeight += m.Weight
	}
}

// Markets returns the configured markets.
func Markets() []Market { return markets }

// Lookup returns the configured market with the given id.
func Lookup(id uint64) (Market, bool) {
	for _, m := range markets {
		if m.ID == id {
			return m, true
		}
	}
	return Market{}, false
}

// Pick returns a market chosen by weight.
func Pick() Market {
	n := rand.Intn(totalWeight)
	for _, m := range markets {
		if n < m.Weight {
			return m
		}
		n -= m.Weight
	}
	return markets[len(markets)-1]
}

func (m Market) aligned() *big.Int { return m.Away(0) }

// Low is one tick below the tick-aligned reference: where makers bid and
// taker sells cross.
func (m Market) Low() *big.Int { return new(big.Int).Sub(m.aligned(), m.Tick) }

// High is one tick above the tick-aligned reference: where makers ask and
// taker buys cross.
func (m Market) High() *big.Int { return new(big.Int).Add(m.aligned(), m.Tick) }

// RestingPrice is a non-crossing maker price k ticks away from the touch
// (k=0 is Low for a buy, High for a sell). A buy never goes below one tick.
func (m Market) RestingPrice(side uint8, k int64) *big.Int {
	off := new(big.Int).Mul(m.Tick, big.NewInt(k))
	if side == SideBuy {
		p := new(big.Int).Sub(m.Low(), off)
		if p.Cmp(m.Tick) < 0 {
			return new(big.Int).Set(m.Tick)
		}
		return p
	}
	return new(big.Int).Add(m.High(), off)
}

func ScaleUp(x int64) *big.Int {
	return new(big.Int).Mul(big.NewInt(x), big.NewInt(1e18))
}

// Order is a resting order a TC placed and may later cancel or modify. Its ID
// is the tx hash of the order (or of the modify that last replaced it).
type Order struct {
	Market uint64
	Side   uint8
	ID     common.Hash
	At     time.Time
}

// maxTracked bounds the orders remembered per account; older ones stay on the
// book, they are just no longer cancel candidates.
const maxTracked = 256

// MinAge keeps a just-sent order out of reach until it has likely been
// included: a cancel or modify of an order the node has not seen is rejected.
var MinAge = 2 * time.Second

var (
	trackMu sync.Mutex
	tracked = map[common.Address][]Order{}
)

func Track(owner common.Address, o Order) {
	trackMu.Lock()
	defer trackMu.Unlock()
	os := append(tracked[owner], o)
	if len(os) > maxTracked {
		os = os[len(os)-maxTracked:]
	}
	tracked[owner] = os
}

// TakeOldest removes and returns the owner's oldest order placed at least
// MinAge ago.
func TakeOldest(owner common.Address) (Order, bool) {
	trackMu.Lock()
	defer trackMu.Unlock()
	os := tracked[owner]
	if len(os) == 0 || time.Since(os[0].At) < MinAge {
		return Order{}, false
	}
	tracked[owner] = os[1:]
	return os[0], true
}

// TakeAll forgets every order of the owner once it holds at least n, and
// reports whether it did.
func TakeAll(owner common.Address, n int) bool {
	trackMu.Lock()
	defer trackMu.Unlock()
	if len(tracked[owner]) < n {
		return false
	}
	delete(tracked, owner)
	return true
}

// TriggerBudget is how many of the node's 100 per-account trigger slots the
// trigger TCs keep live per account; at the budget they cancel their oldest
// placement instead of adding one.
var TriggerBudget = 90

type trigger struct {
	Order
	slots int
}

var triggers = map[common.Address][]trigger{}

// TrackTrigger records a placement holding slots of the owner's trigger cap.
func TrackTrigger(owner common.Address, o Order, slots int) {
	trackMu.Lock()
	defer trackMu.Unlock()
	triggers[owner] = append(triggers[owner], trigger{o, slots})
}

// triggerSlots is how many trigger slots the owner's tracked placements hold.
func triggerSlots(owner common.Address) int {
	trackMu.Lock()
	defer trackMu.Unlock()
	n := 0
	for _, t := range triggers[owner] {
		n += t.slots
	}
	return n
}

// EvictTrigger removes and returns the owner's oldest placement if adding
// slots more would exceed TriggerBudget and it is at least MinAge old.
func EvictTrigger(owner common.Address, slots int) (Order, bool) {
	trackMu.Lock()
	defer trackMu.Unlock()
	ts, used := triggers[owner], 0
	for _, t := range ts {
		used += t.slots
	}
	if used+slots <= TriggerBudget || len(ts) == 0 || time.Since(ts[0].At) < MinAge {
		return Order{}, false
	}
	triggers[owner] = ts[1:]
	return ts[0].Order, true
}

// RunTrigger is the Run body of the trigger TCs: at the account's budget it
// cancels its oldest trigger placement, otherwise it sends the one gen builds
// (gen fills Market and Side; the ID is the tx hash) and tracks its slots.
func RunTrigger(name string, from *account.Account, slots int, gen func() (Order, *types.Transaction, error)) {
	if o, ok := EvictTrigger(from.GetAddress(), slots); ok {
		tx, err := from.GenPerpCancelTx(o.Market, o.ID)
		Send("SendPerpCancelTx", from, tx, err)
		return
	}
	o, tx, err := gen()
	if Send(name, from, tx, err) {
		o.ID, o.At = tx.Hash(), time.Now()
		TrackTrigger(from.GetAddress(), o, slots)
	}
}

// fedBps is how far (bps) the oracle shock has walked prices from the
// references (RunOracle keeps it, feeding or only following); every price
// here follows it, so orders stay inside the price band through a shock.
var fedBps atomic.Int64

// Away is the tick-aligned price bps basis points from the reference as the
// feeder has moved it (negative bps is below it).
func (m Market) Away(bps int64) *big.Int {
	p := new(big.Int).Mul(m.Ref, big.NewInt(10000+fedBps.Load()+bps))
	p.Div(p, big.NewInt(10000))
	return p.Mul(p.Div(p, m.Tick), m.Tick)
}

// FarBps is a random distance of 2-8% from the reference: far enough that a
// trigger placed there rests without firing while the mark stays near it.
func FarBps() int64 { return 200 + rand.Int63n(600) }

// Shared sender state for the TCs built on this package.
var (
	initOnce sync.Once
	endPoint string
	accGrp   []*account.Account
	cliPool  clipool.ClientPool
	cursor   uint32
)

// Init is the ExtendedTask Init for TCs built on this package; every such TC
// shares one account list and client pool, so calling it repeatedly is fine.
func Init(accs []*account.Account, endpoint string, _ *big.Int) {
	initOnce.Do(func() {
		endPoint = endpoint
		cliPool.Init(1000, 3000, func() any {
			c, err := ethclient.Dial(endPoint)
			if err != nil {
				log.Fatalf("Failed to connect RPC: %v", err)
			}
			return c
		})
		accGrp = append(accGrp, accs...)
	})
}

// Next returns the next account round-robin.
func Next() *account.Account {
	return accGrp[atomic.AddUint32(&cursor, 1)%uint32(len(accGrp))]
}

// Send sends a generated tx and records the outcome under name in the boomer
// stats. It reports whether the send succeeded.
func Send(name string, from *account.Account, tx *types.Transaction, genErr error) bool {
	if genErr != nil {
		log.Printf("%s: generate tx: %v", name, genErr)
		return false
	}
	cli := cliPool.Alloc().(*ethclient.Client)
	defer cliPool.Free(cli)
	start := boomer.Now()
	_, err := from.SendTx(cli, tx)
	elapsed := boomer.Now() - start
	if err != nil {
		log.Printf("%s: send tx from %s: %v", name, from.GetAddress().Hex(), err)
		boomer.RecordFailure("http", name+" to "+endPoint, elapsed, err.Error())
		return false
	}
	boomer.RecordSuccess("http", name+" to "+endPoint, elapsed, int64(10))
	return true
}

// PlaceResting posts a 1-unit POST-only order k ticks behind the touch of a
// weighted market. k=0 rests at the touch, where takers cross it.
func PlaceResting(from *account.Account, k int64) (Order, bool) {
	m := Pick()
	side := uint8(rand.Intn(2))
	tx, err := from.GenNewPerpOrderTx(m.ID, side, m.RestingPrice(side, k), ScaleUp(1), TifPost)
	if !Send("SendNewPerpOrderTx", from, tx, err) {
		return Order{}, false
	}
	return Order{Market: m.ID, Side: side, ID: tx.Hash(), At: time.Now()}, true
}

// PlaceTracked rests an order one tick behind the touch, out of reach of the
// taker TCs (which cross only at the touch), and tracks it as a cancel /
// modify / cancel-all candidate.
func PlaceTracked(from *account.Account) {
	if o, ok := PlaceResting(from, 1); ok {
		Track(from.GetAddress(), o)
	}
}
