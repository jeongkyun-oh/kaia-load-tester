package main

import (
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	perptypes "github.com/ethereum/go-ethereum/core/perp/v1/types"
	"github.com/ethereum/go-ethereum/core/types"
)

func mustLog(t *testing.T, topic common.Hash, ser interface{ Serialize() ([]byte, error) }) rpcLog {
	t.Helper()
	data, err := ser.Serialize()
	if err != nil {
		t.Fatal(err)
	}
	return rpcLog{Address: types.DexAddress, Topics: []common.Hash{topic}, Data: data}
}

func TestAddBlock(t *testing.T) {
	dex := types.DexAddress
	other := common.HexToAddress("0x1234")
	user, failedTx, internalTx, transfer := common.Hash{1}, common.Hash{2}, common.Hash{3}, common.Hash{4}

	block := &rpcBlock{Number: 10, Timestamp: 100, Transactions: []rpcTx{
		{Hash: user, To: &dex, Input: []byte{types.DexCommandPerpOrder, '{'}},
		{Hash: failedTx, To: &dex, Input: []byte{types.DexCommandPerpCancel, '{'}},
		{Hash: internalTx, To: &dex, Type: types.ArbitrumInternalTxType},
		{Hash: transfer, To: &other},
	}}
	trade := &perptypes.PerpTradeLog{MarketID: 1, Price: big.NewInt(1), Quantity: big.NewInt(1),
		BuyFee: big.NewInt(0), SellFee: big.NewInt(0), QuoteAmount: big.NewInt(1)}
	liqTrade := *trade
	liqTrade.IsLiquidation = true
	rejects := perptypes.PerpFailedOrders{{OrderID: "a", Reason: 3}, {OrderID: "b", Reason: 3}, {OrderID: "c", Reason: 7}, {OrderID: "e", Reason: 14}}
	sysRejects := perptypes.PerpFailedOrders{{OrderID: "d", Reason: 5}}
	triggered := perptypes.PerpOrderIDs{"x", "y"}
	liq := &perptypes.PerpLiquidationLog{MarketID: 1, Phase: 2, Price: big.NewInt(1), Quantity: big.NewInt(1)}

	receipts := []rpcReceipt{
		{TransactionHash: user, Status: 1, Logs: []rpcLog{
			mustLog(t, perptypes.TopicPerpTrades, trade),
			mustLog(t, perptypes.TopicPerpFailedOrders, &rejects),
			{Address: other, Topics: []common.Hash{perptypes.TopicPerpTrades}}, // not from 0xcc: ignored
		}},
		{TransactionHash: failedTx, Status: 0},
		{TransactionHash: internalTx, Status: 1, Logs: []rpcLog{
			mustLog(t, perptypes.TopicPerpTrades, &liqTrade),
			mustLog(t, perptypes.TopicPerpFailedOrders, &sysRejects),
			mustLog(t, perptypes.TopicPerpTriggeredIds, &triggered),
			mustLog(t, perptypes.TopicPerpLiquidation, liq),
			{Address: dex, Topics: []common.Hash{perptypes.TopicPerpTrades}, Data: []byte{0xff}}, // corrupt
		}},
		{TransactionHash: transfer, Status: 1},
	}

	s := newStats()
	s.addBlock(block, receipts)

	if s.txs != 3 {
		t.Errorf("txs=%d want 3 (internal tx excluded)", s.txs)
	}
	if c := s.cmds[types.DexCommandPerpOrder]; c == nil || c.ok != 1 || c.failed != 0 {
		t.Errorf("PerpOrder=%+v want ok=1", c)
	}
	if c := s.cmds[types.DexCommandPerpCancel]; c == nil || c.ok != 0 || c.failed != 1 {
		t.Errorf("PerpCancel=%+v want failed=1", c)
	}
	if len(s.cmds) != 2 {
		t.Errorf("cmds=%v want only the two user DEX commands", s.cmds)
	}
	if s.fills != 2 || s.liqFills != 1 {
		t.Errorf("fills=%d liq=%d want 2/1", s.fills, s.liqFills)
	}
	if s.rejects[rejectKey{false, 3}] != 2 || s.rejects[rejectKey{false, 7}] != 1 || s.rejects[rejectKey{true, 5}] != 1 {
		t.Errorf("rejects=%v", s.rejects)
	}
	if s.triggered != 2 || s.liqByPhase[2] != 1 || s.decodeErrs != 1 {
		t.Errorf("triggered=%d liq=%v decodeErrs=%d", s.triggered, s.liqByPhase, s.decodeErrs)
	}
	out := s.String()
	for _, want := range []string{"rejects user: 3 [InvalidPrice:2 MaxLeverage:1]", "system: 1 [ReduceOnly:1]",
		"auto-cancels user: 1 [ParentCancelled:1]", "PerpOrder", "decodeErrors=1"} {
		if !strings.Contains(out, want) {
			t.Errorf("summary missing %q:\n%s", want, out)
		}
	}
}
