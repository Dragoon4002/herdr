package chain

import (
	"context"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

var ensABI = func() abi.ABI {
	a, err := abi.JSON(strings.NewReader(`[
{"name":"resolve","type":"function","stateMutability":"view","inputs":[{"type":"bytes"},{"type":"bytes"}],"outputs":[{"type":"bytes"},{"type":"address"}]},
{"name":"text","type":"function","stateMutability":"view","inputs":[{"type":"bytes32"},{"type":"string"}],"outputs":[{"type":"string"}]}]`))
	if err != nil {
		panic(err)
	}
	return a
}()

func Namehash(name string) common.Hash {
	var n common.Hash
	if name == "" {
		return n
	}
	labels := strings.Split(name, ".")
	for i := len(labels) - 1; i >= 0; i-- {
		n = crypto.Keccak256Hash(n[:], crypto.Keccak256([]byte(labels[i])))
	}
	return n
}

func DNSEncode(name string) []byte {
	var b []byte
	for _, l := range strings.Split(name, ".") {
		b = append(append(b, byte(len(l))), l...)
	}
	return append(b, 0)
}

// ENSv2: records live behind the UniversalResolver (registry walk + ENSIP-10), no legacy registry
func EnsText(c ethereum.ContractCaller, ur common.Address, name, key string) (string, error) {
	data, err := ensABI.Pack("text", Namehash(name), key)
	if err != nil {
		return "", err
	}
	call, _ := ensABI.Pack("resolve", DNSEncode(name), data)
	res, err := c.CallContract(context.Background(), ethereum.CallMsg{To: &ur, Data: call}, nil)
	if err != nil {
		return "", err
	}
	out, err := ensABI.Unpack("resolve", res)
	if err != nil {
		return "", err
	}
	v, err := ensABI.Unpack("text", out[0].([]byte))
	if err != nil {
		return "", err
	}
	return v[0].(string), nil
}
