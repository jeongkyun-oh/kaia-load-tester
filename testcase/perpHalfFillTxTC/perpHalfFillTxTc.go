package perpHalfFillTxTC

import (
	"log"
	"math/big"
	"math/rand"
	"sync/atomic"

	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
	"github.com/kaiachain/kaia-load-tester/klayslave/clipool"
	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
	"github.com/myzhan/boomer"
)

const Name = "perpHalfFillTxTC"

// Perp order TimeInForce (see core/types dex_perp.go). GTC lets taker orders cross
// and execute; POST-only would reject them, so it is not used here.
const tifGTC = uint8(0)

// Perp order side (see core/types dex_perp.go).
const (
	sideBuy  = uint8(0)
	sideSell = uint8(1)
)

// Order role: half of the orders rest as makers, half cross as takers.
const (
	roleMaker = 0
	roleTaker = 1
)

var (
	endPoint string
	nAcc     int
	accGrp   []*account.Account
	cliPool  clipool.ClientPool

	cursor uint32
)

func Init(accs []*account.Account, endpoint string, _ *big.Int) {
	endPoint = endpoint

	cliCreate := func() any {
		c, err := ethclient.Dial(endPoint)
		if err != nil {
			log.Fatalf("Failed to connect RPC: %v", err)
		}
		return c
	}

	cliPool.Init(1000, 3000, cliCreate)

	accGrp = append(accGrp, accs...)

	nAcc = len(accGrp)
}

// Run maintains a two-level book around the (tick-aligned) reference price:
//
//	LOW  = ref - tick   HIGH = ref + tick
//
// A maker posts on the passive side (buy@LOW, sell@HIGH) and rests; a taker posts on
// the aggressive side (buy@HIGH, sell@LOW) and crosses whatever resting maker sits on
// the opposite edge (canMatchLimit: BUY crosses when price>=ask, SELL when price<=bid).
// Role is a 50/50 coin flip, so on average half the orders trade and half rest as makers.
//
// Each account is pinned to a single side (even index = BUY-only, odd index = SELL-only).
// A match requires opposite sides, so an account can never cross its own resting order;
// this makes self-trades impossible, so the node never rejects one. Needs >= 2 accounts
// for takers to find opposite-side liquidity.
func Run() {
	cli := cliPool.Alloc().(*ethclient.Client)
	defer cliPool.Free(cli)

	var (
		idx      = atomic.AddUint32(&cursor, 1) % uint32(nAcc)
		from     = accGrp[idx]
		quantity = perpcommon.ScaleUp(1)
		side     = accountSide(idx)
		role     = rand.Intn(2)
		m        = perpcommon.Pick()
		marketId = m.ID
		low      = m.Low()
		high     = m.High()
		price    *big.Int
	)

	switch {
	case role == roleMaker && side == sideBuy: // passive bid, rests below the ask
		price = low
	case role == roleMaker && side == sideSell: // passive ask, rests above the bid
		price = high
	case role == roleTaker && side == sideBuy: // lifts the resting ask at HIGH
		price = high
	default: // roleTaker && sideSell: hits the resting bid at LOW
		price = low
	}

	start := boomer.Now()
	tx, err := from.GenNewPerpOrderTx(marketId, side, price, quantity, tifGTC)
	if err != nil {
		log.Printf("Failed to generate perp order tx: error=%v, marketId=%d, side=%d, role=%d, price=%s, quantity=%s",
			err, marketId, side, role, price.String(), quantity.String())
		return
	}
	_, err = from.SendTx(cli, tx)
	elapsed := boomer.Now() - start
	if err != nil {
		log.Printf("Failed to send perp order tx: error=%v, marketId=%d, side=%d, role=%d, price=%s, quantity=%s\n",
			err, marketId, side, role, price.String(), quantity.String())
		boomer.RecordFailure("http", "SendHalfFillPerpOrderTx"+" to "+endPoint, elapsed, err.Error())
		return
	}

	boomer.RecordSuccess("http", "SendHalfFillPerpOrderTx"+" to "+endPoint, elapsed, int64(10))
}

// accountSide pins an account (by its slot index) to a single order side: even
// indices trade BUY-only, odd indices SELL-only. Because a match needs opposite
// sides, an account never crosses its own order, so no self-trade is ever generated.
func accountSide(idx uint32) uint8 {
	if idx%2 == 0 {
		return sideBuy
	}
	return sideSell
}
