package pysandbox

import (
	"errors"
	"strings"
	"testing"
)

func TestParseOutputAcceptsValidSignals(t *testing.T) {
	got, err := parseOutput([]byte(`{"signals":[{"signal":"hold"},{"signal":"buy","stop":2,"target":5,"reason":"dip"}]}`), 2)
	if err != nil || got[1].Action != "buy" || *got[1].Stop != 2 {
		t.Fatalf("got %+v err %v", got, err)
	}
}

func TestParseOutputRejects(t *testing.T) {
	cases := map[string]string{
		"unknown field":   `{"signals":[{"signal":"hold","size":9}]}`,
		"unknown signal":  `{"signals":[{"signal":"short"}]}`,
		"missing signal":  `{"signals":[{}]}`,
		"wrong count":     `{"signals":[{"signal":"hold"},{"signal":"hold"}]}`,
		"bad stop":        `{"signals":[{"signal":"buy","stop":150}]}`,
		"negative target": `{"signals":[{"signal":"buy","target":-1}]}`,
		"long reason":     `{"signals":[{"signal":"hold","reason":"` + strings.Repeat("x", MAX_REASON_LEN+1) + `"}]}`,
		"trailing data":   `{"signals":[{"signal":"hold"}]} {}`,
		"not json":        `hello`,
		"user error":      `{"error":"ZeroDivisionError: division by zero"}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := parseOutput([]byte(raw), 1); err == nil {
				t.Fatal("want error")
			}
		})
	}
}

func TestCappedBufferDrainsAndFlagsOverflow(t *testing.T) {
	buf := &cappedBuffer{limit: 4}
	n, err := buf.Write([]byte("12345"))
	if n != 5 || err != nil || !buf.overflowed || buf.String() != "1234" {
		t.Fatalf("n %d err %v overflow %v buf %q", n, err, buf.overflowed, buf.String())
	}
}

func TestInterpretNeverDiscardsRunErrors(t *testing.T) {
	valid := []byte(`{"signals":[{"signal":"hold"}]}`)
	runErr := errors.New("exit status 137")
	cases := map[string]struct {
		stdout   []byte
		overflow bool
		runErr   error
		want     error
	}{
		"overflow":           {valid, true, nil, ErrOutputTooLarge},
		"crash after output": {valid, false, runErr, runErr},
		"user exception":     {[]byte(`{"error":"ValueError: x"}`), false, runErr, ErrStrategyFailed},
		"crash no output":    {nil, false, runErr, runErr},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := interpret(tc.stdout, tc.overflow, tc.runErr, 1); !errors.Is(err, tc.want) {
				t.Fatalf("err %v want %v", err, tc.want)
			}
		})
	}
	if got, err := interpret(valid, false, nil, 1); err != nil || got[0].Action != "hold" {
		t.Fatalf("clean run: %+v %v", got, err)
	}
}
