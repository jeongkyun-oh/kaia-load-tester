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
var takerTifs = []uint8{tifGTC, tifIOC, tifMarket}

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
func takerPrice(m perpcommon.Market, side uint8) *big.Int {
	if side == sideBuy {
		return m.High()
	}
	return m.Low()
}

func Run() {
	if nAcc == 0 {
		return
	}
	cli := cliPool.Alloc().(*ethclient.Client)
	defer cliPool.Free(cli)

	from := accGrp[atomic.AddUint32(&cursor, 1)%uint32(nAcc)]
	side := uint8(rand.Intn(2))
	tif := takerTifs[rand.Intn(len(takerTifs))]
	m := perpcommon.Pick()
	marketId := m.ID
	price := takerPrice(m, side)
	quantity := perpcommon.ScaleUp(1)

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
