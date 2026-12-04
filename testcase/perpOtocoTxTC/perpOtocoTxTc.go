// Package perpOtocoTxTC places OTOCO batches (0x49): a POST entry resting one
// tick behind the touch with a TP and an SL child 2-8% away. Where the account
// holds a preloaded position the entry adds to it, since the engine drops
// children that would not close the current position on the account's next
// fill. Each batch holds two of the account's trigger slots; at
// perpcommon.TriggerBudget the oldest entry is cancelled instead.
package perpOtocoTxTC

import (
	"math/rand"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

const Name = "perpOtocoTxTC"

var Init = perpcommon.Init

const (
	tpslSL = uint8(0)
	tpslTP = uint8(1)
)

func Run() {
	from := perpcommon.Next()
	perpcommon.RunTrigger("SendPerpOtocoTx", from, 2, func() (perpcommon.Order, *types.Transaction, error) {
		m, side := perpcommon.Pick(), uint8(rand.Intn(2))
		for _, p := range perpcommon.PositionsOf(from.GetAddress()) {
			if p.Market == m.ID {
				side = perpcommon.SideSell
				if p.Long {
					side = perpcommon.SideBuy
				}
			}
		}
		tx, err := from.GenPerpTriggerBatchTx(m.ID, Batch(m, side))
		return perpcommon.Order{Market: m.ID, Side: side}, tx, err
	})
}

// Batch is an entry on side plus the TP and SL that would close it.
func Batch(m perpcommon.Market, side uint8) []*types.PerpTriggerBatchEntry {
	up, down := m.Away(perpcommon.FarBps()), m.Away(-perpcommon.FarBps())
	tp, sl := up, down // long: take profit above, stop below
	if side == perpcommon.SideSell {
		tp, sl = down, up
	}
	return []*types.PerpTriggerBatchEntry{
		{Side: side, Price: m.RestingPrice(side, 1), Quantity: perpcommon.ScaleUp(1), TimeInForce: perpcommon.TifPost},
		{Side: 1 - side, Price: tp, TriggerPrice: tp, TpslType: tpslTP, IsReduceOnly: true},
		{Side: 1 - side, Price: sl, TriggerPrice: sl, TpslType: tpslSL, IsReduceOnly: true},
	}
}
