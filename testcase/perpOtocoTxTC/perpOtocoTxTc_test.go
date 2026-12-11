package perpOtocoTxTC

import (
	"math/big"
	"testing"

	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

// TP and SL must straddle the entry on the side that closes it.
func TestBatchStraddlesEntry(t *testing.T) {
	m := perpcommon.Market{ID: 1, Ref: perpcommon.ScaleUp(100), Tick: new(big.Int).Div(perpcommon.ScaleUp(1), big.NewInt(100))}
	for _, side := range []uint8{perpcommon.SideBuy, perpcommon.SideSell} {
		b := Batch(m, side)
		entry, tp, sl := b[0].Price, b[1].TriggerPrice, b[2].TriggerPrice
		above := func(x *big.Int) bool { return x.Cmp(entry) > 0 }
		long := side == perpcommon.SideBuy
		if b[1].Side == side || b[2].Side == side || above(tp) != long || above(sl) == long {
			t.Fatalf("side %d: entry=%s tp=%s sl=%s", side, entry, tp, sl)
		}
	}
}
