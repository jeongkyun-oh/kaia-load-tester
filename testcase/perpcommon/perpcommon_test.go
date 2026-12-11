package perpcommon

import (
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestPrices(t *testing.T) {
	m := Market{ID: 1, Ref: big.NewInt(1005), Tick: big.NewInt(10), Weight: 1}
	if m.Low().Int64() != 990 || m.High().Int64() != 1010 {
		t.Fatalf("low=%s high=%s want 990/1010 (aligned ref 1000)", m.Low(), m.High())
	}
	// Resting buys stay below resting sells, move away from the touch, stay
	// tick-aligned, and never drop below one tick.
	for k := int64(0); k < 5; k++ {
		b, s := m.RestingPrice(SideBuy, k), m.RestingPrice(SideSell, k)
		if b.Cmp(s) >= 0 || new(big.Int).Mod(b, m.Tick).Sign() != 0 || new(big.Int).Mod(s, m.Tick).Sign() != 0 {
			t.Fatalf("k=%d buy=%s sell=%s", k, b, s)
		}
	}
	if p := m.RestingPrice(SideBuy, 1000); p.Cmp(m.Tick) != 0 {
		t.Fatalf("deep buy = %s, want clamped to one tick", p)
	}
}

func TestPickFollowsWeights(t *testing.T) {
	defer SetMarkets(markets)
	SetMarkets([]Market{{ID: 1, Weight: 1}, {ID: 2, Weight: 3}})
	n := map[uint64]int{}
	for i := 0; i < 40000; i++ {
		n[Pick().ID]++
	}
	if r := float64(n[2]) / float64(n[1]); r < 2.7 || r > 3.3 {
		t.Fatalf("pick ratio 2:1 = %.2f, want ~3 (%v)", r, n)
	}
}

func TestTracker(t *testing.T) {
	defer func(d time.Duration) { MinAge = d }(MinAge)
	MinAge = time.Hour
	owner := common.HexToAddress("0xa")
	Track(owner, Order{ID: common.Hash{1}, At: time.Now()})
	if _, ok := TakeOldest(owner); ok {
		t.Fatal("an order younger than MinAge must not be taken")
	}
	MinAge = 0
	for i := 2; i <= maxTracked+1; i++ {
		Track(owner, Order{ID: common.Hash{byte(i)}, At: time.Now()})
	}
	o, ok := TakeOldest(owner)
	if !ok || o.ID != (common.Hash{2}) {
		t.Fatalf("oldest = %v %v, want hash 2 (hash 1 evicted at the cap)", o.ID, ok)
	}
	if TakeAll(owner, maxTracked) {
		t.Fatal("TakeAll must wait for n orders")
	}
	if !TakeAll(owner, maxTracked-1) {
		t.Fatal("TakeAll with enough orders must succeed")
	}
	if _, ok := TakeOldest(owner); ok {
		t.Fatal("TakeAll must forget every order")
	}
}

func TestAway(t *testing.T) {
	m := Market{ID: 1, Ref: ScaleUp(100), Tick: new(big.Int).Div(ScaleUp(1), big.NewInt(100))}
	if got, want := m.Away(250), ScaleUp(10250); got.Cmp(new(big.Int).Div(want, big.NewInt(100))) != 0 {
		t.Fatalf("Away(250) = %s, want 102.5", got)
	}
	if m.Away(-500).Cmp(ScaleUp(95)) != 0 {
		t.Fatalf("Away(-500) = %s, want 95", m.Away(-500))
	}
}

func TestEvictTrigger(t *testing.T) {
	defer func(d time.Duration, b int) { MinAge, TriggerBudget = d, b }(MinAge, TriggerBudget)
	MinAge, TriggerBudget = 0, 3
	owner := common.HexToAddress("0xb")
	TrackTrigger(owner, Order{ID: common.Hash{1}, At: time.Now()}, 2)
	if _, ok := EvictTrigger(owner, 1); ok {
		t.Fatal("2+1 slots fit a budget of 3")
	}
	TrackTrigger(owner, Order{ID: common.Hash{2}, At: time.Now()}, 1)
	if o, ok := EvictTrigger(owner, 1); !ok || o.ID != (common.Hash{1}) {
		t.Fatalf("evict = %v %v, want the oldest (hash 1)", o.ID, ok)
	}
	if _, ok := EvictTrigger(owner, 1); ok {
		t.Fatal("1+1 slots fit after the eviction freed 2")
	}
}

func TestOracleFeed(t *testing.T) {
	// The walk depends on wall time alone: every slave given the same At and
	// interval gets the same offset at the same instant.
	at, iv := time.Unix(1_000, 0), 250*time.Millisecond
	s := Shock{Bps: -100, At: at}
	for _, c := range []struct {
		after time.Duration
		want  int64
	}{{-time.Millisecond, 0}, {0, -40}, {249 * time.Millisecond, -40}, {iv, -80}, {time.Hour, -100}} {
		if got := s.offset(at.Add(c.after), iv); got != c.want {
			t.Fatalf("offset %v after At = %d, want %d", c.after, got, c.want)
		}
	}
	if (Shock{At: at}).offset(at.Add(time.Hour), iv) != 0 || stepToward(50, 0, oracleStepBps) != 10 {
		t.Fatal("no shock must not move the price")
	}

	defer SetMarkets(markets)
	var ms []Market
	for id := uint64(1); id <= 70; id++ {
		ms = append(ms, Market{ID: id, Ref: ScaleUp(100), Tick: ScaleUp(1), Weight: 1})
	}
	SetMarkets(ms)
	fedBps.Store(-500)
	defer fedBps.Store(0)
	if l := ms[0].Low(); l.Cmp(ScaleUp(94)) != 0 {
		t.Fatalf("Low after the feed moved -5%% = %s, want 94 (one tick under 95)", l)
	}
	bs := oracleBatches()
	if bs[0][0].IndexPrice.Cmp(ScaleUp(95)) != 0 {
		t.Fatalf("first fed price %s, want 95", bs[0][0].IndexPrice)
	}
	// Every batch must pass both node caps with a real (non-zero) submitter,
	// and together the batches must carry the 70 markets once, in order. 64
	// entries at price ~100 exceed the 4 KiB JSON cap, so the byte cap, not the
	// entry count, must cut the first batch.
	owner := common.HexToAddress("0x1111111111111111111111111111111111111111")
	next := uint64(1)
	for i, b := range bs {
		raw, err := (&types.PerpOraclePriceBatchUpdateContext{L1Owner: owner, Entries: b}).Serialize()
		if err != nil || len(raw) > types.MaxDexJSONSize || len(b) > types.MaxPerpOraclePriceBatchSize {
			t.Fatalf("batch %d: %d entries, %d bytes, err %v", i, len(b), len(raw), err)
		}
		for _, e := range b {
			if e.MarketID != next {
				t.Fatalf("batch %d: market %d, want %d", i, e.MarketID, next)
			}
			next++
		}
	}
	if next != 71 || len(bs[0]) >= types.MaxPerpOraclePriceBatchSize {
		t.Fatalf("batches %d, first %d entries, markets covered %d", len(bs), len(bs[0]), next-1)
	}
}

// TestBookLevels checks RestBook's deepest level stays inside the 10% price
// band on coarse and fine ticks.
func TestBookLevels(t *testing.T) {
	cent := new(big.Int).Div(ScaleUp(1), big.NewInt(100))
	for _, c := range []struct {
		m    Market
		want int64
	}{
		{Market{Ref: ScaleUp(100), Tick: ScaleUp(1)}, 3},
		{Market{Ref: ScaleUp(100), Tick: cent}, 100},
		{Market{Ref: ScaleUp(2), Tick: ScaleUp(1)}, 1},
	} {
		n := c.m.BookLevels()
		deep := c.m.RestingPrice(SideBuy, 1+n) // last level RestBook uses
		if n != c.want || (c.m.Ref.Cmp(ScaleUp(10)) > 0 && deep.Cmp(c.m.Away(-1000)) <= 0) {
			t.Fatalf("ref %v tick %v: levels %d (want %d), deepest bid %v", c.m.Ref, c.m.Tick, n, c.want, deep)
		}
	}
}

// TestTpslPlans checks the reserved-band preload spreads over holders within
// their remaining budget and reports what does not fit.
func TestTpslPlans(t *testing.T) {
	defer SetMarkets(markets)
	defer func(b int) { TriggerBudget = b }(TriggerBudget)
	SetMarkets([]Market{{ID: 1, Weight: 1}, {ID: 2, Weight: 1}})
	TriggerBudget = 3
	a, b, c := common.HexToAddress("0xc1"), common.HexToAddress("0xc2"), common.HexToAddress("0xc3")
	positions[a] = []Position{{Market: 1, Long: true}, {Market: 2, Long: false}}
	positions[b] = []Position{{Market: 1, Long: false}}
	defer delete(positions, a)
	defer delete(positions, b)
	TrackTrigger(a, Order{ID: common.Hash{0xc1}}, 1) // a has 2 slots left
	defer delete(triggers, a)

	// Market 1 wants 2+2: a takes 2 (its room), b 2. Market 2 wants 2: only a
	// holds it and has no room left, so both are short. c holds nothing.
	plans, short := tpslPlans([]common.Address{a, b, c}, 2, map[uint64]int{1: 2})
	if len(plans[0]) != 2 || len(plans[1]) != 2 || len(plans[2]) != 0 || short != 2 {
		t.Fatalf("plans %d/%d/%d short %d, want 2/2/0 short 2", len(plans[0]), len(plans[1]), len(plans[2]), short)
	}
	if plans[0][0].Side != SideSell || plans[1][0].Side != SideBuy {
		t.Fatal("a TP/SL must close its position: sell a long, buy a short")
	}
}
