// Package perpSetLeverageTxTC sets a random 1-10x leverage (0x45) on a
// weighted market. The node refuses a change at ingress while the account
// has open orders in that market, so in a mix with resting-order TCs most
// sends fail; run it alone or on markets the other TCs leave empty.
package perpSetLeverageTxTC

import (
	"math/rand"

	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

const Name = "perpSetLeverageTxTC"

var Init = perpcommon.Init

// MaxLeverage bounds the random leverage; keep it within every market's max.
var MaxLeverage = 10

func Run() {
	from := perpcommon.Next()
	m := perpcommon.Pick()
	tx, err := from.GenPerpSetLeverageTx(m.ID, uint8(1+rand.Intn(MaxLeverage)))
	perpcommon.Send("SendPerpSetLeverageTx", from, tx, err)
}
