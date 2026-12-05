// Keeper: every 3s, finalize SplitProposed tasks past approval window; resolve disputes once all ruled or past ruling window.
package main

import (
	"context"
	"math/big"
	"slices"
	"strings"
	"time"

	"github.com/ethereum/go-ethereum/crypto"

	"paycall/services/chain"
)

var (
	splitProposed = uint8(slices.Index(chain.TaskStates, "SplitProposed"))
	disputed      = uint8(slices.Index(chain.TaskStates, "Disputed"))
)

// anvil #8 (= bloxchain recovery addr, only pays gas): anyone may call
var key = chain.Env("KEEPER_KEY", "0xdbda1821b80551c9d65939329250298aa3472ba22feea921c0cf5d620ea67b97")

func shouldFinalize(state uint8, now, deadline uint64) bool {
	return state == splitProposed && now > deadline
}

func shouldResolve(ruled []bool, now, deadline uint64) bool {
	return !slices.Contains(ruled, false) || now > deadline
}

func tick() error {
	head, err := chain.Client.HeaderByNumber(context.Background(), nil)
	if err != nil {
		return err
	}
	now := head.Time
	n, err := chain.Read[*big.Int](chain.Escrow, "taskCount")
	if err != nil {
		return err
	}
	for i := int64(1); i <= n.Int64(); i++ {
		id := big.NewInt(i)
		t, err := chain.GetTask(id)
		if err != nil {
			return err
		}
		if shouldFinalize(t.State, now, t.Deadline) {
			h, err := chain.Send(key, chain.Escrow, "finalize", id)
			if err != nil {
				return err
			}
			chain.Log("keeper", "finalize task", i, h.Hex())
		} else if t.State == disputed {
			d, err := chain.GetDispute(id)
			if err != nil {
				return err
			}
			if d.Done {
				continue
			}
			ruled := make([]bool, len(d.Resolvers))
			for j, r := range d.Resolvers {
				x, err := chain.Read[[]uint16](chain.Staking, "rulingOf", id, r)
				if err != nil {
					return err
				}
				ruled[j] = len(x) > 0
			}
			if shouldResolve(ruled, now, d.Deadline) {
				h, err := chain.Send(key, chain.Staking, "resolve", id)
				if err != nil {
					return err
				}
				chain.Log("keeper", "resolve dispute", i, h.Hex())
			}
		}
	}
	return nil
}

func main() {
	chain.Init()
	pk, err := crypto.HexToECDSA(strings.TrimPrefix(key, "0x"))
	if err != nil {
		panic(err)
	}
	chain.Log("keeper", "up as", crypto.PubkeyToAddress(pk.PublicKey).Hex())
	for {
		if err := tick(); err != nil {
			chain.Log("keeper", err.Error())
		}
		time.Sleep(3 * time.Second)
	}
}
