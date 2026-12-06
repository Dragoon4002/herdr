package identity

import (
	"bytes"
	"crypto/sha512"
	"encoding/json"
	"fmt"
	"math/big"
	"slices"
	"strings"
)

const (
	REGISTRY      = "herdr"
	PROTOCOL      = "hcs-10"
	AGENT_VERSION = "1.0"
	NO_UID        = "0"
	BASE58        = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"
)

// HCS-11 AIAgentCapability values: text generation, market intelligence, transaction analytics.
var DefaultSkills = []int{0, 9, 10}

type Params struct {
	Name     string
	Version  string
	Protocol string
	NativeID string
	Registry string
	Skills   []int
	UID      string
}

// UAID follows HCS-14: only the six identity fields are hashed; uid and routing params sit outside the hash.
func UAID(p Params) string {
	uid := strings.TrimSpace(p.UID)
	if uid == "" {
		uid = NO_UID
	}
	registry, protocol := strings.ToLower(strings.TrimSpace(p.Registry)), strings.ToLower(strings.TrimSpace(p.Protocol))
	return fmt.Sprintf("uaid:aid:%s;uid=%s;registry=%s;proto=%s;nativeId=%s",
		base58(sha384Of(canonical(p))), uid, registry, protocol, strings.TrimSpace(p.NativeID))
}

func NativeID(account string) string { return "hedera:testnet:" + account }

func canonical(p Params) []byte {
	skills := slices.Clone(p.Skills)
	slices.Sort(skills)
	if skills == nil {
		skills = []int{}
	}
	// encoding/json writes map keys sorted, which is the canonical order HCS-14 asks for.
	fields := map[string]any{
		"name": strings.TrimSpace(p.Name), "version": strings.TrimSpace(p.Version),
		"protocol": strings.ToLower(strings.TrimSpace(p.Protocol)), "nativeId": strings.TrimSpace(p.NativeID),
		"registry": strings.ToLower(strings.TrimSpace(p.Registry)), "skills": skills,
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(fields)
	return bytes.TrimRight(buf.Bytes(), "\n")
}

func sha384Of(b []byte) []byte {
	sum := sha512.Sum384(b)
	return sum[:]
}

func base58(b []byte) string {
	n := new(big.Int).SetBytes(b)
	var out []byte
	radix, mod := big.NewInt(58), new(big.Int)
	for n.Sign() > 0 {
		n.DivMod(n, radix, mod)
		out = append(out, BASE58[mod.Int64()])
	}
	for _, c := range b {
		if c != 0 {
			break
		}
		out = append(out, BASE58[0])
	}
	slices.Reverse(out)
	return string(out)
}
