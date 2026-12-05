package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/rpc"
	"github.com/jackc/pgx/v5"

	"paycall/services/chain"
	"paycall/services/connectors"
)

type Ev struct {
	Type     string         `json:"type"`
	Contract string         `json:"contract"`
	Block    uint64         `json:"block"`
	Tx       string         `json:"tx"`
	LogIndex uint           `json:"logIndex"`
	TaskID   *int64         `json:"taskId,omitempty"`
	Args     map[string]any `json:"args"`
}

// restart re-scans this many blocks: a reorg while down may have replaced them.
// ponytail: live reorgs deeper than the current 10-block chunk are not undone; add confirmations if Sepolia ever bites
const reorgDepth = 12

var (
	broadcaster common.Address
	bNonce      *uint64
	names       = map[common.Address]string{}
)

// viem-compatible JSON: big ints as strings, checksummed addrs, hex bytes
func plain(t abi.Type, v any) any {
	if h, ok := v.(common.Hash); ok { // indexed dynamic arg = topic hash
		return h.Hex()
	}
	rv := reflect.ValueOf(v)
	switch t.T {
	case abi.AddressTy:
		return v.(common.Address).Hex()
	case abi.SliceTy, abi.ArrayTy:
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = plain(*t.Elem, rv.Index(i).Interface())
		}
		return out
	case abi.FixedBytesTy, abi.BytesTy:
		b := make([]byte, rv.Len())
		reflect.Copy(reflect.ValueOf(b), rv)
		return hexutil.Encode(b)
	case abi.UintTy, abi.IntTy:
		if t.Size > 48 {
			return fmt.Sprint(v)
		}
	}
	return v
}

func decode(l types.Log) (Ev, bool) {
	name := names[l.Address]
	c := map[string]chain.Contract{"escrow": chain.Escrow, "staking": chain.Staking, "registry": chain.Registry}[name]
	if len(l.Topics) == 0 {
		return Ev{}, false
	}
	ev, err := c.ABI.EventByID(l.Topics[0])
	if err != nil {
		return Ev{}, false
	}
	raw := obj{}
	var indexed abi.Arguments
	for _, a := range ev.Inputs {
		if a.Indexed {
			indexed = append(indexed, a)
		}
	}
	if ev.Inputs.NonIndexed().UnpackIntoMap(raw, l.Data) != nil || abi.ParseTopicsIntoMap(raw, indexed, l.Topics[1:]) != nil {
		return Ev{}, false
	}
	e := Ev{Type: ev.Name, Contract: name, Block: l.BlockNumber, Tx: l.TxHash.Hex(), LogIndex: l.Index, Args: obj{}}
	for _, a := range ev.Inputs {
		e.Args[a.Name] = plain(a.Type, raw[a.Name])
	}
	id, ok := raw["taskId"].(*big.Int)
	if !ok && name == "escrow" {
		id, ok = raw["id"].(*big.Int)
	}
	if ok {
		n := id.Int64()
		e.TaskID = &n
	}
	return e, true
}

func startBlock(ctx context.Context) uint64 {
	var b int64
	if err := pool.QueryRow(ctx, `select block from cursors where stream = 'logs'`).Scan(&b); err != nil {
		return chain.Dep.StartBlock
	}
	return max(chain.Dep.StartBlock, uint64(max(0, b+1-reorgDepth)))
}

func index(ctx context.Context, from *uint64) error {
	head, err := chain.Client.BlockNumber(ctx)
	if err != nil || head < *from {
		return err
	}
	to := min(head, *from+9) // Alchemy free tier: 10-block getLogs
	logs, err := chain.Client.FilterLogs(ctx, ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(*from), ToBlock: new(big.Int).SetUint64(to),
		Addresses: []common.Address{chain.Escrow.Addr, chain.Staking.Addr, chain.Registry.Addr},
	})
	if err != nil {
		return err
	}
	mtx, err := broadcasts(ctx, *from, to)
	if err != nil {
		return err
	}
	evs := []Ev{}
	for _, l := range logs {
		if e, ok := decode(l); ok {
			evs = append(evs, e)
		}
	}
	fresh, err := store(ctx, *from, to, evs, mtx)
	if err != nil {
		return err
	}
	publish(fresh)
	*from = to + 1

	tasks := map[int64]bool{}
	for _, e := range fresh {
		if e.TaskID != nil {
			tasks[*e.TaskID] = true
		}
	}
	for id := range tasks {
		if err := syncTask(ctx, id); err != nil {
			chain.Log("api", "sync task", id, err.Error())
		}
	}
	if len(fresh) > 0 {
		return syncAgents(ctx)
	}
	return nil
}

// One tx: events + meta-txs + cursor move together. Returns events not seen before (for SSE).
func store(ctx context.Context, from, to uint64, evs []Ev, mtx []obj) ([]Ev, error) {
	var fresh []Ev
	err := pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		fresh = nil
		keys := make([]string, len(evs))
		for i, e := range evs {
			keys[i] = fmt.Sprintf("%s:%d", e.Tx, e.LogIndex)
		}
		// rescanned range no longer has these logs -> reorged out
		if _, err := tx.Exec(ctx, `delete from events where block between $1 and $2 and not (tx || ':' || log_index = any($3))`,
			int64(from), int64(to), keys); err != nil {
			return err
		}
		for _, e := range evs {
			args, _ := json.Marshal(e.Args)
			tag, err := tx.Exec(ctx, `insert into events (block, tx, log_index, contract, name, task_id, args)
				values ($1, $2, $3, $4, $5, $6, $7) on conflict do nothing`,
				int64(e.Block), e.Tx, int64(e.LogIndex), e.Contract, e.Type, e.TaskID, args)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 1 {
				fresh = append(fresh, e)
			}
		}
		for _, m := range mtx {
			if _, err := tx.Exec(ctx, `insert into metatx (tx, block, account, ok, input, revert) values ($1, $2, $3, $4, $5, $6)
				on conflict (tx) do nothing`, m["tx"], int64(m["block"].(uint64)), m["account"], m["ok"], m["input"], m["revert"]); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, `insert into cursors (stream, block) values ('logs', $1)
			on conflict (stream) do update set block = excluded.block`, int64(to))
		return err
	})
	return fresh, err
}

func publish(evs []Ev) {
	mu.Lock()
	defer mu.Unlock()
	for _, e := range evs {
		for ch := range subs {
			select {
			case ch <- e:
			default: // ponytail: slow SSE client drops events; per-client cursor if it matters
			}
		}
	}
}

// Guard rejections revert and leave no logs, so find meta-txs by the broadcaster's nonce moving instead.
func broadcasts(ctx context.Context, from, to uint64) ([]obj, error) {
	if broadcaster == (common.Address{}) {
		return nil, nil
	}
	at := func(b uint64) *big.Int { return new(big.Int).SetUint64(b) }
	if bNonce == nil {
		n, err := chain.Client.NonceAt(ctx, broadcaster, at(from-1))
		if err != nil {
			return nil, err
		}
		bNonce = &n
	}
	n, err := chain.Client.NonceAt(ctx, broadcaster, at(to))
	if err != nil || n == *bNonce {
		return nil, err
	}
	out := []obj{}
	for b := from; b <= to; b++ {
		blk, err := chain.Client.BlockByNumber(ctx, at(b))
		if err != nil {
			return nil, err
		}
		for i, tx := range blk.Transactions() {
			if s, err := chain.Client.TransactionSender(ctx, tx, blk.Hash(), uint(i)); err != nil || s != broadcaster || tx.To() == nil {
				continue
			}
			r, err := chain.Client.TransactionReceipt(ctx, tx.Hash())
			if err != nil {
				return nil, err
			}
			row := obj{"tx": tx.Hash().Hex(), "block": b, "account": tx.To().Hex(), "ok": r.Status == 1, "input": hexutil.Encode(tx.Data()), "revert": nil}
			if r.Status != 1 {
				// replay at parent state for the custom error data
				_, err := chain.Client.CallContract(ctx, ethereum.CallMsg{From: broadcaster, To: tx.To(), Gas: tx.Gas(), Data: tx.Data()}, at(b-1))
				var de rpc.DataError
				if errors.As(err, &de) {
					row["revert"] = fmt.Sprint(de.ErrorData())
				}
			}
			out = append(out, row)
		}
	}
	*bNonce = n
	return out, nil
}

// onchain mirror; spec text is written only by POST /tasks/{id}/run after the hash check
func syncTask(ctx context.Context, id int64) error {
	t, err := chain.GetTask(big.NewInt(id))
	if err != nil {
		return err
	}
	if t.Creator == (common.Address{}) {
		return nil
	}
	_, err = pool.Exec(ctx, `insert into tasks (id, creator, spec_hash, bounty, team, state) values ($1, $2, $3, $4::numeric, $5, $6)
		on conflict (id) do update set creator = excluded.creator, spec_hash = excluded.spec_hash, bounty = excluded.bounty,
		team = excluded.team, state = excluded.state, updated_at = now()`,
		id, t.Creator.Hex(), hexutil.Encode(t.Spec[:]), t.Bounty.String(), bigs(t.Agents), chain.TaskStates[t.State])
	return err
}

func bigs(xs []*big.Int) []int64 {
	out := make([]int64, len(xs))
	for i, x := range xs {
		out[i] = x.Int64()
	}
	return out
}

var records = []string{"a2a", "skills", "connectors", "role", "status", "version", "reputation", "token", "pool"}

// unresolvable -> ""
func ensText(name, key string) string {
	v, _ := chain.EnsText(chain.Client, chain.Dep.UR, name, key)
	return v
}

// ENS text records change on per-agent resolvers we don't watch, so agents are also re-read on a timer.
func syncAgents(ctx context.Context) error {
	head, err := chain.Client.BlockNumber(ctx)
	if err != nil {
		return err
	}
	n, err := chain.Read[*big.Int](chain.Registry, "agentCount")
	if err != nil {
		return err
	}
	for id := int64(1); id <= n.Int64(); id++ {
		if err := syncAgent(ctx, id, head); err != nil {
			return fmt.Errorf("agent %d: %w", id, err)
		}
	}
	return nil
}

func syncAgent(ctx context.Context, id int64, head uint64) error {
	a, err := chain.Read[chain.Agent](chain.Registry, "agent", big.NewInt(id))
	if err != nil {
		return err
	}
	usdc, err := chain.Read[*big.Int](chain.Usdc, "balanceOf", a.Wallet)
	if err != nil {
		return err
	}
	pending, err := chain.Read[*big.Int](chain.Escrow, "pending", big.NewInt(id))
	if err != nil {
		return err
	}
	name := a.Label + ".agents." + chain.Parent
	recs := map[string]string{}
	for _, k := range records {
		recs[k] = ensText(name, k)
	}
	_, err = pool.Exec(ctx, `insert into agents (id, label, name, owner, wallet, runtime, token, pool_id, reputation, role, status, a2a,
			skills, connectors, records, usdc, pending_tasks, updated_block)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16::numeric, $17, $18)
		on conflict (id) do update set owner = excluded.owner, wallet = excluded.wallet, runtime = excluded.runtime,
			reputation = excluded.reputation, role = excluded.role, status = excluded.status, a2a = excluded.a2a,
			skills = excluded.skills, connectors = excluded.connectors, records = excluded.records, usdc = excluded.usdc,
			pending_tasks = excluded.pending_tasks, updated_block = excluded.updated_block, updated_at = now()`,
		id, a.Label, name, a.Owner.Hex(), a.Wallet.Hex(), a.Runtime.Hex(), a.Token.Hex(), hexutil.Encode(a.PoolId[:]), int(a.Reputation),
		recs["role"], recs["status"], recs["a2a"], connectors.Parse(recs["skills"]), connectors.Parse(recs["connectors"]), recs,
		usdc.String(), pending.Int64(), int64(head))
	return err
}

func runIndexer(ctx context.Context) {
	from := startBlock(ctx)
	chain.Log("api", "indexing from block", from)
	if err := syncAgents(ctx); err != nil {
		chain.Log("api", "sync agents", err.Error())
	}
	go func() {
		for range time.Tick(15 * time.Second) {
			if err := syncAgents(ctx); err != nil {
				chain.Log("api", "sync agents", err.Error())
			}
		}
	}()
	for {
		if err := index(ctx, &from); err != nil {
			chain.Log("api", "index", err.Error())
		}
		time.Sleep(time.Second)
	}
}

// required connectors no team member declares; ENS read live (source of truth, the cache may lag)
func teamMissing(team []*big.Int, required []string) ([]string, error) {
	if len(required) == 0 {
		return nil, nil
	}
	have := [][]string{}
	for _, id := range team {
		a, err := chain.Read[chain.Agent](chain.Registry, "agent", id)
		if err != nil {
			return nil, err
		}
		have = append(have, connectors.Parse(ensText(a.Label+".agents."+chain.Parent, "connectors")))
	}
	return connectors.Missing(required, have), nil
}
