package fund

import (
	"context"
	"math/big"
	"slices"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"

	"github.com/snehendu098/herdr/internal/hedera"
)

type callBackend struct {
	hedera.Backend
	factory   common.Address
	funds     []common.Address
	executors map[common.Address]common.Address
}

func (b callBackend) CallContract(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
	if *msg.To == b.factory {
		return ABI.Methods["funds"].Outputs.Pack(b.funds)
	}
	return ABI.Methods["executor"].Outputs.Pack(b.executors[*msg.To])
}

func TestFundsKeepsOnlyOwnVaults(t *testing.T) {
	c, err := New(nil, strings.Repeat("11", 32), Deployments{})
	if err != nil {
		t.Fatal(err)
	}
	mine, theirs := common.HexToAddress("0xA1"), common.HexToAddress("0xB2")
	c.backend = callBackend{factory: common.HexToAddress(c.dep.Factory), funds: []common.Address{theirs, mine},
		executors: map[common.Address]common.Address{mine: c.Address(), theirs: common.HexToAddress("0xC3")}}
	got, err := c.Funds(context.Background())
	if err != nil || !slices.Equal(got, []common.Address{mine}) {
		t.Fatalf("funds %v err %v", got, err)
	}
}
