package pysandbox

import (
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

func TestCappedBufferRejectsFlood(t *testing.T) {
	buf := &cappedBuffer{limit: 4}
	if _, err := buf.Write([]byte("12345")); err == nil {
		t.Fatal("want overflow error")
	}
}
