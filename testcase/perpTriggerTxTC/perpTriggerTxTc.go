// Package perpTriggerTxTC places standalone entry stop-limit orders (0x48)
// 2-8% away from the reference so they rest in the trigger book, and cancels
// an account's oldest one once it holds perpcommon.TriggerBudget of them.
package perpTriggerTxTC

import (
	"math/rand"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

const Name = "perpTriggerTxTC"

var Init = perpcommon.Init

func Run() {
	from := perpcommon.Next()
	perpcommon.RunTrigger("SendPerpTriggerTx", from, 1, func() (perpcommon.Order, *types.Transaction, error) {
		m, side, bps := perpcommon.Pick(), uint8(rand.Intn(2)), perpcommon.FarBps()
		if rand.Intn(2) == 0 {
			bps = -bps
		}
		p := m.Away(bps)
		tx, err := from.GenPerpTriggerTx(m.ID, side, p, perpcommon.ScaleUp(1), p)
		return perpcommon.Order{Market: m.ID, Side: side}, tx, err
	})
}
