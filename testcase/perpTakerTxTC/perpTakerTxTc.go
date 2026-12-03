package perpTakerTxTC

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

const Name = "perpTakerTxTC"

// Perp order TimeInForce (see core/types dex_perp.go). Taker types only: GTC crosses
// and rests the remainder, IOC crosses and cancels the remainder, MARKET takes at best
// price. POST (2) is maker-only and intentionally excluded.
const (
	tifGTC    = uint8(0)
	tifIOC    = uint8(1)
	tifMarket = uint8(3)
)

// takerTifs is the set of order types this TC randomly chooses from each Run.
// A sweep leaves GTC out: its remainder would rest past the touch and shift
// the levels every other perp TC prices against.
var (
	takerTifs = []uint8{tifGTC, tifIOC, tifMarket}
	sweepTifs = []uint8{tifIOC, tifMarket}
)

// Size is the units of each taker order and SweepTicks how many ticks past
// the touch it may fill (0 = the touch only), capped at the deepest level
// perpcommon.RestBook rests at. Set them during setup, before Run.
var (
	Size       int64 = 1
	SweepTicks int64
)

// Perp order side (see core/types dex_perp.go).
const (
	sideBuy  = uint8(0)
	sideSell = uint8(1)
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

// takerPrice crosses the touch: a taker BUY posts one tick ABOVE the aligned
// reference (lifting a resting ask there), a taker SELL one tick BELOW (hitting a
// resting bid). This is the opposite of the maker (perpNoTradeTxTC) convention.
// ticks > 0 reaches that many ticks further into the resting side, up to the
// deepest level RestBook fills.
func takerPrice(m perpcommon.Market, side uint8, ticks int64) *big.Int {
	ticks = min(ticks, 1+m.BookLevels())
	if side == sideBuy {
		return m.RestingPrice(sideSell, ticks)
	}
	return m.RestingPrice(sideBuy, ticks)
}

func Run() {
	if nAcc == 0 {
		return
	}
	cli := cliPool.Alloc().(*ethclient.Client)
	defer cliPool.Free(cli)

	from := accGrp[atomic.AddUint32(&cursor, 1)%uint32(nAcc)]
	side := uint8(rand.Intn(2))
	tifs := takerTifs
	if SweepTicks > 0 {
		tifs = sweepTifs
	}
	tif := tifs[rand.Intn(len(tifs))]
	m := perpcommon.Pick()
	marketId := m.ID
	price := takerPrice(m, side, SweepTicks)
	quantity := perpcommon.ScaleUp(Size)

	start := boomer.Now()
	tx, err := from.GenNewPerpOrderTx(marketId, side, price, quantity, tif)
	if err != nil {
		log.Printf("Failed to generate perp taker tx: error=%v, marketId=%d, side=%d, tif=%d, price=%s, quantity=%s",
			err, marketId, side, tif, price.String(), quantity.String())
		return
	}
	_, err = from.SendTx(cli, tx)
	elapsed := boomer.Now() - start
	if err != nil {
		log.Printf("Failed to send perp taker tx: error=%v, marketId=%d, side=%d, tif=%d, price=%s, quantity=%s\n",
			err, marketId, side, tif, price.String(), quantity.String())
		boomer.RecordFailure("http", "SendPerpTakerTxTC to "+endPoint, elapsed, err.Error())
		return
	}
	boomer.RecordSuccess("http", "SendPerpTakerTxTC to "+endPoint, elapsed, int64(10))
}
