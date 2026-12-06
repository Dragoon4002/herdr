package llm

import (
	"context"
	"net/http"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"google.golang.org/adk/model"
	"google.golang.org/genai"
)

type anthropicProvider struct {
	client anthropic.Client
	model  string
}

func newAnthropic(b Binding, client *http.Client) provider {
	opts := []option.RequestOption{
		option.WithHTTPClient(client),
		option.WithMaxRetries(MAX_RETRIES),
		option.WithAPIKey(b.Conn.APIKey),
	}
	if b.Conn.BaseURL != "" {
		opts = append(opts, option.WithBaseURL(b.Conn.BaseURL))
	}
	for k, v := range b.Conn.Headers {
		opts = append(opts, option.WithHeader(k, v))
	}
	for k, v := range b.Conn.ExtraParams {
		opts = append(opts, option.WithJSONSet(k, v))
	}
	return &anthropicProvider{client: anthropic.NewClient(opts...), model: b.Model}
}

func (p *anthropicProvider) complete(ctx context.Context, req *model.LLMRequest, strict bool) (*model.LLMResponse, error) {
	params := anthropic.MessageNewParams{
		Model: anthropic.Model(p.model), MaxTokens: maxTokens(req),
		Messages: anthropicMessages(req), Tools: anthropicTools(req),
	}
	if req.Config != nil && req.Config.Temperature != nil {
		params.Temperature = anthropic.Float(float64(*req.Config.Temperature))
	}
	system := systemText(req)
	if schema := responseSchema(req); schema != nil && strict {
		params.OutputConfig.Format = anthropic.JSONOutputFormatParam{Schema: schemaJSON(schema)}
	} else if schema != nil {
		system += "\n\n" + jsonModeInstruction(schema)
	}
	if system != "" {
		params.System = []anthropic.TextBlockParam{{Text: system}}
	}
	res, err := p.client.Messages.New(ctx, params)
	if err != nil {
		return nil, err
	}
	return fromAnthropic(res), nil
}

func anthropicMessages(req *model.LLMRequest) []anthropic.MessageParam {
	var out []anthropic.MessageParam
	for _, c := range req.Contents {
		if c == nil {
			continue
		}
		blocks := anthropicBlocks(c)
		if len(blocks) == 0 {
			continue
		}
		if c.Role == genai.RoleModel {
			out = append(out, anthropic.NewAssistantMessage(blocks...))
			continue
		}
		out = append(out, anthropic.NewUserMessage(blocks...))
	}
	return out
}

func anthropicBlocks(c *genai.Content) []anthropic.ContentBlockParamUnion {
	var out []anthropic.ContentBlockParamUnion
	for _, p := range c.Parts {
		switch {
		case p == nil || p.Thought:
		case p.FunctionCall != nil:
			out = append(out, anthropic.NewToolUseBlock(p.FunctionCall.ID, p.FunctionCall.Args, p.FunctionCall.Name))
		case p.FunctionResponse != nil:
			out = append(out, anthropic.NewToolResultBlock(p.FunctionResponse.ID, jsonString(p.FunctionResponse.Response), false))
		case p.Text != "":
			out = append(out, anthropic.NewTextBlock(p.Text))
		}
	}
	return out
}

func anthropicTools(req *model.LLMRequest) []anthropic.ToolUnionParam {
	var out []anthropic.ToolUnionParam
	for _, d := range declarations(req) {
		schema := parameters(d)
		input := anthropic.ToolInputSchemaParam{Properties: schema["properties"]}
		if required, ok := schema["required"].([]any); ok {
			for _, r := range required {
				input.Required = append(input.Required, r.(string))
			}
		}
		out = append(out, anthropic.ToolUnionParam{OfTool: &anthropic.ToolParam{
			Name: d.Name, Description: anthropic.String(d.Description), InputSchema: input,
		}})
	}
	return out
}

func fromAnthropic(res *anthropic.Message) *model.LLMResponse {
	parts := []*genai.Part{}
	for _, block := range res.Content {
		switch block.Type {
		case "text":
			parts = append(parts, genai.NewPartFromText(block.Text))
		case "tool_use":
			parts = append(parts, &genai.Part{FunctionCall: &genai.FunctionCall{ID: block.ID, Name: block.Name, Args: parseArgs(string(block.Input))}})
		}
	}
	return &model.LLMResponse{
		Content:       &genai.Content{Role: genai.RoleModel, Parts: parts},
		UsageMetadata: usageMetadata(res.Usage.InputTokens, res.Usage.OutputTokens),
		FinishReason:  genai.FinishReasonStop,
		TurnComplete:  true,
	}
}
