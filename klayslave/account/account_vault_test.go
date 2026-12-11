package account

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestGenPerpOrderTxBySession(t *testing.T) {
	SetChainID(big.NewInt(2018)) // ensure package chainID set (see existing setter)

	owner, _ := crypto.GenerateKey()
	ownerAcc := &Account{privateKey: owner}

	sessionKey, _ := crypto.GenerateKey()
	l1owner := common.HexToAddress("0x000000000000000000000000000000000000dEaD")

	tx, err := ownerAcc.GenPerpOrderTxBySession(sessionKey, l1owner, 1, 0, big.NewInt(1e18), big.NewInt(1e18), 2)
	if err != nil {
		t.Fatalf("GenPerpOrderTxBySession err=%v", err)
	}
	// Target must be the dex precompile.
	if tx.To() == nil || *tx.To() != types.DexAddress {
		t.Fatalf("tx.To()=%v want DexAddress", tx.To())
	}
	// Outer signature must recover to the SESSION key, not the owner.
	signer := types.LatestSignerForChainID(big.NewInt(2018))
	sender, err := types.Sender(signer, tx)
	if err != nil {
		t.Fatalf("Sender err=%v", err)
	}
	if sender != crypto.PubkeyToAddress(sessionKey.PublicKey) {
		t.Fatalf("sender=%v want session key addr", sender)
	}
}

// TestGenPerpOrderMgmtTxs checks the cancel / cancel-all / modify commands carry
// their prefix and round-trip the fields the node reads.
func TestGenPerpOrderMgmtTxs(t *testing.T) {
	SetChainID(big.NewInt(2018))
	acc := NewAccount(0)
	id := common.HexToHash("0x01")

	tx, err := acc.GenPerpCancelTx(3, id)
	if err != nil || tx.Data()[0] != types.DexCommandPerpCancel {
		t.Fatalf("cancel: err=%v prefix=%x", err, tx.Data()[0])
	}
	var c types.PerpCancelContext
	if err := c.Deserialize(tx.Data()[1:]); err != nil || c.MarketId != 3 || c.OrderId != id || c.L1Owner != acc.GetAddress() {
		t.Fatalf("cancel round-trip: %+v err=%v", c, err)
	}

	tx, err = acc.GenPerpCancelAllTx(0)
	if err != nil || tx.Data()[0] != types.DexCommandPerpCancelAll {
		t.Fatalf("cancelAll: err=%v prefix=%x", err, tx.Data()[0])
	}

	price := big.NewInt(97e16)
	tx, err = acc.GenPerpModifyTx(3, id, price)
	if err != nil || tx.Data()[0] != types.DexCommandPerpModifyOrder {
		t.Fatalf("modify: err=%v prefix=%x", err, tx.Data()[0])
	}
	var m types.PerpModifyOrderContext
	if err := m.Deserialize(tx.Data()[1:]); err != nil || m.OrderId != id || m.NewPrice.Cmp(price) != 0 || m.NewQuantity != nil {
		t.Fatalf("modify round-trip: %+v err=%v", m, err)
	}
}

// TestGenPerpTriggerTxs checks the trigger / OTOCO / position TP-SL / leverage
// commands carry their prefix and a payload the node decodes strictly.
func TestGenPerpTriggerTxs(t *testing.T) {
	SetChainID(big.NewInt(2018))
	acc := NewAccount(0)
	p, q := big.NewInt(1e18), big.NewInt(1e18)
	batch := []*types.PerpTriggerBatchEntry{
		{Side: 0, Price: p, Quantity: q, TimeInForce: 2},
		{Side: 1, Price: big.NewInt(2e18), TriggerPrice: big.NewInt(2e18), TpslType: 1, IsReduceOnly: true},
	}
	var (
		trig  types.PerpTriggerOrderContext
		bat   types.PerpTriggerBatchContext
		tpsl  types.PerpPositionTpslContext
		lever types.PerpSetLeverageContext
	)
	for _, c := range []struct {
		prefix byte
		gen    func() (*types.Transaction, error)
		into   interface{ Deserialize([]byte) error }
	}{
		{types.DexCommandPerpTriggerOrder, func() (*types.Transaction, error) { return acc.GenPerpTriggerTx(3, 0, p, q, p) }, &trig},
		{types.DexCommandPerpTriggerBatch, func() (*types.Transaction, error) { return acc.GenPerpTriggerBatchTx(3, batch) }, &bat},
		{types.DexCommandPerpPositionTpsl, func() (*types.Transaction, error) { return acc.GenPerpPositionTpslTx(3, 1, 1, p, p) }, &tpsl},
		{types.DexCommandPerpSetLeverage, func() (*types.Transaction, error) { return acc.GenPerpSetLeverageTx(3, 5) }, &lever},
	} {
		tx, err := c.gen()
		if err != nil || tx.Data()[0] != c.prefix {
			t.Fatalf("prefix %x: err=%v", c.prefix, err)
		}
		if err := c.into.Deserialize(tx.Data()[1:]); err != nil {
			t.Fatalf("prefix %x: %v", c.prefix, err)
		}
	}
	if trig.TriggerPrice.Cmp(p) != 0 || trig.IsReduceOnly || len(bat.Orders) != 2 || !bat.Orders[1].IsReduceOnly ||
		tpsl.TpslType != 1 || tpsl.Side != 1 || lever.Leverage != 5 || lever.L1Owner != acc.GetAddress() {
		t.Fatalf("round-trip: %+v %+v %+v %+v", trig, bat, tpsl, lever)
	}
}
