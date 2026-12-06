package spec

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

const SCHEMA_URL = "https://herdr.local/strategy-spec.json"

//go:embed schema.json
var SchemaJSON []byte

var (
	specSchema, pythonMetaSchema = mustCompile()
	printer                      = message.NewPrinter(language.English)
)

type Catalog interface {
	Symbols(ctx context.Context) ([]string, error)
}

type FieldError struct {
	Path    string `json:"path"`
	Message string `json:"message"`
}

func Validate(ctx context.Context, raw json.RawMessage, catalog Catalog) (Spec, []FieldError, error) {
	if errs := checkSchema(specSchema, raw); len(errs) > 0 {
		return Spec{}, errs, nil
	}
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil {
		return Spec{}, []FieldError{{Path: "", Message: err.Error()}}, nil
	}
	errs := checkSemantics(s)
	assetErrs, err := checkAssets(ctx, s.Assets, catalog)
	if err != nil {
		return Spec{}, nil, err
	}
	return s, append(errs, assetErrs...), nil
}

func mustCompile() (spec, pythonMeta *jsonschema.Schema) {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(SchemaJSON))
	if err != nil {
		panic(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource(SCHEMA_URL, doc); err != nil {
		panic(err)
	}
	return c.MustCompile(SCHEMA_URL), c.MustCompile(SCHEMA_URL + "#/$defs/python_meta")
}

func checkSchema(schema *jsonschema.Schema, raw json.RawMessage) []FieldError {
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return []FieldError{{Path: "", Message: "invalid json: " + err.Error()}}
	}
	var verr *jsonschema.ValidationError
	if err := schema.Validate(doc); errors.As(err, &verr) {
		return leafErrors(verr, nil)
	}
	return nil
}

func leafErrors(e *jsonschema.ValidationError, acc []FieldError) []FieldError {
	if len(e.Causes) == 0 {
		fe := FieldError{Path: pointer(e.InstanceLocation...), Message: e.ErrorKind.LocalizedString(printer)}
		if !slices.Contains(acc, fe) {
			acc = append(acc, fe)
		}
		return acc
	}
	for _, cause := range e.Causes {
		acc = leafErrors(cause, acc)
	}
	return acc
}

func pointer(parts ...string) string {
	if len(parts) == 0 {
		return ""
	}
	return "/" + strings.Join(parts, "/")
}

func checkAssets(ctx context.Context, assets []string, catalog Catalog) ([]FieldError, error) {
	known, err := catalog.Symbols(ctx)
	if err != nil {
		return nil, fmt.Errorf("spec: token catalog: %w", err)
	}
	var errs []FieldError
	for i, asset := range assets {
		if !slices.Contains(known, asset) {
			errs = append(errs, FieldError{Path: pointer("assets", fmt.Sprint(i)), Message: fmt.Sprintf("unknown asset %q", asset)})
		}
	}
	return errs, nil
}
