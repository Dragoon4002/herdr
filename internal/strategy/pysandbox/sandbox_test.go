package pysandbox

import (
	"context"
	"errors"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const testImage = "herdr-pysandbox:test"

var buildOnce = sync.OnceValue(func() error {
	return exec.Command("docker", "build", "-q", "-t", testImage, "../../../sandbox").Run()
})

func dockerRunner(t *testing.T, timeout time.Duration) Runner {
	t.Helper()
	if testing.Short() {
		t.Skip("needs docker")
	}
	if err := exec.Command("docker", "info").Run(); err != nil {
		t.Skip("docker unavailable")
	}
	if err := buildOnce(); err != nil {
		t.Fatalf("build sandbox image: %v", err)
	}
	return Runner{Image: testImage, Timeout: timeout}
}

func closes(values ...float64) []eval.Candle {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	out := make([]eval.Candle, len(values))
	for i, v := range values {
		out[i] = eval.Candle{TS: start.Add(time.Duration(i) * time.Hour), Open: v, High: v, Low: v, Close: v}
	}
	return out
}

const momentum = `
import numpy as np

def on_bar(history):
    print("debug output must not break the protocol")
    if len(history) < 2:
        return {"signal": "hold"}
    if history["c"].iloc[-1] > history["c"].iloc[-2]:
        return {"signal": "buy", "stop": 2.5}
    if np.isclose(history["c"].iloc[-1], history["c"].iloc[-2]):
        return {"signal": "hold"}
    return {"signal": "sell", "reason": "down"}
`

func TestSignalRoundTrip(t *testing.T) {
	r := dockerRunner(t, 60*time.Second)
	got, err := r.Signals(context.Background(), momentum, closes(1, 2, 2, 1))
	if err != nil {
		t.Fatal(err)
	}
	actions := []string{got[0].Action, got[1].Action, got[2].Action, got[3].Action}
	if !slices.Equal(actions, []string{"hold", "buy", "hold", "sell"}) || *got[1].Stop != 2.5 || got[3].Reason != "down" {
		t.Fatalf("got %+v", got)
	}
}

func TestHistoryIsTheTrailingWindow(t *testing.T) {
	r := dockerRunner(t, 60*time.Second)
	values := make([]float64, spec.WINDOW_BARS+5)
	source := "def on_bar(history):\n    return {'signal': 'hold', 'reason': str(len(history))}\n"
	got, err := r.Signals(context.Background(), source, closes(values...))
	if err != nil {
		t.Fatal(err)
	}
	if got[0].Reason != "1" || got[len(got)-1].Reason != strconv.Itoa(spec.WINDOW_BARS) {
		t.Fatalf("first %q last %q", got[0].Reason, got[len(got)-1].Reason)
	}
}

func TestTooManyBarsRejectedBeforeDocker(t *testing.T) {
	r := Runner{Image: "unused", Timeout: time.Second}
	if _, err := r.Signals(context.Background(), "", make([]eval.Candle, spec.MAX_BARS+1)); !errors.Is(err, ErrTooManyBars) {
		t.Fatalf("err %v", err)
	}
}

func TestUserExceptionIsReported(t *testing.T) {
	r := dockerRunner(t, 60*time.Second)
	_, err := r.Signals(context.Background(), "def on_bar(h):\n    return 1/0\n", closes(1))
	if err == nil || !strings.Contains(err.Error(), "ZeroDivisionError") {
		t.Fatalf("err %v", err)
	}
}

func TestTimeoutKillsContainer(t *testing.T) {
	r := dockerRunner(t, 3*time.Second)
	started := time.Now()
	_, err := r.Signals(context.Background(), "def on_bar(h):\n    while True:\n        pass\n", closes(1))
	if !errors.Is(err, ErrTimeout) {
		t.Fatalf("err %v", err)
	}
	if elapsed := time.Since(started); elapsed > 20*time.Second {
		t.Fatalf("took %v", elapsed)
	}
	out, _ := exec.Command("docker", "ps", "-aq", "--filter", "ancestor="+testImage).Output()
	if len(strings.TrimSpace(string(out))) > 0 {
		t.Fatalf("container left behind: %s", out)
	}
}

func TestOutputFloodIsReportedNotTimedOut(t *testing.T) {
	r := dockerRunner(t, 60*time.Second)
	source := `
import os

def on_bar(history):
    written = 0
    while written < 9 << 20:
        written += os.write(1, b"x" * 65536)
    return {"signal": "hold"}
`
	if _, err := r.Signals(context.Background(), source, closes(1)); !errors.Is(err, ErrOutputTooLarge) {
		t.Fatalf("err %v", err)
	}
}

func TestNetworkIsUnreachable(t *testing.T) {
	r := dockerRunner(t, 60*time.Second)
	source := `
import socket

def on_bar(history):
    try:
        socket.create_connection(("1.1.1.1", 53), timeout=3).close()
        return {"signal": "buy", "reason": "online"}
    except OSError:
        return {"signal": "hold", "reason": "offline"}
`
	got, err := r.Signals(context.Background(), source, closes(1))
	if err != nil || got[0].Reason != "offline" {
		t.Fatalf("got %+v err %v", got, err)
	}
}
