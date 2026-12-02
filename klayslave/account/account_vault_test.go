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
