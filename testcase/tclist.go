package testcase

import (
	"math/big"

	"github.com/kaiachain/kaia-load-tester/klayslave/account"
	"github.com/kaiachain/kaia-load-tester/testcase/cancelOrderTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/ethLegacyTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/limitOrderLPTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/limitOrderNoTradeTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/limitOrderTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/marketOrderTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpCancelAllTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpCancelTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpHalfFillTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpModifyTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpNoTradeTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpOtocoTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpPositionTpslTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpSetLeverageTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpTakerTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpTriggerTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/perpVaultMMTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/sessionTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/singleLimitOrderTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/stopOrderTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/tokenTransferTxTC"
	"github.com/kaiachain/kaia-load-tester/testcase/tpslOrderTxSlTC"
	"github.com/kaiachain/kaia-load-tester/testcase/tpslOrderTxTpTC"
	"github.com/kaiachain/kaia-load-tester/testcase/transferTxTC"
)

type ExtendedTask struct {
	Name   string
	Weight int
	Fn     func()
	Init   func(accs []*account.Account, endpoint string, gp *big.Int)
}
type ExtendedTaskSet []*ExtendedTask

// TcList initializes TCs and returns a slice of TCs.
var TcList = map[string]*ExtendedTask{
	ethLegacyTxTC.Name: {
		Name:   ethLegacyTxTC.Name,
		Weight: 10,
		Fn:     ethLegacyTxTC.Run,
		Init:   ethLegacyTxTC.Init,
	},
	sessionTxTC.Name: {
		Name:   sessionTxTC.Name,
		Weight: 10,
		Fn:     sessionTxTC.Run,
		Init:   sessionTxTC.Init,
	},
	transferTxTC.Name: {
		Name:   transferTxTC.Name,
		Weight: 10,
		Fn:     transferTxTC.Run,
		Init:   transferTxTC.Init,
	},
	tokenTransferTxTC.Name: {
		Name:   tokenTransferTxTC.Name,
		Weight: 10,
		Fn:     tokenTransferTxTC.Run,
		Init:   tokenTransferTxTC.Init,
	},
	limitOrderTxTC.Name: {
		Name:   limitOrderTxTC.Name,
		Weight: 10,
		Fn:     limitOrderTxTC.Run,
		Init:   limitOrderTxTC.Init,
	},
	singleLimitOrderTxTC.Name: {
		Name:   singleLimitOrderTxTC.Name,
		Weight: 10,
		Fn:     singleLimitOrderTxTC.Run,
		Init:   singleLimitOrderTxTC.Init,
	},
	limitOrderNoTradeTxTC.Name: {
		Name:   limitOrderNoTradeTxTC.Name,
		Weight: 10,
		Fn:     limitOrderNoTradeTxTC.Run,
		Init:   limitOrderNoTradeTxTC.Init,
	},
	limitOrderLPTxTC.Name: {
		Name:   limitOrderLPTxTC.Name,
		Weight: 10,
		Fn:     limitOrderLPTxTC.Run,
		Init:   limitOrderLPTxTC.Init,
	},
	marketOrderTxTC.Name: {
		Name:   marketOrderTxTC.Name,
		Weight: 10,
		Fn:     marketOrderTxTC.Run,
		Init:   marketOrderTxTC.Init,
	},
	perpHalfFillTxTC.Name: {
		Name:   perpHalfFillTxTC.Name,
		Weight: 10,
		Fn:     perpHalfFillTxTC.Run,
		Init:   perpHalfFillTxTC.Init,
	},
	perpNoTradeTxTC.Name: {
		Name:   perpNoTradeTxTC.Name,
		Weight: 10,
		Fn:     perpNoTradeTxTC.Run,
		Init:   perpNoTradeTxTC.Init,
	},
	perpVaultMMTxTC.Name: {
		Name:   perpVaultMMTxTC.Name,
		Weight: 10,
		Fn:     perpVaultMMTxTC.Run,
		Init:   perpVaultMMTxTC.Init,
	},
	perpTakerTxTC.Name: {
		Name:   perpTakerTxTC.Name,
		Weight: 10,
		Fn:     perpTakerTxTC.Run,
		Init:   perpTakerTxTC.Init,
	},
	stopOrderTxTC.Name: {
		Name:   stopOrderTxTC.Name,
		Weight: 10,
		Fn:     stopOrderTxTC.Run,
		Init:   stopOrderTxTC.Init,
	},
	tpslOrderTxTpTC.Name: {
		Name:   tpslOrderTxTpTC.Name,
		Weight: 10,
		Fn:     tpslOrderTxTpTC.Run,
		Init:   tpslOrderTxTpTC.Init,
	},
	tpslOrderTxSlTC.Name: {
		Name:   tpslOrderTxSlTC.Name,
		Weight: 10,
		Fn:     tpslOrderTxSlTC.Run,
		Init:   tpslOrderTxSlTC.Init,
	},
	cancelOrderTxTC.Name: {
		Name:   cancelOrderTxTC.Name,
		Weight: 10,
		Fn:     cancelOrderTxTC.Run,
		Init:   cancelOrderTxTC.Init,
	},
	perpCancelTxTC.Name: {
		Name:   perpCancelTxTC.Name,
		Weight: 10,
		Fn:     perpCancelTxTC.Run,
		Init:   perpCancelTxTC.Init,
	},
	perpModifyTxTC.Name: {
		Name:   perpModifyTxTC.Name,
		Weight: 10,
		Fn:     perpModifyTxTC.Run,
		Init:   perpModifyTxTC.Init,
	},
	perpCancelAllTxTC.Name: {
		Name:   perpCancelAllTxTC.Name,
		Weight: 10,
		Fn:     perpCancelAllTxTC.Run,
		Init:   perpCancelAllTxTC.Init,
	},
	perpTriggerTxTC.Name: {
		Name:   perpTriggerTxTC.Name,
		Weight: 10,
		Fn:     perpTriggerTxTC.Run,
		Init:   perpTriggerTxTC.Init,
	},
	perpOtocoTxTC.Name: {
		Name:   perpOtocoTxTC.Name,
		Weight: 10,
		Fn:     perpOtocoTxTC.Run,
		Init:   perpOtocoTxTC.Init,
	},
	perpPositionTpslTxTC.Name: {
		Name:   perpPositionTpslTxTC.Name,
		Weight: 10,
		Fn:     perpPositionTpslTxTC.Run,
		Init:   perpPositionTpslTxTC.Init,
	},
	perpSetLeverageTxTC.Name: {
		Name:   perpSetLeverageTxTC.Name,
		Weight: 10,
		Fn:     perpSetLeverageTxTC.Run,
		Init:   perpSetLeverageTxTC.Init,
	},
}
