package spec

import (
	"fmt"
	"maps"
	"slices"
	"strings"
)

func checkSemantics(s Spec) []FieldError {
	errs := checkIndicators(s.Indicators)
	errs = append(errs, checkRule(s.Indicators, s.Entry, "entry")...)
	errs = append(errs, checkRule(s.Indicators, s.Exit.Rule, "exit")...)
	if s.Sizing.Type == SizingRiskPct && s.Exit.Stop == nil {
		errs = append(errs, FieldError{Path: "/sizing/type", Message: "risk_pct sizing requires exit.stop"})
	}
	return errs
}

func checkIndicators(indicators map[string]Indicator) []FieldError {
	var errs []FieldError
	for _, name := range slices.Sorted(maps.Keys(indicators)) {
		ind := indicators[name]
		if slices.Contains(PriceFields, name) {
			errs = append(errs, FieldError{Path: pointer("indicators", name), Message: "name is reserved for a price field"})
		}
		if ind.Type == "macd" && ind.Params["fast"] >= ind.Params["slow"] {
			errs = append(errs, FieldError{Path: pointer("indicators", name, "params"), Message: "fast must be less than slow"})
		}
		if warmup := WarmupBars(ind); warmup*WARMUP_MULTIPLE > WINDOW_BARS {
			errs = append(errs, FieldError{Path: pointer("indicators", name, "params"),
				Message: fmt.Sprintf("warmup of %d bars exceeds window %d / %d", warmup, WINDOW_BARS, WARMUP_MULTIPLE)})
		}
	}
	return errs
}

func WarmupBars(ind Indicator) int {
	if ind.Type == "macd" {
		return int(ind.Params["slow"] + ind.Params["signal"])
	}
	return int(ind.Params["period"])
}

func checkRule(indicators map[string]Indicator, rule Rule, section string) []FieldError {
	var errs []FieldError
	for key, conds := range map[string][]Condition{"all": rule.All, "any": rule.Any} {
		for i, c := range conds {
			for j, operand := range []Operand{c.Left, c.Right} {
				if msg := checkRef(indicators, operand); msg != "" {
					errs = append(errs, FieldError{Path: pointer(section, key, fmt.Sprint(i), c.Op, fmt.Sprint(j)), Message: msg})
				}
			}
		}
	}
	return errs
}

func checkRef(indicators map[string]Indicator, o Operand) string {
	if !o.IsRef() || slices.Contains(PriceFields, o.Ref) {
		return ""
	}
	name, line := SplitRef(o.Ref)
	ind, ok := indicators[name]
	if !ok {
		return fmt.Sprintf("unknown reference %q", o.Ref)
	}
	if line != "" && !slices.Contains(IndicatorLines[ind.Type], line) {
		return fmt.Sprintf("%q: %s has lines %v", o.Ref, ind.Type, IndicatorLines[ind.Type])
	}
	return ""
}

func SplitRef(ref string) (name, line string) {
	name, line, _ = strings.Cut(ref, ".")
	return name, line
}
