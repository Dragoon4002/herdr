package pricebot

import (
	"context"
	"encoding/hex"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type fakeBackend struct {
	sent *types.Transaction
	call []byte
}

func (f *fakeBackend) CallContract(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
	return f.call, nil
}
func (f *fakeBackend) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) {
	return 100_000, nil
}
func (f *fakeBackend) PendingNonceAt(context.Context, common.Address) (uint64, error) { return 3, nil }
func (f *fakeBackend) SuggestGasPrice(context.Context) (*big.Int, error) {
	return big.NewInt(710_000_000_000), nil
}
func (f *fakeBackend) SendTransaction(_ context.Context, tx *types.Transaction) error {
	f.sent = tx
	return nil
}
func (f *fakeBackend) TransactionReceipt(context.Context, common.Hash) (*types.Receipt, error) {
	return &types.Receipt{Status: 1, GasUsed: 90_000}, nil
}

func testOracle(t *testing.T, b *fakeBackend) *EVMOracle {
	key, _ := crypto.GenerateKey()
	oracle, err := NewEVMOracle(b, common.HexToAddress("0x09"), "0x"+hex.EncodeToString(crypto.FromECDSA(key)), TESTNET_CHAIN_ID)
	if err != nil {
		t.Fatal(err)
	}
	return oracle
}

func TestSetPricesSignsLegacyTestnetTxAndReportsFee(t *testing.T) {
	b := &fakeBackend{}
	oracle := testOracle(t, b)
	receipt, err := oracle.SetPrices(context.Background(), []common.Address{addrBTC}, []*big.Int{big.NewInt(1)})
	if err != nil {
		t.Fatal(err)
	}
	if b.sent.Type() != types.LegacyTxType || b.sent.ChainId().Int64() != TESTNET_CHAIN_ID || b.sent.Gas() != 110_000 || b.sent.Nonce() != 3 {
		t.Fatalf("tx type=%d chain=%v gas=%d", b.sent.Type(), b.sent.ChainId(), b.sent.Gas())
	}
	if receipt.FeeWei.Cmp(big.NewInt(90_000*710_000_000_000)) != 0 || receipt.TxHash != b.sent.Hash().Hex() {
		t.Fatalf("receipt %+v", receipt)
	}
}

func TestPriceDecodesOracleTuple(t *testing.T) {
	out, _ := oracleABI.Methods["price"].Outputs.Pack(big.NewInt(4_400_000_000_000), big.NewInt(1_733_500_000))
	px, err := testOracle(t, &fakeBackend{call: out}).Price(context.Background(), addrBTC)
	if err != nil || px.Int64() != 4_400_000_000_000 {
		t.Fatal(px, err)
	}
}
