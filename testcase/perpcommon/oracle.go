package perpcommon

import (
	"log"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
)

// Shock moves the fed price Bps basis points away from the reference, walking
// from At.
type Shock struct {
	Bps int64
	At  time.Time
}

// oracleStepBps is how far the fed price walks per interval during a shock:
// under the engine's 0.5% per-update mark step cap and far under its 10% index
// deviation cap, so no tick is refused and the mark tracks the walk.
const oracleStepBps = 40

// offset is the fed price's distance (bps) from the reference at t: 0 before
// At, then oracleStepBps further per interval until Bps. It depends on wall
// time alone, so slaves given the same At price alike without talking.
func (s Shock) offset(t time.Time, interval time.Duration) int64 {
	if s.Bps == 0 || t.Before(s.At) {
		return 0
	}
	steps := int64(t.Sub(s.At)/interval) + 1
	return stepToward(0, s.Bps, steps*oracleStepBps)
}

// RunOracle tracks the shock offset every interval, which every price helper
// here follows, until the process exits. With a feeder it also sends every
// configured market's index and CEX perp price at that offset, in as many
// 0x4D batches as the node's size caps need (see oracleBatches); feeder must be a registered oracle submitter and the only one
// feeding these markets. Without one (nil) it only follows: run it on the
// other slaves of a shock run, with the same At, so their orders stay inside
// the price band.
func RunOracle(cli *ethclient.Client, feeder *account.Account, interval time.Duration, shock Shock) {
	for range time.Tick(interval) {
		fedBps.Store(shock.offset(time.Now(), interval))
		if feeder == nil {
			continue
		}
		for _, entries := range oracleBatches() {
			tx, err := feeder.GenPerpOracleBatchTx(entries)
			if err == nil {
				_, err = feeder.SendTx(cli, tx)
			}
			if err != nil {
				log.Printf("perp oracle: send: %v", err)
			}
		}
	}
}

// stepToward moves cur at most step toward target.
func stepToward(cur, target, step int64) int64 {
	switch {
	case target > cur+step:
		return cur + step
	case target < cur-step:
		return cur - step
	}
	return target
}

// oracleBatches prices every market at its fed price, split into batches the
// node accepts: at most types.MaxPerpOraclePriceBatchSize entries and a JSON
// payload of at most types.MaxDexJSONSize bytes. The byte cap binds first
// (about 45 entries at price 100), so a 64-market batch would be refused whole.
func oracleBatches() [][]types.PerpOraclePriceBatchUpdateEntry {
	var out [][]types.PerpOraclePriceBatchUpdateEntry
	var cur []types.PerpOraclePriceBatchUpdateEntry
	for _, m := range markets {
		p := m.Away(0)
		e := types.PerpOraclePriceBatchUpdateEntry{MarketID: m.ID, IndexPrice: p, CexPerpPrice: new(big.Int).Set(p)}
		next := append(cur, e)
		if len(cur) > 0 && (len(next) > types.MaxPerpOraclePriceBatchSize || !fitsDexJSON(next)) {
			out = append(out, cur)
			next = []types.PerpOraclePriceBatchUpdateEntry{e}
		}
		cur = next
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

// fitsDexJSON reports whether a 0x4D batch of entries stays within the node's
// JSON payload cap. L1Owner is left zero: every address encodes to the same
// length, so the size matches the feeder's real payload.
func fitsDexJSON(entries []types.PerpOraclePriceBatchUpdateEntry) bool {
	b, err := (&types.PerpOraclePriceBatchUpdateContext{Entries: entries}).Serialize()
	return err == nil && len(b) <= types.MaxDexJSONSize
}
