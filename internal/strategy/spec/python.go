package spec

import (
	"context"
	"encoding/json"
	"regexp"
)

const MAX_SOURCE_BYTES = 64 << 10

var onBarPattern = regexp.MustCompile(`(?m)^def on_bar\(`)

// ValidatePython checks a python strategy's metadata and source; paths are rooted at the request body.
func ValidatePython(ctx context.Context, meta json.RawMessage, source string, catalog Catalog) (Spec, []FieldError, error) {
	errs := checkSource(source)
	if schemaErrs := checkSchema(pythonMetaSchema, meta); len(schemaErrs) > 0 {
		return Spec{}, append(errs, prefixed("/spec", schemaErrs)...), nil
	}
	var s Spec
	if err := json.Unmarshal(meta, &s); err != nil {
		return Spec{}, append(errs, FieldError{Path: "/spec", Message: err.Error()}), nil
	}
	assetErrs, err := checkAssets(ctx, s.Assets, catalog)
	if err != nil {
		return Spec{}, nil, err
	}
	return s, append(errs, prefixed("/spec", assetErrs)...), nil
}

func checkSource(source string) []FieldError {
	switch {
	case len(source) > MAX_SOURCE_BYTES:
		return []FieldError{{Path: "/source", Message: "source larger than 64 KiB"}}
	case !onBarPattern.MatchString(source):
		return []FieldError{{Path: "/source", Message: "source must define a top-level on_bar(history)"}}
	}
	return nil
}

func prefixed(root string, errs []FieldError) []FieldError {
	out := make([]FieldError, len(errs))
	for i, e := range errs {
		out[i] = FieldError{Path: root + e.Path, Message: e.Message}
	}
	return out
}
