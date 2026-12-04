package perpTakerTxTC

import (
	"math/big"
	"testing"

	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

func TestTakerPriceCrosses(t *testing.T) {
	m := perpcommon.Market{ID: 1, Ref: perpcommon.ScaleUp(100), Tick: perpcommon.ScaleUp(1), Weight: 1}
	tickSize := m.Tick
	buy := takerPrice(m, sideBuy, 0)
	sell := takerPrice(m, sideSell, 0)
	// Taker buy must be >= taker sell so it crosses resting liquidity between them.
	if buy.Cmp(sell) <= 0 {
		t.Fatalf("taker buy %s must be > sell %s (crossing direction)", buy, sell)
	}
	if new(big.Int).Mod(buy, tickSize).Sign() != 0 {
		t.Fatalf("buy price %s not tick-aligned", buy)
	}
	if new(big.Int).Mod(sell, tickSize).Sign() != 0 {
		t.Fatalf("sell price %s not tick-aligned", sell)
	}
}

func TestTakerTifsAreTakerOnly(t *testing.T) {
	want := map[uint8]bool{0: true, 1: true, 3: true} // GTC, IOC, MARKET
	if len(takerTifs) != len(want) {
		t.Fatalf("takerTifs=%v, want exactly GTC/IOC/MARKET", takerTifs)
	}
	for _, tf := range takerTifs {
		if !want[tf] {
			t.Fatalf("takerTifs contains non-taker tif %d (POST=2 must be excluded)", tf)
		}
		if tf == 2 {
			t.Fatalf("takerTifs must not contain POST (2)")
		}
	}
}

// TestSweepPrice checks a sweep reaches past the touch into the resting side,
// but no deeper than the last level RestBook fills (inside the price band).
func TestSweepPrice(t *testing.T) {
	m := perpcommon.Market{ID: 1, Ref: perpcommon.ScaleUp(100), Tick: perpcommon.ScaleUp(1), Weight: 1}
	if p := takerPrice(m, sideBuy, 2); p.Cmp(perpcommon.ScaleUp(103)) != 0 {
		t.Fatalf("buy 2 ticks past the touch = %s, want 103", p)
	}
	if p := takerPrice(m, sideSell, 2); p.Cmp(perpcommon.ScaleUp(97)) != 0 {
		t.Fatalf("sell 2 ticks past the touch = %s, want 97", p)
	}
	// Tick 1 at 100 rests 3 levels (2..4 ticks behind the touch): cap at 4.
	if p := takerPrice(m, sideBuy, 50); p.Cmp(perpcommon.ScaleUp(105)) != 0 {
		t.Fatalf("buy sweep capped = %s, want 105 (deepest preloaded ask)", p)
	}
	if p := takerPrice(m, sideSell, 50); p.Cmp(perpcommon.ScaleUp(95)) != 0 {
		t.Fatalf("sell sweep capped = %s, want 95 (deepest preloaded bid)", p)
	}
	for _, tf := range sweepTifs {
		if tf == tifGTC {
			t.Fatal("a sweep must not rest its remainder (GTC)")
		}
	}
}
