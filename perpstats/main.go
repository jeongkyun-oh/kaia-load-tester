// perpstats tallies perp outcomes from block receipts rather than from what
// the load generator sent: a DEX command can be accepted into a block yet have
// its order rejected (PerpFailedOrders on a successful receipt), and fills,
// trigger fires and liquidations only show up as logs. Run one instance per
// chain, not per slave, so nothing is double counted.
//
//	perpstats -endpoint http://localhost:8547                    # follow new blocks
//	perpstats -endpoint http://localhost:8547 -from 100 -to 200  # fixed range
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	perptypes "github.com/ethereum/go-ethereum/core/perp/v1/types"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"
)

var cmdNames = map[byte]string{
	types.DexCommandTokenTransfer:              "TokenTransfer",
	types.DexCommandPerpDeposit:                "PerpDeposit",
	types.DexCommandPerpOrder:                  "PerpOrder",
	types.DexCommandPerpCancel:                 "PerpCancel",
	types.DexCommandPerpCancelAll:              "PerpCancelAll",
	types.DexCommandPerpWithdraw:               "PerpWithdraw",
	types.DexCommandPerpSetLeverage:            "PerpSetLeverage",
	types.DexCommandPerpSetMarginType:          "PerpSetMarginType",
	types.DexCommandPerpUpdateIsolatedMargin:   "PerpUpdateIsolatedMargin",
	types.DexCommandPerpTriggerOrder:           "PerpTriggerOrder",
	types.DexCommandPerpTriggerBatch:           "PerpTriggerBatch",
	types.DexCommandPerpModifyOrder:            "PerpModifyOrder",
	types.DexCommandPerpPositionTpsl:           "PerpPositionTpsl",
	types.DexCommandPerpOraclePriceUpdate:      "PerpOraclePriceUpdate",
	types.DexCommandPerpOraclePriceBatchUpdate: "PerpOraclePriceBatchUpdate",
	types.DexCommandVaultDeposit:               "VaultDeposit",
}

// failReasons names perptypes.PerpFailReason values by code.
var failReasons = []string{
	"Unknown", "InsufficientMargin", "InsufficientBalance", "InvalidPrice", "InvalidQuantity",
	"ReduceOnly", "PostOnly", "MaxLeverage", "MaxOI", "MarketNotActive",
	"SelfTrade", "ReduceOnlyExceedsRemaining", "PositionClosed", "OCOSibling", "ParentCancelled",
	"PreLiquidation", "MarketClosed", "MaxPosition", "OrderInactive", "VaultNotionalCap",
	"TriggerCapExceeded", "ReduceOnlyOverflowCancelled",
}

// autoCancels are PerpFailedOrders reasons that report the engine tidying up
// a placed order (its position closed, its OCO sibling or parent went, a
// reduce-only overflow), not a rejected placement.
var autoCancels = map[uint8]bool{12: true, 13: true, 14: true, 21: true}

type cmdStat struct{ ok, failed uint64 }

type rejectKey struct {
	internal bool // emitted by an ArbOS internal tx (trigger fire, liquidation, ...)
	reason   uint8
}

type stats struct {
	firstBlock, lastBlock uint64
	firstTime, lastTime   uint64
	blocks, txs           uint64

	cmds       map[byte]*cmdStat
	rejects    map[rejectKey]uint64
	fills      uint64
	liqFills   uint64
	triggered  uint64
	canceled   uint64
	completed  uint64
	liqByPhase map[uint8]uint64
	adl        uint64
	takeovers  uint64 // positions the backstop vault took over
	decodeErrs uint64
}

func newStats() *stats {
	return &stats{cmds: map[byte]*cmdStat{}, rejects: map[rejectKey]uint64{}, liqByPhase: map[uint8]uint64{}}
}

type rpcTx struct {
	Hash  common.Hash     `json:"hash"`
	To    *common.Address `json:"to"`
	Input hexutil.Bytes   `json:"input"`
	Type  hexutil.Uint64  `json:"type"`
}

type rpcBlock struct {
	Number       hexutil.Uint64 `json:"number"`
	Timestamp    hexutil.Uint64 `json:"timestamp"`
	Transactions []rpcTx        `json:"transactions"`
}

type rpcLog struct {
	Address common.Address `json:"address"`
	Topics  []common.Hash  `json:"topics"`
	Data    hexutil.Bytes  `json:"data"`
}

type rpcReceipt struct {
	TransactionHash common.Hash    `json:"transactionHash"`
	Status          hexutil.Uint64 `json:"status"`
	Logs            []rpcLog       `json:"logs"`
}

func (s *stats) addBlock(b *rpcBlock, receipts []rpcReceipt) {
	n, ts := uint64(b.Number), uint64(b.Timestamp)
	if s.blocks == 0 {
		s.firstBlock, s.firstTime = n, ts
	}
	s.lastBlock, s.lastTime = n, ts
	s.blocks++

	txs := make(map[common.Hash]*rpcTx, len(b.Transactions))
	for i := range b.Transactions {
		tx := &b.Transactions[i]
		txs[tx.Hash] = tx
		if tx.Type != types.ArbitrumInternalTxType {
			s.txs++
		}
	}
	for _, r := range receipts {
		tx := txs[r.TransactionHash]
		if tx == nil {
			continue
		}
		internal := tx.Type == types.ArbitrumInternalTxType
		if !internal && tx.To != nil && *tx.To == types.DexAddress && len(tx.Input) > 0 {
			c := s.cmds[tx.Input[0]]
			if c == nil {
				c = &cmdStat{}
				s.cmds[tx.Input[0]] = c
			}
			if uint64(r.Status) == types.ReceiptStatusSuccessful {
				c.ok++
			} else {
				c.failed++
			}
		}
		for _, l := range r.Logs {
			if l.Address == types.DexAddress && len(l.Topics) > 0 {
				s.addLog(l.Topics[0], l.Data, internal)
			}
		}
	}
}

func (s *stats) addLog(topic common.Hash, data []byte, internal bool) {
	var err error
	switch topic {
	case perptypes.TopicPerpTrades:
		var t *perptypes.PerpTradeLog
		if t, err = perptypes.DecodePerpTradeLog(data); err == nil {
			s.fills++
			if t.IsLiquidation {
				s.liqFills++
			}
		}
	case perptypes.TopicPerpFailedOrders:
		var f perptypes.PerpFailedOrders
		if f, err = perptypes.DecodePerpFailedOrders(data); err == nil {
			for _, o := range f {
				s.rejects[rejectKey{internal, uint8(o.Reason)}]++
			}
		}
	case perptypes.TopicPerpTriggeredIds, perptypes.TopicPerpCanceledIds, perptypes.TopicPerpCompletedIds:
		var ids perptypes.PerpOrderIDs
		if ids, err = perptypes.DecodePerpOrderIDs(data); err == nil {
			switch topic {
			case perptypes.TopicPerpTriggeredIds:
				s.triggered += uint64(len(ids))
			case perptypes.TopicPerpCanceledIds:
				s.canceled += uint64(len(ids))
			default:
				s.completed += uint64(len(ids))
			}
		}
	case perptypes.TopicPerpLiquidation:
		var l *perptypes.PerpLiquidationLog
		if l, err = perptypes.DecodePerpLiquidationLog(data); err == nil {
			s.liqByPhase[l.Phase]++
		}
	case perptypes.TopicPerpADL:
		s.adl++
	case perptypes.TopicPerpBackstopAccepted:
		s.takeovers++
	}
	if err != nil {
		s.decodeErrs++
	}
}

func (s *stats) String() string {
	if s.blocks == 0 {
		return "no blocks"
	}
	var b strings.Builder
	span := s.lastTime - s.firstTime
	fmt.Fprintf(&b, "blocks %d..%d (%d blocks, %ds) txs=%d", s.firstBlock, s.lastBlock, s.blocks, span, s.txs)
	if span > 0 {
		fmt.Fprintf(&b, " (%.1f tx/s)", float64(s.txs)/float64(span))
	}
	b.WriteString("\n")

	cmds := make([]byte, 0, len(s.cmds))
	for c := range s.cmds {
		cmds = append(cmds, c)
	}
	sort.Slice(cmds, func(i, j int) bool { return cmds[i] < cmds[j] })
	for _, c := range cmds {
		name := cmdNames[c]
		if name == "" {
			name = "other"
		}
		fmt.Fprintf(&b, "  cmd 0x%02x %-26s ok=%d failed=%d\n", c, name, s.cmds[c].ok, s.cmds[c].failed)
	}

	fmt.Fprintf(&b, "  rejects user: %s  system: %s\n", s.rejectLine(false, false), s.rejectLine(true, false))
	fmt.Fprintf(&b, "  auto-cancels user: %s  system: %s\n", s.rejectLine(false, true), s.rejectLine(true, true))
	fmt.Fprintf(&b, "  fills=%d (liquidation=%d) triggered=%d canceled=%d completed=%d\n",
		s.fills, s.liqFills, s.triggered, s.canceled, s.completed)
	fmt.Fprintf(&b, "  liquidations market=%d vault=%d adl=%d adlLogs=%d takeovers=%d",
		s.liqByPhase[1], s.liqByPhase[2], s.liqByPhase[3], s.adl, s.takeovers)
	if s.decodeErrs > 0 {
		fmt.Fprintf(&b, " decodeErrors=%d", s.decodeErrs)
	}
	return b.String()
}

// rejectLine renders "total [reason:count ...]" for one source, over either
// the auto-cancel reasons or the rest.
func (s *stats) rejectLine(internal, auto bool) string {
	var total uint64
	var reasons []int
	for k, n := range s.rejects {
		if k.internal == internal && autoCancels[k.reason] == auto {
			total += n
			reasons = append(reasons, int(k.reason))
		}
	}
	sort.Ints(reasons)
	parts := make([]string, len(reasons))
	for i, r := range reasons {
		name := fmt.Sprint(r)
		if r < len(failReasons) {
			name = failReasons[r]
		}
		parts[i] = fmt.Sprintf("%s:%d", name, s.rejects[rejectKey{internal, uint8(r)}])
	}
	return fmt.Sprintf("%d [%s]", total, strings.Join(parts, " "))
}

func fetch(ctx context.Context, c *rpc.Client, n uint64) (*rpcBlock, []rpcReceipt, error) {
	var b rpcBlock
	var rs []rpcReceipt
	num := hexutil.EncodeUint64(n)
	batch := []rpc.BatchElem{
		{Method: "eth_getBlockByNumber", Args: []any{num, true}, Result: &b},
		{Method: "eth_getBlockReceipts", Args: []any{num}, Result: &rs},
	}
	if err := c.BatchCallContext(ctx, batch); err != nil {
		return nil, nil, err
	}
	for _, e := range batch {
		if e.Error != nil {
			return nil, nil, e.Error
		}
	}
	return &b, rs, nil
}

func head(ctx context.Context, c *rpc.Client) (uint64, error) {
	var n hexutil.Uint64
	err := c.CallContext(ctx, &n, "eth_blockNumber")
	return uint64(n), err
}

func main() {
	endpoint := flag.String("endpoint", "http://localhost:8547", "L2 RPC endpoint")
	from := flag.Uint64("from", 0, "first block (0 = the block after the head at start)")
	to := flag.Uint64("to", 0, "last block (0 = follow the chain until interrupted)")
	interval := flag.Duration("interval", 10*time.Second, "print a window summary this often")
	workers := flag.Int("workers", 8, "blocks fetched concurrently")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	c, err := rpc.DialContext(ctx, *endpoint)
	if err != nil {
		log.Fatalf("dial %s: %v", *endpoint, err)
	}
	next := *from
	if next == 0 {
		h, err := head(ctx, c)
		if err != nil {
			log.Fatalf("eth_blockNumber: %v", err)
		}
		next = h + 1
	}

	total, window := newStats(), newStats()
	tick := time.NewTicker(*interval)
	defer tick.Stop()
	for *to == 0 || next <= *to {
		select {
		case <-ctx.Done():
			fmt.Printf("== total\n%s\n", total)
			return
		case <-tick.C:
			fmt.Printf("== window\n%s\n", window)
			window = newStats()
		default:
		}
		h, err := head(ctx, c)
		if err != nil || h < next {
			if err != nil && ctx.Err() == nil {
				log.Printf("eth_blockNumber: %v", err)
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		// A full block takes the node ~0.4s per call, so fetch several at once
		// and fold them in order.
		last := min(h, next+uint64(*workers)-1)
		if *to != 0 {
			last = min(last, *to)
		}
		type result struct {
			b   *rpcBlock
			rs  []rpcReceipt
			err error
		}
		results := make([]result, last-next+1)
		var wg sync.WaitGroup
		for i := range results {
			wg.Add(1)
			go func() {
				defer wg.Done()
				r := &results[i]
				r.b, r.rs, r.err = fetch(ctx, c, next+uint64(i))
			}()
		}
		wg.Wait()
		for _, r := range results {
			if r.err != nil {
				if ctx.Err() == nil {
					log.Printf("block %d: %v", next, r.err)
					time.Sleep(200 * time.Millisecond)
				}
				break
			}
			total.addBlock(r.b, r.rs)
			window.addBlock(r.b, r.rs)
			next++
		}
	}
	fmt.Printf("== total\n%s\n", total)
}
