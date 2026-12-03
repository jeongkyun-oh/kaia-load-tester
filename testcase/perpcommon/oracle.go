package perpcommon

import (
	"log"
	"math/big"
	"time"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
)

// Shock moves the fed price Bps basis points away from the reference, starting
// After the feeder starts.
type Shock struct {
	Bps   int64
	After time.Duration
}

// oracleStepBps is how far the fed price walks per tick during a shock: under
// the engine's 0.5% per-update mark step cap and far under its 10% index
// deviation cap, so no tick is refused and the mark tracks the walk.
const oracleStepBps = 40

// RunOracle feeds every configured market's index and CEX perp price from
// feeder once per interval, 64 markets per 0x4D batch, until the process
// exits. The price is the reference, walked toward the shock target once the
// shock is due. feeder must be a registered oracle submitter, and nothing else
// may feed these markets meanwhile.
func RunOracle(cli *ethclient.Client, feeder *account.Account, interval time.Duration, shock Shock) {
	start := time.Now()
	var off int64 // current offset from the reference, bps
	for range time.Tick(interval) {
		if shock.Bps != 0 && time.Since(start) >= shock.After {
			off = stepToward(off, shock.Bps, oracleStepBps)
			fedBps.Store(off)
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

// oracleBatches prices every market at its fed price, split into batches of
// at most types.MaxPerpOraclePriceBatchSize.
func oracleBatches() [][]types.PerpOraclePriceBatchUpdateEntry {
	var out [][]types.PerpOraclePriceBatchUpdateEntry
	for i, m := range markets {
		if i%types.MaxPerpOraclePriceBatchSize == 0 {
			out = append(out, nil)
		}
		p := m.Away(0)
		out[len(out)-1] = append(out[len(out)-1], types.PerpOraclePriceBatchUpdateEntry{
			MarketID: m.ID, IndexPrice: p, CexPerpPrice: new(big.Int).Set(p),
		})
	}
	return out
}
