package saucerswapv2

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"math/big"
	"testing"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"

	"github.com/snehendu098/herdr/internal/executor/tokens"
	"github.com/snehendu098/herdr/internal/hedera"
)

func TestSelectorsMatchRecordedABI(t *testing.T) {
	cases := map[string]string{
		"exactInput":      "c04b8d59",
		"multicall":       "ac9650d8",
		"refundETH":       "12210e8a",
		"quoteExactInput": "cdca1753",
		"approve":         "095ea7b3",
		"allowance":       "dd62ed3e",
		"unwrapWHBAR":     hex.EncodeToString(crypto.Keccak256([]byte("unwrapWHBAR(uint256,address)"))[:4]),
	}
	for name, want := range cases {
		m, ok := methods[name]
		if !ok {
			t.Fatalf("missing %s", name)
		}
		if got := hex.EncodeToString(m.ID); got != want {
			t.Errorf("%s selector %s want %s", name, got, want)
		}
	}
}

func TestEncodePath(t *testing.T) {
	a, b := common.HexToAddress("0x01"), common.HexToAddress("0x02")
	path := encodePath(a, 3000, b)
	want := append(append(a.Bytes(), 0x00, 0x0b, 0xb8), b.Bytes()...)
	if !bytes.Equal(path, want) {
		t.Fatalf("path %x", path)
	}
}

type fake struct {
	from       common.Address
	allowance  *big.Int
	quotes     map[uint32]*big.Int
	sent       []*types.Transaction
	transferTo common.Address
	transferOf common.Address
	amountOut  *big.Int
	blockCall  bool
}

func (f *fake) CallContract(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
	if f.blockCall {
		return nil, errors.New("execution reverted")
	}
	sel := hex.EncodeToString(msg.Data[:4])
	switch sel {
	case "dd62ed3e":
		return methods["allowance"].Outputs.Pack(f.allowance)
	case "cdca1753":
		args, _ := methods["quoteExactInput"].Inputs.Unpack(msg.Data[4:])
		fee := feeOf(args[0].([]byte))
		out, ok := f.quotes[fee]
		if !ok {
			return nil, errors.New("execution reverted: no pool")
		}
		return methods["quoteExactInput"].Outputs.Pack(out, []*big.Int{}, []uint32{}, big.NewInt(1))
	}
	return []byte{}, nil
}

func feeOf(path []byte) uint32 {
	return uint32(path[20])<<16 | uint32(path[21])<<8 | uint32(path[22])
}

func (f *fake) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) { return 300_000, nil }
func (f *fake) PendingNonceAt(context.Context, common.Address) (uint64, error) {
	return uint64(len(f.sent)), nil
}
func (f *fake) SuggestGasPrice(context.Context) (*big.Int, error) { return big.NewInt(1), nil }
func (f *fake) SendTransaction(_ context.Context, tx *types.Transaction) error {
	f.sent = append(f.sent, tx)
	return nil
}
func (f *fake) TransactionReceipt(_ context.Context, h common.Hash) (*types.Receipt, error) {
	log := &types.Log{Address: f.transferOf, Topics: []common.Hash{TRANSFER_TOPIC, {}, common.BytesToHash(f.transferTo.Bytes())},
		Data: common.LeftPadBytes(f.amountOut.Bytes(), 32)}
	return &types.Receipt{Status: 1, TxHash: h, Logs: []*types.Log{log}}, nil
}

type signer struct{ key []byte }

func (s signer) Address() (common.Address, error) {
	k, _ := crypto.ToECDSA(s.key)
	return crypto.PubkeyToAddress(k.PublicKey), nil
}
func (s signer) SignEVM(tx *types.Transaction, chainID *big.Int) (*types.Transaction, error) {
	k, _ := crypto.ToECDSA(s.key)
	return types.SignTx(tx, types.LatestSignerForChainID(chainID), k)
}

type noopAssoc struct{ calls []string }

func (n *noopAssoc) EnsureAssociated(_ context.Context, tokenID string) error {
	n.calls = append(n.calls, tokenID)
	return nil
}

func setup(t *testing.T) (*Venue, *fake, *noopAssoc) {
	key, _ := crypto.GenerateKey()
	s := signer{key: crypto.FromECDSA(key)}
	from, _ := s.Address()
	reg := tokens.SaucerSwap()
	f := &fake{from: from, allowance: big.NewInt(0), quotes: map[uint32]*big.Int{1500: big.NewInt(3_900_000_000), 3000: big.NewInt(4_000_000_000)},
		transferTo: from, transferOf: common.HexToAddress(reg["SAUCE"].EVMAddress), amountOut: big.NewInt(3_990_000_000)}
	assoc := &noopAssoc{}
	v := New(f, s, reg, assoc)
	v.Now = func() time.Time { return time.Unix(1765000000, 0) }
	return v, f, assoc
}

func TestQuotePicksBestTier(t *testing.T) {
	v, _, _ := setup(t)
	q, err := v.Quote(context.Background(), "USDC", "SAUCE", big.NewInt(10_000_000))
	if err != nil || q.Fee != 3000 || q.AmountOut.Int64() != 4_000_000_000 {
		t.Fatalf("quote %+v %v", q, err)
	}
}

func TestSwapApprovesThenSwapsWithMinOut(t *testing.T) {
	v, f, assoc := setup(t)
	res, err := v.Swap(context.Background(), "USDC", "SAUCE", big.NewInt(10_000_000), 100)
	if err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 2 || len(assoc.calls) != 1 || assoc.calls[0] != "0.0.731861" {
		t.Fatalf("sent %d assoc %v", len(f.sent), assoc.calls)
	}
	approve, swap := f.sent[0], f.sent[1]
	if *approve.To() != common.HexToAddress(tokens.SaucerSwap()["USDC"].EVMAddress) || hex.EncodeToString(approve.Data()[:4]) != "095ea7b3" {
		t.Fatalf("first tx not approve: %x", approve.Data()[:4])
	}
	if *swap.To() != ROUTER || hex.EncodeToString(swap.Data()[:4]) != "c04b8d59" {
		t.Fatalf("second tx not exactInput: %x", swap.Data()[:4])
	}
	args, _ := methods["exactInput"].Inputs.Unpack(swap.Data()[4:])
	params := args[0].(struct {
		Path             []byte         `json:"path"`
		Recipient        common.Address `json:"recipient"`
		Deadline         *big.Int       `json:"deadline"`
		AmountIn         *big.Int       `json:"amountIn"`
		AmountOutMinimum *big.Int       `json:"amountOutMinimum"`
	})
	if params.AmountOutMinimum.Int64() != 3_960_000_000 || params.Recipient != f.from || params.Deadline.Int64() != 1765000000+300 {
		t.Fatalf("params %+v", params)
	}
	if res.AmountOut.Int64() != 3_990_000_000 || res.TxHash == "" {
		t.Fatalf("result %+v", res)
	}
}

func TestSwapHBARInUsesMulticallWithValue(t *testing.T) {
	v, f, _ := setup(t)
	f.transferOf = common.HexToAddress(tokens.SaucerSwap()["SAUCE"].EVMAddress)
	if _, err := v.Swap(context.Background(), "HBAR", "SAUCE", big.NewInt(100_000_000), 100); err != nil {
		t.Fatal(err)
	}
	if len(f.sent) != 1 {
		t.Fatalf("native input must not approve: %d txs", len(f.sent))
	}
	tx := f.sent[0]
	if hex.EncodeToString(tx.Data()[:4]) != "ac9650d8" || tx.Value().String() != "1000000000000000000" {
		t.Fatalf("selector %x value %s", tx.Data()[:4], tx.Value())
	}
}

func TestSwapAbortsWhenPreflightReverts(t *testing.T) {
	v, f, _ := setup(t)
	f.allowance = big.NewInt(1 << 40)
	f.quotes = map[uint32]*big.Int{}
	if _, err := v.Swap(context.Background(), "USDC", "SAUCE", big.NewInt(10), 100); !errors.Is(err, ErrQuoteUnavailable) {
		t.Fatalf("err %v", err)
	}
	if len(f.sent) != 0 {
		t.Fatal("sent despite no route")
	}
}

func TestHBAROutCreditsUnwrappedAmount(t *testing.T) {
	v, f, _ := setup(t)
	f.allowance = big.NewInt(1 << 40)
	f.transferOf, f.transferTo = common.HexToAddress(tokens.SaucerSwap()[tokens.WHBAR].EVMAddress), ROUTER
	f.amountOut = big.NewInt(3_950_000_000)
	res, err := v.Swap(context.Background(), "USDC", "HBAR", big.NewInt(10_000_000), 100)
	if err != nil || res.AmountOut.Int64() != 3_950_000_000 {
		t.Fatalf("res %+v %v", res, err)
	}
}

func TestSwapWithoutTransferLogIsUncertain(t *testing.T) {
	v, f, _ := setup(t)
	f.allowance = big.NewInt(1 << 40)
	f.transferTo = common.Address{9}
	if _, err := v.Swap(context.Background(), "USDC", "SAUCE", big.NewInt(10_000_000), 100); !errors.Is(err, hedera.ErrUncertain) {
		t.Fatalf("err %v", err)
	}
}
