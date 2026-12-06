package spec

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

type fakeCatalog []string

func (f fakeCatalog) Symbols(context.Context) ([]string, error) { return f, nil }

type brokenCatalog struct{}

func (brokenCatalog) Symbols(context.Context) ([]string, error) { return nil, errors.New("down") }

const validSpec = `{
  "assets": ["HBAR"],
  "venue": "saucerswap",
  "timeframe": "1h",
  "indicators": {
    "rsi": {"type": "rsi", "params": {"period": 14}},
    "macd": {"type": "macd", "params": {"fast": 12, "slow": 26, "signal": 9}},
    "bb": {"type": "bollinger", "params": {"period": 20, "k": 2}}
  },
  "entry": {"all": [{"lt": ["rsi", 30]}, {"cross_above": ["macd", "macd.signal"]}]},
  "exit": {"any": [{"gt": ["close", "bb.upper"]}], "stop": 2, "target": 5},
  "sizing": {"type": "risk_pct", "value": 1},
  "filters": {"forecast_p_up_gte": 0.7},
  "require_committee": false
}`

func withPatch(t *testing.T, patch func(m map[string]any)) json.RawMessage {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(validSpec), &m); err != nil {
		t.Fatal(err)
	}
	patch(m)
	raw, _ := json.Marshal(m)
	return raw
}

func validate(t *testing.T, raw json.RawMessage) []FieldError {
	t.Helper()
	_, errs, err := Validate(context.Background(), raw, fakeCatalog{"HBAR", "USDC", "NVDA"})
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

func hasError(errs []FieldError, path, fragment string) bool {
	for _, e := range errs {
		if e.Path == path && strings.Contains(e.Message, fragment) {
			return true
		}
	}
	return false
}

func TestValidSpecParses(t *testing.T) {
	s, errs, err := Validate(context.Background(), json.RawMessage(validSpec), fakeCatalog{"HBAR"})
	if err != nil || len(errs) > 0 {
		t.Fatalf("errs %v err %v", errs, err)
	}
	if *s.Exit.Stop != 2 || s.Entry.All[1].Op != "cross_above" || s.Entry.All[1].Right.Ref != "macd.signal" {
		t.Fatalf("parsed %+v", s)
	}
	if s.Entry.All[0].Right.IsRef() || s.Entry.All[0].Right.Value != 30 {
		t.Fatalf("operand %+v", s.Entry.All[0].Right)
	}
}

func TestValidationErrorsArePathQualified(t *testing.T) {
	cases := []struct {
		name, path, fragment string
		patch                func(m map[string]any)
	}{
		{"missing timeframe", "", "timeframe", func(m map[string]any) { delete(m, "timeframe") }},
		{"bad timeframe", "/timeframe", "", func(m map[string]any) { m["timeframe"] = "7m" }},
		{"zero period", "/indicators/rsi/params/period", "", func(m map[string]any) {
			m["indicators"].(map[string]any)["rsi"] = map[string]any{"type": "rsi", "params": map[string]any{"period": 0}}
		}},
		{"unknown op", "/entry/all/0", "", func(m map[string]any) {
			m["entry"] = map[string]any{"all": []any{map[string]any{"near": []any{"rsi", 1}}}}
		}},
		{"unknown ref", "/entry/all/0/lt/0", "rsx", func(m map[string]any) {
			m["entry"] = map[string]any{"all": []any{map[string]any{"lt": []any{"rsx", 30}}}}
		}},
		{"bad line", "/exit/any/0/gt/1", "bb.mid", func(m map[string]any) {
			m["exit"] = map[string]any{"any": []any{map[string]any{"gt": []any{"close", "bb.mid"}}}}
		}},
		{"unknown asset", "/assets/0", "DOGE", func(m map[string]any) { m["assets"] = []any{"DOGE"} }},
		{"risk without stop", "/sizing/type", "stop", func(m map[string]any) {
			m["exit"] = map[string]any{"any": []any{map[string]any{"gt": []any{"rsi", 70}}}}
		}},
		{"macd fast>=slow", "/indicators/macd/params", "fast", func(m map[string]any) {
			m["indicators"].(map[string]any)["macd"] = map[string]any{"type": "macd", "params": map[string]any{"fast": 30, "slow": 26, "signal": 9}}
		}},
		{"warmup beyond window", "/indicators/rsi/params", "warmup", func(m map[string]any) {
			m["indicators"].(map[string]any)["rsi"] = map[string]any{"type": "rsi", "params": map[string]any{"period": 101}}
		}},
		{"macd warmup beyond window", "/indicators/macd/params", "warmup", func(m map[string]any) {
			m["indicators"].(map[string]any)["macd"] = map[string]any{"type": "macd", "params": map[string]any{"fast": 12, "slow": 90, "signal": 20}}
		}},
		{"reserved name", "/indicators/close", "reserved", func(m map[string]any) {
			m["indicators"].(map[string]any)["close"] = map[string]any{"type": "sma", "params": map[string]any{"period": 3}}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			errs := validate(t, withPatch(t, tc.patch))
			if !hasError(errs, tc.path, tc.fragment) {
				t.Fatalf("want error at %q containing %q, got %+v", tc.path, tc.fragment, errs)
			}
		})
	}
}

func TestMalformedJSON(t *testing.T) {
	if errs := validate(t, json.RawMessage(`{"assets":`)); len(errs) != 1 || errs[0].Path != "" {
		t.Fatalf("errs %+v", errs)
	}
}

func TestCatalogFailureIsAnError(t *testing.T) {
	if _, _, err := Validate(context.Background(), json.RawMessage(validSpec), brokenCatalog{}); err == nil {
		t.Fatal("want error")
	}
}

func TestValidatePython(t *testing.T) {
	meta := `{"assets":["HBAR"],"venue":"sodax","timeframe":"1h","sizing":{"type":"risk_pct","value":1},"require_committee":false}`
	source := "def on_bar(history):\n    return {\"signal\": \"hold\"}\n"
	ctx, cat := context.Background(), fakeCatalog{"HBAR"}
	s, errs, err := ValidatePython(ctx, json.RawMessage(meta), source, cat)
	if err != nil || len(errs) > 0 || s.Timeframe != "1h" {
		t.Fatalf("errs %+v err %v", errs, err)
	}
	cases := []struct{ name, path, meta, source string }{
		{"no on_bar", "/source", meta, "x = 1"},
		{"too big", "/source", meta, "def on_bar(h):\n" + strings.Repeat("#", MAX_SOURCE_BYTES)},
		{"entry not allowed", "/spec", `{"assets":["HBAR"],"venue":"sodax","timeframe":"1h","sizing":{"type":"fixed","value":1},"entry":{}}`, source},
		{"missing meta", "/spec", ``, source},
		{"unknown asset", "/spec/assets/0", `{"assets":["DOGE"],"venue":"sodax","timeframe":"1h","sizing":{"type":"fixed","value":1}}`, source},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, errs, err := ValidatePython(ctx, json.RawMessage(tc.meta), tc.source, cat)
			if err != nil || !hasError(errs, tc.path, "") {
				t.Fatalf("want %q got %+v err %v", tc.path, errs, err)
			}
		})
	}
}

// Market data only stores 1m/1h/1d candles; any other timeframe would fail at backtest time.
func TestTimeframeLimitedToStoredCandles(t *testing.T) {
	for _, tf := range []string{"5m", "15m", "4h"} {
		errs := validate(t, withPatch(t, func(m map[string]any) { m["timeframe"] = tf }))
		if !hasError(errs, "/timeframe", "") {
			t.Fatalf("%s accepted: %v", tf, errs)
		}
	}
}
