// Package perpCancelTxTC cancels the oldest resting perp order this family of
// TCs placed for the account (0x42), or places one (one tick behind the touch)
// when none is old enough. Without other perp TCs, place and cancel alternate.
package perpCancelTxTC

import "github.com/kaiachain/kaia-load-tester/testcase/perpcommon"

const Name = "perpCancelTxTC"

var Init = perpcommon.Init

func Run() {
	from := perpcommon.Next()
	o, ok := perpcommon.TakeOldest(from.GetAddress())
	if !ok {
		perpcommon.PlaceTracked(from)
		return
	}
	tx, err := from.GenPerpCancelTx(o.Market, o.ID)
	perpcommon.Send("SendPerpCancelTx", from, tx, err)
}
