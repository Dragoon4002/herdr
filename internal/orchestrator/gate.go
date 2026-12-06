package orchestrator

import (
	"errors"
	"sync"
	"time"
)

const (
	TRIGGER_MAX_RUNNING     = 2
	TRIGGER_TIMEOUT         = 10 * time.Minute
	AGENT_COMMITTEE_PER_DAY = 20
	AGENT_COMMITTEE_RL_KEY  = "orchestrator:agent_committee"
)

var (
	ErrAssetRunning = errors.New("orchestrator: a run for this asset is already in progress")
	ErrGateFull     = errors.New("orchestrator: too many pipeline runs in progress")
	ErrCommitteeCap = errors.New("orchestrator: daily agent committee cap reached")
)

// runGate caps manual pipeline runs: one per asset, a few in total.
type runGate struct {
	mu      sync.Mutex
	running map[string]bool
}

func (g *runGate) start(asset string) (func(), error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.running[asset] {
		return nil, ErrAssetRunning
	}
	if len(g.running) >= TRIGGER_MAX_RUNNING {
		return nil, ErrGateFull
	}
	if g.running == nil {
		g.running = map[string]bool{}
	}
	g.running[asset] = true
	return func() {
		g.mu.Lock()
		defer g.mu.Unlock()
		delete(g.running, asset)
	}, nil
}
