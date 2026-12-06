package orchestrator

import (
	"context"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/events"
	execapi "github.com/snehendu098/herdr/internal/executor/api"
	"github.com/snehendu098/herdr/internal/executor/engine"
	"github.com/snehendu098/herdr/internal/executor/ledger"
	"github.com/snehendu098/herdr/internal/executor/riskgate"
	"github.com/snehendu098/herdr/internal/executor/trade"
	"github.com/snehendu098/herdr/internal/llm"
	"github.com/snehendu098/herdr/internal/llm/llmtest"
	"github.com/snehendu098/herdr/internal/orchestrator/committee"
	"github.com/snehendu098/herdr/internal/orchestrator/svc"
)

const HERO_MCP_TOKEN = "hero-token"

type heroPrices map[string]string

func (p heroPrices) Price(_ context.Context, asset string, _ []string) riskgate.Price {
	px, ok := p[asset]
	if !ok {
		return riskgate.Price{Stale: true}
	}
	r, _ := trade.ParsePrice(px)
	return riskgate.Price{Px: r}
}

type hero struct {
	pool     *pgxpool.Pool
	store    *Store
	waker    *Waker
	pipeline *Pipeline
	deep     *llmtest.Model
}

// newHero wires the real paper executor (SaucerSwap path; h-token fills need the on-chain vault) behind MCP to the real pipeline; only market data, forecast and the LLM are scripted.
func newHero(t *testing.T, verdict string) *hero {
	t.Helper()
	store, pool := setupDB(t)
	if err := ledger.SeedPaper(t.Context(), pool, trade.USD("10000")); err != nil {
		t.Fatal(err)
	}
	eng := &engine.Engine{DB: pool, Prices: heroPrices{"SAUCE": "0.093"}, Now: time.Now}
	core := execapi.Core{Engine: eng}
	srv := httptest.NewServer(core.MCPHandler(HERO_MCP_TOKEN))
	exec := svc.NewExecutorHTTP(srv.URL+"/mcp", HERO_MCP_TOKEN)
	t.Cleanup(func() { srv.CloseClientConnections(); srv.Close() })
	h := &hero{pool: pool, store: store, deep: llmtest.New(verdict)}
	h.pipeline = &Pipeline{Market: newFakeMarket(), Forecast: fakeForecast{pUp: 0.82}, Executor: exec, Decisions: store,
		Publish: store.Publish, Threshold: DEFAULT_P_UP_THRESHOLD,
		Committee: func(ctx context.Context, in committee.Input) (committee.Result, error) {
			return committee.Run(ctx, committee.Models{Quick: llmtest.New(""), Deep: h.deep}, committee.DEFAULT_DEBATE_ROUNDS, in)
		}}
	h.waker = NewWaker(h.pipeline, store, func(context.Context) bool { return true })
	return h
}

func (h *hero) publish(t *testing.T, typ string, payload map[string]any) events.Event {
	t.Helper()
	var id int64
	err := pgx.BeginFunc(t.Context(), h.pool, func(tx pgx.Tx) error {
		var err error
		id, err = events.Publish(t.Context(), tx, events.Draft{Source: "strategy", Type: typ, Severity: events.Info, Payload: payload})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	e, err := h.store.Event(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func (h *hero) filled(t *testing.T) []events.Event {
	t.Helper()
	rows, _ := h.pool.Query(t.Context(), `SELECT id FROM shared.events WHERE type = $1 ORDER BY id`, events.OrderFilled)
	ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
	if err != nil {
		t.Fatal(err)
	}
	var out []events.Event
	for _, id := range ids {
		e, _ := h.store.Event(t.Context(), id)
		out = append(out, e)
	}
	return out
}

func TestHeroPaperFlowCommitteeToFill(t *testing.T) {
	h := newHero(t, "Buy")
	wake := h.publish(t, events.MonitorFired, map[string]any{"asset": "SAUCE", "monitor_id": 1})
	if err := h.waker.Handle(t.Context(), wake); err != nil {
		t.Fatal(err)
	}
	if got := h.deep.Count("Bull researcher"); got != committee.DEFAULT_DEBATE_ROUNDS {
		t.Fatalf("debate ran %d rounds", got)
	}
	fills := h.filled(t)
	if len(fills) != 1 || fills[0].Depth < 1 || fills[0].CauseID == nil || *fills[0].CauseID != wake.ID {
		t.Fatalf("fills %+v", fills)
	}
	holdings, _ := ledger.Holdings(t.Context(), h.pool, trade.Paper)
	if holdings["SAUCE"].Units().Sign() <= 0 {
		t.Fatalf("no paper HBAR position: %v", holdings)
	}
	runs := h.deep.Count("Portfolio manager")
	if err := h.waker.Handle(t.Context(), fills[0]); err != nil {
		t.Fatal(err)
	}
	if h.deep.Count("Portfolio manager") != runs {
		t.Fatal("order.filled woke the committee")
	}
}

func TestExhaustedBudgetFailsClosedWithoutTrading(t *testing.T) {
	h := newHero(t, "Buy")
	llmStore := llm.NewStore(h.pool, llmtest.Secrets(t, h.pool))
	id, err := llmStore.CreateConnection(t.Context(), llm.Connection{Name: "tiny", Type: llm.TypeOpenAI, BaseURL: "http://llm.invalid/v1", DailyTokenBudget: 1})
	if err == nil {
		err = llmStore.SetRole(t.Context(), llm.DEFAULT_ROLE, id, "m")
	}
	if err != nil {
		t.Fatal(err)
	}
	h.pipeline.Committee = committeeRunner(llm.New(llmStore, llmStore, llm.EventNotifier(h.pool)), committee.DEFAULT_DEBATE_ROUNDS)
	wake := h.publish(t, events.MonitorFired, map[string]any{"asset": "SAUCE", "monitor_id": 1})
	if err := h.waker.Handle(t.Context(), wake); err != nil {
		t.Fatal(err)
	}
	var exhausted, orders int
	_ = h.pool.QueryRow(t.Context(), `SELECT count(*) FROM shared.events WHERE type = $1`, events.LLMBudgetExhausted).Scan(&exhausted)
	_ = h.pool.QueryRow(t.Context(), `SELECT count(*) FROM exec.orders`).Scan(&orders)
	if exhausted == 0 || orders != 0 {
		t.Fatalf("budget_exhausted events %d, orders %d", exhausted, orders)
	}
}
