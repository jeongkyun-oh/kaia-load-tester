// Package perpPositionTpslTxTC attaches position-level TP/SL orders (0x4B)
// 2-8% away to the positions perpcommon.OpenPositions opened during setup
// (-perpPositionMarkets), and cancels an account's oldest one once it holds
// perpcommon.TriggerBudget of them.
package perpPositionTpslTxTC

import (
	"math/rand"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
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
		return Gen(from, ps[rand.Intn(len(ps))], rand.Intn(2) == 1)
	})
}

// Gen builds a TP (tp) or SL closing pos.
func Gen(from *account.Account, pos perpcommon.Position, tp bool) (perpcommon.Order, *types.Transaction, error) {
	m, _ := perpcommon.Lookup(pos.Market)
	side, bps := perpcommon.SideSell, perpcommon.FarBps()
	if !pos.Long {
		side, bps = perpcommon.SideBuy, -bps
	}
	tpslType := uint8(1)
	if !tp {
		tpslType, bps = 0, -bps
	}
	p := m.Away(bps)
	tx, err := from.GenPerpPositionTpslTx(m.ID, side, tpslType, p, p)
	return perpcommon.Order{Market: m.ID, Side: side}, tx, err
}
