package pysandbox

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/spec"
)

const (
	DEFAULT_IMAGE    = "herdr-pysandbox"
	DEFAULT_TIMEOUT  = 60 * time.Second
	REMOVE_TIMEOUT   = 10 * time.Second
	MAX_STDERR_BYTES = 64 << 10
	NOBODY           = "65534:65534"
)

var (
	ErrTimeout     = errors.New("pysandbox: wall-clock timeout")
	ErrTooManyBars = fmt.Errorf("pysandbox: more than %d bars", spec.MAX_BARS)
)

type Runner struct {
	Image   string
	Timeout time.Duration
}

type request struct {
	Source  string        `json:"source"`
	Window  int           `json:"window"`
	Candles []eval.Candle `json:"candles"`
}

func (r Runner) Signals(ctx context.Context, source string, candles []eval.Candle) ([]eval.Signal, error) {
	if len(candles) > spec.MAX_BARS {
		return nil, ErrTooManyBars
	}
	input, err := json.Marshal(request{Source: source, Window: spec.WINDOW_BARS, Candles: candles})
	if err != nil {
		return nil, fmt.Errorf("pysandbox: encode: %w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, r.Timeout)
	defer cancel()
	stdout, overflowed, err := r.run(ctx, input)
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return nil, ErrTimeout
	}
	return interpret(stdout, overflowed, err, len(candles))
}

func (r Runner) run(ctx context.Context, input []byte) (stdout []byte, overflowed bool, err error) {
	name := containerName()
	cmd := exec.CommandContext(ctx, "docker", r.args(name)...)
	out := &cappedBuffer{limit: MAX_OUTPUT_BYTES}
	stderr := &cappedBuffer{limit: MAX_STDERR_BYTES}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = bytes.NewReader(input), out, stderr
	// Killing the docker CLI does not stop the container, so remove it explicitly.
	cmd.Cancel = func() error {
		removeContainer(name)
		return cmd.Process.Kill()
	}
	cmd.WaitDelay = REMOVE_TIMEOUT
	if err := cmd.Run(); err != nil {
		return out.Bytes(), out.overflowed, fmt.Errorf("pysandbox: run: %w: %s", err, stderr.String())
	}
	return out.Bytes(), out.overflowed, nil
}

func (r Runner) args(name string) []string {
	return []string{
		"run", "--rm", "-i", "--name", name,
		"--network", "none", "--read-only",
		"--memory", "256m", "--memory-swap", "256m", "--cpus", "0.5", "--pids-limit", "64",
		"--cap-drop", "ALL", "--security-opt", "no-new-privileges", "--user", NOBODY,
		r.Image,
	}
}

func removeContainer(name string) {
	ctx, cancel := context.WithTimeout(context.Background(), REMOVE_TIMEOUT)
	defer cancel()
	_ = exec.CommandContext(ctx, "docker", "rm", "-f", name).Run()
}

func containerName() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "herdr-py-" + hex.EncodeToString(b)
}
