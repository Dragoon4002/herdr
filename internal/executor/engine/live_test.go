package engine

import (
	"context"
	"testing"
)

func TestBackendFollowsSettings(t *testing.T) {
	url := "http://rpc-a.invalid"
	l := &Live{RPCURL: func(context.Context) (string, error) { return url, nil }}
	defer l.Close()
	first, err := l.backend(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if same, _ := l.backend(context.Background()); same != first {
		t.Fatal("redialled unchanged url")
	}
	url = "http://rpc-b.invalid"
	if next, _ := l.backend(context.Background()); next == first || l.evmURL != url {
		t.Fatal("kept stale rpc after settings change")
	}
}
