package llm

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

const SCHEMA_NAME = "response"

var errNoChoices = errors.New("llm: response has no choices")

type openaiProvider struct {
	client openai.Client
	model  string
}

func newOpenAI(b Binding, client *http.Client) provider {
	opts := []option.RequestOption{
		option.WithBaseURL(b.Conn.BaseURL),
		option.WithHTTPClient(client),
		option.WithMaxRetries(MAX_RETRIES),
		option.WithAPIKey(b.Conn.APIKey),
	}
	if b.Conn.APIKey == "" {
		opts = append(opts, option.WithHeaderDel("authorization"))
	}
	for k, v := range b.Conn.Headers {
		opts = append(opts, option.WithHeader(k, v))
	}
	for k, v := range b.Conn.ExtraParams {
		opts = append(opts, option.WithJSONSet(k, v))
	}
	return &openaiProvider{client: openai.NewClient(opts...), model: b.Model}
}

func (p *openaiProvider) complete(ctx context.Context, req *model.LLMRequest, strict bool) (*model.LLMResponse, error) {
	params := openai.ChatCompletionNewParams{Model: p.model, Messages: openaiMessages(req), Tools: openaiTools(req)}
	if req.Config != nil && req.Config.MaxOutputTokens > 0 {
		params.MaxTokens = openai.Int(int64(req.Config.MaxOutputTokens))
	}
	if req.Config != nil && req.Config.Temperature != nil {
		params.Temperature = openai.Float(float64(*req.Config.Temperature))
	}
	if schema := responseSchema(req); schema != nil {
		applyOpenAIFormat(&params, schema, strict)
	}
	res, err := p.client.Chat.Completions.New(ctx, params)
	if err != nil {
		return nil, err
	}
	return fromOpenAI(res)
}

func applyOpenAIFormat(params *openai.ChatCompletionNewParams, schema *genai.Schema, strict bool) {
	if strict {
		params.ResponseFormat.OfJSONSchema = &shared.ResponseFormatJSONSchemaParam{JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
			Name: SCHEMA_NAME, Strict: openai.Bool(true), Schema: schemaJSON(schema),
		}}
		return
	}
	params.ResponseFormat.OfJSONObject = &shared.ResponseFormatJSONObjectParam{}
	params.Messages = append(params.Messages, openai.SystemMessage(jsonModeInstruction(schema)))
}

func openaiMessages(req *model.LLMRequest) []openai.ChatCompletionMessageParamUnion {
	var out []openai.ChatCompletionMessageParamUnion
	if sys := systemText(req); sys != "" {
		out = append(out, openai.SystemMessage(sys))
	}
	for _, c := range req.Contents {
		if c == nil {
			continue
		}
		if c.Role == genai.RoleModel {
			out = append(out, openaiAssistant(c))
			continue
		}
		out = append(out, openaiUser(c)...)
	}
	return out
}

func openaiUser(c *genai.Content) []openai.ChatCompletionMessageParamUnion {
	var out []openai.ChatCompletionMessageParamUnion
	for _, p := range c.Parts {
		if p != nil && p.FunctionResponse != nil {
			out = append(out, openai.ToolMessage(jsonString(p.FunctionResponse.Response), p.FunctionResponse.ID))
		}
	}
	if text := partsText(c.Parts); text != "" {
		out = append(out, openai.UserMessage(text))
	}
	return out
}

func openaiAssistant(c *genai.Content) openai.ChatCompletionMessageParamUnion {
	msg := openai.ChatCompletionAssistantMessageParam{}
	if text := partsText(c.Parts); text != "" {
		msg.Content.OfString = openai.String(text)
	}
	for _, p := range c.Parts {
		if p == nil || p.FunctionCall == nil {
			continue
		}
		msg.ToolCalls = append(msg.ToolCalls, openai.ChatCompletionMessageToolCallUnionParam{OfFunction: &openai.ChatCompletionMessageFunctionToolCallParam{
			ID:       p.FunctionCall.ID,
			Function: openai.ChatCompletionMessageFunctionToolCallFunctionParam{Name: p.FunctionCall.Name, Arguments: jsonString(p.FunctionCall.Args)},
		}})
	}
	return openai.ChatCompletionMessageParamUnion{OfAssistant: &msg}
}

func openaiTools(req *model.LLMRequest) []openai.ChatCompletionToolUnionParam {
	var out []openai.ChatCompletionToolUnionParam
	for _, d := range declarations(req) {
		out = append(out, openai.ChatCompletionFunctionTool(shared.FunctionDefinitionParam{
			Name: d.Name, Description: openai.String(d.Description), Parameters: parameters(d),
		}))
	}
	return out
}

func fromOpenAI(res *openai.ChatCompletion) (*model.LLMResponse, error) {
	if len(res.Choices) == 0 {
		return nil, errNoChoices
	}
	msg := res.Choices[0].Message
	parts := []*genai.Part{}
	if msg.Content != "" {
		parts = append(parts, genai.NewPartFromText(msg.Content))
	}
	for _, tc := range msg.ToolCalls {
		fn := tc.AsFunction()
		parts = append(parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: fn.ID, Name: fn.Function.Name, Args: parseArgs(fn.Function.Arguments)}})
	}
	return &model.LLMResponse{
		Content:       &genai.Content{Role: genai.RoleModel, Parts: parts},
		UsageMetadata: usageMetadata(res.Usage.PromptTokens, res.Usage.CompletionTokens),
		FinishReason:  genai.FinishReasonStop,
		TurnComplete:  true,
	}, nil
}

// usageMetadata returns nil for a reply without usage so the gateway books its estimate instead.
func usageMetadata(in, out int64) *genai.GenerateContentResponseUsageMetadata {
	if in+out == 0 {
		return nil
	}
	return &genai.GenerateContentResponseUsageMetadata{
		PromptTokenCount: int32(in), CandidatesTokenCount: int32(out), TotalTokenCount: int32(in + out),
	}
}

func parseArgs(raw string) map[string]any {
	args := map[string]any{}
	_ = json.Unmarshal([]byte(raw), &args)
	return args
}

func jsonString(v any) string {
	raw, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(raw)
}

func httpClient(c Connection) (*http.Client, error) {
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = DEFAULT_TIMEOUT
	}
	cfg, err := tlsConfig(c)
	if err != nil {
		return nil, err
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = cfg
	return &http.Client{Timeout: timeout, Transport: transport}, nil
}

func tlsConfig(c Connection) (*tls.Config, error) {
	switch c.TLSMode {
	case TLSSkip:
		// User opted in per connection (self-signed LAN box); the UI warns.
		return &tls.Config{InsecureSkipVerify: true}, nil //nolint:gosec
	case TLSCustomCA:
		pool := x509.NewCertPool()
		if !pool.AppendCertsFromPEM([]byte(c.CAPEM)) {
			return nil, errors.New("llm: custom CA PEM invalid")
		}
		return &tls.Config{RootCAs: pool}, nil
	}
	return &tls.Config{}, nil
}
