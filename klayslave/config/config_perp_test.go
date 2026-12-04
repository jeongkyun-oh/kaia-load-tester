package config

import (
	"testing"

	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
)

func TestParsePerpMarkets(t *testing.T) {
	ms, err := parsePerpMarkets("1:100:1:3, 2:2000:0.5")
	if err != nil || len(ms) != 2 {
		t.Fatalf("ms=%v err=%v", ms, err)
	}
	if ms[0].ID != 1 || ms[0].Weight != 3 || ms[0].Ref.Cmp(perpcommon.ScaleUp(100)) != 0 {
		t.Errorf("market 1 = %+v", ms[0])
	}
	if ms[1].ID != 2 || ms[1].Weight != 1 || ms[1].Tick.String() != "500000000000000000" {
		t.Errorf("market 2 = %+v", ms[1])
	}
	for _, bad := range []string{"1:100", "0:100:1", "1:-1:1", "1:100:0", "1:100:1:0", "x:100:1"} {
		if _, err := parsePerpMarkets(bad); err == nil {
			t.Errorf("%q: want error", bad)
		}
	}
}
