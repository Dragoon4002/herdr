package identity

import "testing"

// Golden hash cross-checked with Python: json.dumps(sort_keys, compact) -> sha384 -> bitcoin base58.
const GOLDEN = "uaid:aid:nty8d6ZTcy6GYs5bMHuGAag2ZRft9zF1tnLdgJkTsoGHDdNRorQh7Z1RjGWNvFH7A;uid=0;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:0.0.4242"

func params() Params {
	return Params{Name: "Herdr Alpha AI", Version: "1.0", Protocol: "hcs-10", NativeID: NativeID("0.0.4242"),
		Registry: "herdr", Skills: []int{10, 0, 9}}
}

func TestUAIDGolden(t *testing.T) {
	if got := UAID(params()); got != GOLDEN {
		t.Fatalf("got %s", got)
	}
}

func TestUAIDNormalisesAndIgnoresUID(t *testing.T) {
	p := params()
	p.Registry, p.Protocol, p.Name, p.UID = " HERDR ", "HCS-10", " Herdr Alpha AI\n", "0xabc"
	want := "uaid:aid:nty8d6ZTcy6GYs5bMHuGAag2ZRft9zF1tnLdgJkTsoGHDdNRorQh7Z1RjGWNvFH7A;uid=0xabc;registry=herdr;proto=hcs-10;nativeId=hedera:testnet:0.0.4242"
	if got := UAID(p); got != want {
		t.Fatalf("got %s", got)
	}
}

func TestUAIDChangesWithIdentityFields(t *testing.T) {
	p := params()
	p.Name = "Herdr Beta AI"
	if UAID(p) == GOLDEN {
		t.Fatal("name not hashed")
	}
}

func TestBase58LeadingZeros(t *testing.T) {
	if got := base58([]byte{0, 0, 1}); got != "112" {
		t.Fatalf("got %s", got)
	}
}
