package pysandbox

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/snehendu098/herdr/internal/strategy/eval"
)

const (
	MAX_REASON_LEN   = 200
	MAX_STOP_PCT     = 100
	MAX_OUTPUT_BYTES = 8 << 20
)

var (
	ErrBadOutput      = errors.New("pysandbox: invalid strategy output")
	ErrStrategyFailed = errors.New("pysandbox: strategy raised")
	ErrOutputTooLarge = errors.New("pysandbox: output too large")
)

type output struct {
	Signals []eval.Signal `json:"signals"`
	Error   string        `json:"error"`
}

func parseOutput(raw []byte, bars int) ([]eval.Signal, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	var out output
	if err := dec.Decode(&out); err != nil || dec.More() {
		return nil, fmt.Errorf("%w: %v", ErrBadOutput, err)
	}
	if out.Error != "" {
		return nil, fmt.Errorf("%w: %s", ErrStrategyFailed, out.Error)
	}
	if len(out.Signals) != bars {
		return nil, fmt.Errorf("%w: %d signals for %d bars", ErrBadOutput, len(out.Signals), bars)
	}
	for i, s := range out.Signals {
		if err := checkSignal(s); err != nil {
			return nil, fmt.Errorf("%w: bar %d: %s", ErrBadOutput, i, err)
		}
	}
	return out.Signals, nil
}

func checkSignal(s eval.Signal) error {
	switch {
	case s.Action != eval.Buy && s.Action != eval.Sell && s.Action != eval.Hold:
		return fmt.Errorf("signal must be buy|sell|hold, got %q", s.Action)
	case s.Stop != nil && (*s.Stop <= 0 || *s.Stop > MAX_STOP_PCT):
		return fmt.Errorf("stop must be in (0, %d]", MAX_STOP_PCT)
	case s.Target != nil && *s.Target <= 0:
		return errors.New("target must be positive")
	case len(s.Reason) > MAX_REASON_LEN:
		return fmt.Errorf("reason longer than %d", MAX_REASON_LEN)
	}
	return nil
}

// cappedBuffer keeps draining past its limit so a flooding child never blocks on a full pipe.
// bytes.Buffer is not embedded: its ReadFrom would let io.Copy bypass the cap.
type cappedBuffer struct {
	buf        bytes.Buffer
	limit      int
	overflowed bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	room := b.limit - b.buf.Len()
	if len(p) > room {
		b.overflowed = true
		b.buf.Write(p[:max(room, 0)])
		return len(p), nil
	}
	return b.buf.Write(p)
}

func (b *cappedBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *cappedBuffer) String() string { return b.buf.String() }

// A user exception reported on stdout wins; otherwise any run failure is returned as is.
func interpret(stdout []byte, overflowed bool, runErr error, bars int) ([]eval.Signal, error) {
	if overflowed {
		return nil, ErrOutputTooLarge
	}
	signals, err := parseOutput(stdout, bars)
	if runErr == nil || errors.Is(err, ErrStrategyFailed) {
		return signals, err
	}
	return nil, runErr
}
