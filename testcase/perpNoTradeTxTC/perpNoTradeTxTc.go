package perpNoTradeTxTC

import "github.com/kaiachain/kaia-load-tester/testcase/perpcommon"

const Name = "perpNoTradeTxTC"

var Init = perpcommon.Init

// Run rests a 1-unit POST-only order at the touch (buy one tick below, sell one
// tick above the tick-aligned reference) of a weighted market, so buys and
// sells never cross; it is the liquidity perpTakerTxTC crosses.
func Run() { perpcommon.PlaceResting(perpcommon.Next(), 0) }
