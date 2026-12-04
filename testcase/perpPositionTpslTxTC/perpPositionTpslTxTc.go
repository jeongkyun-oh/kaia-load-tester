// Package perpPositionTpslTxTC attaches position-level TP/SL orders (0x4B)
// 2-8% away to the positions perpcommon.OpenPositions opened during setup
// (-perpPositionMarkets), and cancels an account's oldest one once it holds
// perpcommon.TriggerBudget of them.
package perpPositionTpslTxTC

import (
	"math/rand"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

const Name = "perpPositionTpslTxTC"

var Init = perpcommon.Init

func Run() {
	from := perpcommon.Next()
	ps := perpcommon.PositionsOf(from.GetAddress())
	if len(ps) == 0 {
		// Odd account out, or a maker nobody filled during setup.
		return
	}
	perpcommon.RunTrigger("SendPerpPositionTpslTx", from, 1, func() (perpcommon.Order, *types.Transaction, error) {
		return perpcommon.PositionTpsl(from, ps[rand.Intn(len(ps))], rand.Intn(2) == 1)
	})
}
