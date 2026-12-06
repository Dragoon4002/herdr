package committee

import (
	"google.golang.org/adk/agent"
	"google.golang.org/adk/agent/llmagent"
	"google.golang.org/adk/agent/workflowagents/loopagent"
	"google.golang.org/adk/agent/workflowagents/parallelagent"
	"google.golang.org/adk/agent/workflowagents/sequentialagent"
	"google.golang.org/adk/model"
	"google.golang.org/genai"

	"github.com/snehendu098/herdr/internal/orchestrator/prompts"
)

var (
	ANALYSTS  = []string{"technical", "news", "onchain", "derivatives"}
	RISK_TEAM = []string{"aggressive", "neutral", "conservative"}
	// Fundamentals are not served, so the stock panel keeps the lenses that also read price, news and macro.
	STOCK_LEGENDS  = []string{"buffett", "lynch", "druckenmiller"}
	CRYPTO_LEGENDS = []string{"druckenmiller"}
)

var verdictSchema = &genai.Schema{
	Type: genai.TypeObject,
	Properties: map[string]*genai.Schema{
		"verdict":      {Type: genai.TypeString, Enum: []string{"Buy", "Overweight", "Hold", "Underweight", "Sell"}},
		"confidence":   {Type: genai.TypeNumber, Minimum: genai.Ptr(0.0), Maximum: genai.Ptr(100.0)},
		"stop":         {Type: genai.TypeString},
		"target":       {Type: genai.TypeString},
		"size_usd":     {Type: genai.TypeString},
		"rationale":    {Type: genai.TypeString},
		"bull_summary": {Type: genai.TypeString},
		"bear_summary": {Type: genai.TypeString},
		"summary":      {Type: genai.TypeString, Description: "Investor-facing, 2-3 plain sentences, max 280 characters"},
	},
	Required: []string{"verdict", "confidence", "stop", "target", "size_usd", "rationale", "bull_summary", "bear_summary", "summary"},
}

var legendSchema = &genai.Schema{
	Type: genai.TypeObject,
	Properties: map[string]*genai.Schema{
		"signal":     {Type: genai.TypeString, Enum: []string{"bullish", "neutral", "bearish"}},
		"confidence": {Type: genai.TypeNumber, Minimum: genai.Ptr(0.0), Maximum: genai.Ptr(100.0)},
		"reasoning":  {Type: genai.TypeString},
	},
	Required: []string{"signal", "confidence", "reasoning"},
}

// builder keeps the first construction error so the tree reads top-down.
type builder struct {
	err     error
	started llmagent.BeforeModelCallback
}

func (b *builder) llm(name, prompt, outputKey string, m model.LLM, schema *genai.Schema) agent.Agent {
	a, err := llmagent.New(llmagent.Config{
		Name: name, Model: m, Instruction: prompts.Get(prompt), OutputKey: outputKey, OutputSchema: schema,
		IncludeContents: llmagent.IncludeContentsNone, DisallowTransferToParent: true, DisallowTransferToPeers: true,
		BeforeModelCallbacks: []llmagent.BeforeModelCallback{b.started},
	})
	return b.keep(a, err)
}

func (b *builder) parallel(name string, subs ...agent.Agent) agent.Agent {
	a, err := parallelagent.New(parallelagent.Config{AgentConfig: agent.Config{Name: name, SubAgents: subs}})
	return b.keep(a, err)
}

func (b *builder) loop(name string, rounds int, subs ...agent.Agent) agent.Agent {
	a, err := loopagent.New(loopagent.Config{AgentConfig: agent.Config{Name: name, SubAgents: subs}, MaxIterations: uint(rounds)})
	return b.keep(a, err)
}

func (b *builder) sequence(name string, subs ...agent.Agent) agent.Agent {
	a, err := sequentialagent.New(sequentialagent.Config{AgentConfig: agent.Config{Name: name, SubAgents: subs}})
	return b.keep(a, err)
}

func (b *builder) keep(a agent.Agent, err error) agent.Agent {
	if err != nil && b.err == nil {
		b.err = err
	}
	return a
}

func build(m Models, rounds int, in Input, started llmagent.BeforeModelCallback) (agent.Agent, error) {
	b := &builder{started: started}

	research := []agent.Agent{}
	for _, name := range in.analysts() {
		research = append(research, b.llm(name, name, reportKey(name), m.Quick, nil))
	}
	for _, name := range legendsFor(in.Kind) {
		research = append(research, b.llm("legend_"+name, "legend_"+name, legendKey(name), m.Quick, legendSchema))
	}
	risk := []agent.Agent{}
	for _, name := range RISK_TEAM {
		risk = append(risk, b.llm("risk_"+name, "risk_"+name, riskKey(name), m.Deep, nil))
	}
	root := b.sequence("committee",
		b.parallel("research", research...),
		b.loop("debate", rounds, b.llm("bull", "bull", KEY_BULL, m.Deep, nil), b.llm("bear", "bear", KEY_BEAR, m.Deep, nil)),
		b.llm("trader", "trader", KEY_TRADER, m.Deep, nil),
		b.parallel("risk_team", risk...),
		b.llm("pm", "pm", KEY_VERDICT, m.Deep, verdictSchema),
	)
	return root, b.err
}

func legendsFor(kind string) []string {
	if kind == KindStock {
		return STOCK_LEGENDS
	}
	return CRYPTO_LEGENDS
}

func reportKey(name string) string { return "report_" + name }
func legendKey(name string) string { return "legend_" + name }
func riskKey(name string) string   { return "risk_" + name }
