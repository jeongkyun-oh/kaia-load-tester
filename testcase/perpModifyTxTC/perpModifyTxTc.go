// Package perpModifyTxTC reprices the oldest resting perp order this family of
// TCs placed for the account (0x4A) to 1-4 ticks behind the touch, or places
// one when none is old enough. The modified order keeps resting under the modify tx's hash, so it
// is tracked again under that ID.
package perpModifyTxTC

import (
	"math/rand"
	"time"

	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

const Name = "perpModifyTxTC"

var Init = perpcommon.Init

func Run() {
	from := perpcommon.Next()
	o, ok := perpcommon.TakeOldest(from.GetAddress())
	if !ok {
		perpcommon.PlaceTracked(from)
		return
	}
	m, found := perpcommon.Lookup(o.Market)
	if !found {
		return
	}
	price := m.RestingPrice(o.Side, 1+rand.Int63n(4))
	tx, err := from.GenPerpModifyTx(o.Market, o.ID, price)
	if perpcommon.Send("SendPerpModifyTx", from, tx, err) {
		o.ID, o.At = tx.Hash(), time.Now()
		perpcommon.Track(from.GetAddress(), o)
	}
}
