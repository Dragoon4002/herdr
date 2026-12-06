package hcs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"unicode/utf8"
)

const (
	MAX_MESSAGE_BYTES = 1024
	SUMMARY_FIELD     = "summary"
	ELLIPSIS          = "…"
)

var ErrTooLarge = errors.New("hcs: message exceeds 1024 bytes")

// Encode returns compact JSON; an oversized message only survives by shortening its summary.
func Encode(msg any) ([]byte, error) {
	body, err := marshal(msg)
	if err != nil || len(body) <= MAX_MESSAGE_BYTES {
		return body, err
	}
	var fields map[string]any
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	if err := dec.Decode(&fields); err != nil {
		return nil, ErrTooLarge
	}
	summary, ok := fields[SUMMARY_FIELD].(string)
	if !ok {
		return nil, ErrTooLarge
	}
	return trimSummary(fields, summary)
}

// Escaping makes encoded size non-linear in the summary, so binary search the longest prefix that fits.
func trimSummary(fields map[string]any, summary string) ([]byte, error) {
	var best []byte
	lo, hi := 0, len(summary)
	for lo <= hi {
		mid := (lo + hi) / 2
		fields[SUMMARY_FIELD] = truncate(summary, mid) + ELLIPSIS
		body, err := marshal(fields)
		if err != nil {
			return nil, err
		}
		if len(body) <= MAX_MESSAGE_BYTES {
			best, lo = body, mid+1
		} else {
			hi = mid - 1
		}
	}
	if best == nil {
		return nil, ErrTooLarge
	}
	return best, nil
}

func truncate(s string, maxBytes int) string {
	s = s[:min(maxBytes, len(s))]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func marshal(v any) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, fmt.Errorf("hcs: encode: %w", err)
	}
	return bytes.TrimRight(buf.Bytes(), "\n"), nil
}
