// Package perpCancelAllTxTC places resting perp orders until the account holds
// Batch of them, then cancels them all across every market at once (0x43,
// marketId 0).
package perpCancelAllTxTC

import "github.com/kaiachain/kaia-load-tester/testcase/perpcommon"

const Name = "perpCancelAllTxTC"

// Batch is how many tracked orders an account accumulates before a CancelAll.
var Batch = 8

var Init = perpcommon.Init

func Run() {
	from := perpcommon.Next()
	if !perpcommon.TakeAll(from.GetAddress(), Batch) {
		perpcommon.PlaceTracked(from)
		return
	}
	tx, err := from.GenPerpCancelAllTx(0)
	perpcommon.Send("SendPerpCancelAllTx", from, tx, err)
}
