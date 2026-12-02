package perpHalfFillTxTC

import (
	"testing"

	"github.com/ethereum/go-ethereum/core/types"
	"github.com/kaiachain/kaia-load-tester/klayslave/account"
	"github.com/kaiachain/kaia-load-tester/testcase/perpcommon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestGenPerpOrderTx verifies the perp order tx carries the DexCommandPerpOrder
// prefix and round-trips its fields through the decimal-string wire encoding.
func TestGenPerpOrderTx(t *testing.T) {
	var (
		from     = account.NewAccount(0)
		mkt      = uint64(7)
		side     = sideBuy
		price    = perpcommon.ScaleUp(101)
		quantity = perpcommon.ScaleUp(1)
	)

	tx, err := from.GenNewPerpOrderTx(mkt, side, price, quantity, tifGTC)
	require.NoError(t, err)
	require.NotNil(t, tx)
	require.Equal(t, types.DexCommandPerpOrder, tx.Data()[0], "command prefix must be PerpOrder (0x41)")

	var decoded types.PerpOrderContext
	require.NoError(t, decoded.Deserialize(tx.Data()[1:]))
	assert.Equal(t, mkt, decoded.MarketId)
	assert.Equal(t, side, decoded.Side)
	assert.Equal(t, tifGTC, decoded.TimeInForce)
	assert.Equal(t, 0, decoded.Price.Cmp(price), "price round-trip")
	assert.Equal(t, 0, decoded.Quantity.Cmp(quantity), "quantity round-trip")
}

// TestNoSelfTrade asserts each account is pinned to one side (even=BUY, odd=SELL),
// so an account can never cross its own order and the node never rejects a self-trade.
func TestNoSelfTrade(t *testing.T) {
	for idx := uint32(0); idx < 8; idx++ {
		if idx%2 == 0 {
			assert.Equal(t, sideBuy, accountSide(idx), "even index must be BUY-only")
		} else {
			assert.Equal(t, sideSell, accountSide(idx), "odd index must be SELL-only")
		}
	}
	// Adjacent accounts take opposite sides, so takers always face a different account.
	assert.NotEqual(t, accountSide(0), accountSide(1), "buy and sell accounts must be disjoint")
}
