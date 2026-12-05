// Package chain: Go port of the chain bits of agents/lib.ts (deployments, ABIs, reads, sends).
package chain

import (
	"context"
	"encoding/json"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

var TaskStates = []string{"None", "Funded", "Planned", "InProgress", "Delivered", "SplitProposed", "Settled", "Disputed", "Resolved"}

type Contract struct {
	Addr common.Address
	ABI  abi.ABI
}

type Deps struct {
	ChainID     int64          `json:"chainId"`
	EnsParent   string         `json:"ensParent"`
	EnsRegistry common.Address `json:"ensRegistry"`
	Escrow      common.Address `json:"escrow"`
	Registry    common.Address `json:"registry"`
	Staking     common.Address `json:"staking"`
	Usdc        common.Address `json:"usdc"`
	StartBlock  uint64         `json:"startBlock"`
}

var (
	Root                            string
	Dep                             Deps
	Client                          *ethclient.Client
	Escrow, Registry, Staking, Usdc Contract
	Parent                          string
	ctx                             = context.Background()
)

// Env var, empty = unset (bun .env semantics).
func Env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

// findRoot: TS resolved ROOT from file location; binaries have none, so walk up from cwd.
func findRoot() string {
	d, _ := os.Getwd()
	for p := d; ; p = filepath.Dir(p) {
		if _, err := os.Stat(filepath.Join(p, "contracts", "deployments")); err == nil {
			return p
		}
		if filepath.Dir(p) == p {
			return d
		}
	}
}

func mustJSON(path string, v any) {
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, v)
	}
	if err != nil {
		panic(fmt.Sprintf("%s: %v", path, err))
	}
}

func load(name string, addr common.Address) Contract {
	var f struct{ ABI abi.ABI }
	mustJSON(filepath.Join(Root, "contracts", "out", name+".sol", name+".json"), &f)
	return Contract{addr, f.ABI}
}

func Init() {
	Root = findRoot()
	mustJSON(Env("DEPLOYMENTS", filepath.Join(Root, "contracts", "deployments", "anvil.json")), &Dep)
	var err error
	if Client, err = ethclient.Dial(Env("RPC_URL", "http://127.0.0.1:8545")); err != nil {
		panic(err)
	}
	Escrow = load("TaskEscrow", Dep.Escrow)
	Registry = load("AgentRegistry", Dep.Registry)
	Staking = load("ResolverStaking", Dep.Staking)
	Usdc = load("MockUSDC", Dep.Usdc)
	Parent = Env("ENS_PARENT_NAME", Dep.EnsParent)
	if Parent == "" {
		Parent = "paycall.eth"
	}
}

func ChainID() *big.Int {
	id, err := strconv.ParseInt(Env("CHAIN_ID", ""), 10, 64)
	if err != nil {
		id = Dep.ChainID
	}
	return big.NewInt(id)
}

func (c Contract) Call(method string, args ...any) ([]any, error) {
	data, err := c.ABI.Pack(method, args...)
	if err != nil {
		return nil, err
	}
	res, err := Client.CallContract(ctx, ethereum.CallMsg{To: &c.Addr, Data: data}, nil)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", method, err)
	}
	return c.ABI.Unpack(method, res)
}

// Read: single return value converted to T (struct field order must match the ABI tuple).
func Read[T any](c Contract, method string, args ...any) (T, error) {
	var zero T
	out, err := c.Call(method, args...)
	if err != nil {
		return zero, err
	}
	return *abi.ConvertType(out[0], new(T)).(*T), nil
}

type Task struct {
	Creator   common.Address
	State     uint8
	Deadline  uint64
	Approvals uint32
	Bounty    *big.Int
	Spec      [32]byte
	Plan      [32]byte
	Agents    []*big.Int
	Results   [][32]byte
	Scores    []uint8
	Split     []uint16
}

type Dispute struct {
	Deadline  uint64
	Done      bool
	NAgents   uint8
	Resolvers []common.Address
}

type Agent struct {
	Owner      common.Address
	Wallet     common.Address
	Runtime    common.Address
	Token      common.Address
	PoolId     [32]byte
	Node       [32]byte
	Reputation uint8
	Label      string
}

func GetTask(id *big.Int) (Task, error)       { return Read[Task](Escrow, "getTask", id) }
func GetDispute(id *big.Int) (Dispute, error) { return Read[Dispute](Staking, "getDispute", id) }

// Send: tx from key, wait for receipt, error on revert.
func Send(key string, c Contract, method string, args ...any) (common.Hash, error) {
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(key, "0x"))
	if err != nil {
		return common.Hash{}, err
	}
	opts := bind.NewKeyedTransactor(pk, ChainID())
	opts.Context = ctx
	tx, err := bind.NewBoundContract(c.Addr, c.ABI, Client, Client, Client).Transact(opts, method, args...)
	if err != nil {
		return common.Hash{}, fmt.Errorf("%s: %w", method, err)
	}
	r, err := bind.WaitMined(ctx, Client, tx.Hash())
	if err == nil && r.Status != 1 {
		err = fmt.Errorf("%s reverted %s", method, tx.Hash().Hex())
	}
	return tx.Hash(), err
}

func Log(who string, a ...any) {
	fmt.Println(append([]any{fmt.Sprintf("[%s %s]", time.Now().UTC().Format("15:04:05"), who)}, a...)...)
}
