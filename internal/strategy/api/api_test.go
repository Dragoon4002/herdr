package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/snehendu098/herdr/internal/db"
	"github.com/snehendu098/herdr/internal/db/dbtest"
	"github.com/snehendu098/herdr/internal/events"
	"github.com/snehendu098/herdr/internal/strategy/backtest"
	"github.com/snehendu098/herdr/internal/strategy/eval"
	"github.com/snehendu098/herdr/internal/strategy/schedule"
)

type catalog struct{}

func (catalog) Symbols(context.Context) ([]string, error) { return []string{"HBAR", "USDC"}, nil }

type history struct{}

func (history) History(_ context.Context, _, _ string, from, _ time.Time) ([]eval.Candle, error) {
	out := make([]eval.Candle, 48)
	for i := range out {
		px := 10 + float64(i%6)
		out[i] = eval.Candle{TS: from.Add(time.Duration(i) * time.Hour), Open: px, High: px, Low: px, Close: px}
	}
	return out, nil
}

type testServer struct {
	t   *testing.T
	srv *httptest.Server
	ctx context.Context
	db  *pgxpool.Pool
}

func newServer(t *testing.T) *testServer { return newServerWith(t, history{}) }

func newServerWith(t *testing.T, hist backtest.HistoryFetcher) *testServer {
	t.Helper()
	ctx := context.Background()
	pool, err := db.Connect(ctx, dbtest.StartPostgres(t))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	engine := backtest.Engine{History: hist, InitialEquity: 1000}
	mux := http.NewServeMux()
	Register(mux, Deps{DB: pool, Catalog: catalog{}, Engine: engine,
		Backtests: backtest.NewService(ctx, pool, engine), Scheduler: schedule.New(pool, nil)})
	_ = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		_, err := events.Publish(ctx, tx, events.Draft{Source: "executor", Type: events.OrderFilled})
		return err
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	return &testServer{t: t, srv: srv, ctx: ctx, db: pool}
}

func (s *testServer) call(method, path, body string, out any) int {
	s.t.Helper()
	req, _ := http.NewRequest(method, s.srv.URL+path, bytes.NewBufferString(body))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		s.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		_ = json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

const specBody = `{"assets":["HBAR"],"venue":"saucerswap","timeframe":"1h",
 "indicators":{"sma":{"type":"sma","params":{"period":3}}},
 "entry":{"all":[{"cross_above":["close","sma"]}]},"exit":{"any":[{"cross_below":["close","sma"]}]},
 "sizing":{"type":"fixed","value":100}}`

type validation struct {
	Valid  bool `json:"valid"`
	Errors []struct{ Path, Message string }
}

func TestValidateEndpoint(t *testing.T) {
	s := newServer(t)
	var ok, bad validation
	s.call("POST", "/strategies/validate", `{"kind":"spec","spec":`+specBody+`}`, &ok)
	s.call("POST", "/strategies/validate", `{"kind":"spec","spec":{"assets":["DOGE"]}}`, &bad)
	if !ok.Valid || len(ok.Errors) != 0 || bad.Valid || !strings.HasPrefix(bad.Errors[0].Path, "/spec") {
		t.Fatalf("ok %+v bad %+v", ok, bad)
	}
}

func TestStrategyLifecycle(t *testing.T) {
	s := newServer(t)
	var invalid validation
	if code := s.call("POST", "/strategies", `{"name":"x","kind":"python","source":"x=1"}`, &invalid); code != 422 || len(invalid.Errors) == 0 {
		t.Fatalf("code %d %+v", code, invalid)
	}
	var created struct{ ID int64 }
	if code := s.call("POST", "/strategies", `{"name":"sma","kind":"spec","spec":`+specBody+`}`, &created); code != 201 || created.ID == 0 {
		t.Fatalf("code %d", code)
	}
	var one struct {
		Name  string
		Kind  string
		Paper *struct{ Days, Trades int }
	}
	if code := s.call("GET", "/strategies/"+itoa(created.ID), "", &one); code != 200 || one.Kind != "spec" || one.Paper == nil || one.Paper.Trades == 0 {
		t.Fatalf("code %d %+v", code, one)
	}
	var list struct{ Strategies []json.RawMessage }
	s.call("GET", "/strategies", "", &list)
	var stopped struct{ Status string }
	if code := s.call("DELETE", "/strategies/"+itoa(created.ID), "", &stopped); code != 200 || stopped.Status != "stopped" || len(list.Strategies) != 1 {
		t.Fatalf("code %d %+v", code, stopped)
	}
	if code := s.call("GET", "/strategies/999", "", nil); code != 404 {
		t.Fatalf("missing: %d", code)
	}
}

type countingHistory struct {
	calls atomic.Int32
	err   error
}

func (c *countingHistory) History(ctx context.Context, asset, tf string, from, to time.Time) ([]eval.Candle, error) {
	c.calls.Add(1)
	if c.err != nil {
		return nil, c.err
	}
	return history{}.History(ctx, asset, tf, from, to)
}

type paperView struct {
	Paper struct {
		Trades int
		Error  string
	}
}

func TestPaperStatsAreCached(t *testing.T) {
	hist := &countingHistory{}
	s := newServerWith(t, hist)
	var created struct{ ID int64 }
	s.call("POST", "/strategies", `{"name":"sma","kind":"spec","spec":`+specBody+`}`, &created)
	var first, second paperView
	s.call("GET", "/strategies/"+itoa(created.ID), "", &first)
	s.call("GET", "/strategies/"+itoa(created.ID), "", &second)
	if hist.calls.Load() != 1 || first.Paper.Trades == 0 || second.Paper.Trades != first.Paper.Trades {
		t.Fatalf("calls %d first %+v second %+v", hist.calls.Load(), first, second)
	}
}

func TestPaperStatsReportErrors(t *testing.T) {
	s := newServerWith(t, &countingHistory{err: errors.New("market data down")})
	var created struct{ ID int64 }
	s.call("POST", "/strategies", `{"name":"sma","kind":"spec","spec":`+specBody+`}`, &created)
	var got paperView
	if s.call("GET", "/strategies/"+itoa(created.ID), "", &got); !strings.Contains(got.Paper.Error, "market data down") {
		t.Fatalf("paper %+v", got.Paper)
	}
}

func TestBacktestAsync(t *testing.T) {
	s := newServer(t)
	var started struct{ ID int64 }
	body := `{"strategy":{"kind":"spec","spec":` + specBody + `},"from":"2026-01-01T00:00:00Z","to":"2026-01-03T00:00:00Z"}`
	if code := s.call("POST", "/backtest", body, &started); code != 202 || started.ID == 0 {
		t.Fatalf("code %d", code)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var rec struct {
			Status string
			Report struct {
				Trades int
				Equity []json.RawMessage
			}
		}
		s.call("GET", "/backtest/"+itoa(started.ID), "", &rec)
		if rec.Status == "done" && rec.Report.Trades > 0 && len(rec.Report.Equity) == 48 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("backtest not done")
}

func TestBacktestRejectsBadRange(t *testing.T) {
	s := newServer(t)
	body := `{"strategy":{"kind":"spec","spec":` + specBody + `},"from":"2026-01-03T00:00:00Z","to":"2026-01-01T00:00:00Z"}`
	if code := s.call("POST", "/backtest", body, nil); code != 422 {
		t.Fatalf("code %d", code)
	}
}

func TestBacktestRejectsTooManyBars(t *testing.T) {
	s := newServer(t)
	minuteSpec := strings.Replace(specBody, `"timeframe":"1h"`, `"timeframe":"1m"`, 1)
	body := `{"strategy":{"kind":"spec","spec":` + minuteSpec + `},"from":"2026-01-01T00:00:00Z","to":"2026-02-01T00:00:00Z"}`
	var got validation
	if code := s.call("POST", "/backtest", body, &got); code != 422 || len(got.Errors) != 1 || got.Errors[0].Path != "/to" {
		t.Fatalf("code %d %+v", code, got)
	}
}

func TestMonitorCRUD(t *testing.T) {
	s := newServer(t)
	if code := s.call("POST", "/monitors", `{"condition":{"asset":"HBAR","op":"eq","price":1},"action":{}}`, nil); code != 422 {
		t.Fatalf("invalid: %d", code)
	}
	var m struct {
		ID       int64
		Status   string
		Cooldown string
	}
	body := `{"condition":{"asset":"HBAR","op":"lt","price":0.08,"band_pct":1},"action":{"type":"notify"},"cooldown":"30m"}`
	if code := s.call("POST", "/monitors", body, &m); code != 201 || m.Status != "armed" || m.Cooldown != "30m0s" {
		t.Fatalf("code %d %+v", code, m)
	}
	var list struct{ Monitors []json.RawMessage }
	s.call("GET", "/monitors", "", &list)
	if code := s.call("DELETE", "/monitors/"+itoa(m.ID), "", nil); code != 204 || len(list.Monitors) != 1 {
		t.Fatalf("delete %d list %d", code, len(list.Monitors))
	}
	if code := s.call("GET", "/monitors/"+itoa(m.ID), "", nil); code != 404 {
		t.Fatalf("get after delete %d", code)
	}
}

func TestLatestEventsAreTheNewestFirst(t *testing.T) {
	s := newServer(t)
	err := pgx.BeginFunc(context.Background(), s.db, func(tx pgx.Tx) error {
		for _, typ := range []string{events.DataStale, events.DataDivergence} {
			if _, err := events.Publish(context.Background(), tx, events.Draft{Source: "marketdata", Type: typ}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var got struct{ Events []struct{ Type string } }
	s.call("GET", "/events?latest=1&limit=2", "", &got)
	if len(got.Events) != 2 || got.Events[0].Type != events.DataDivergence || got.Events[1].Type != events.DataStale {
		t.Fatalf("latest %+v", got)
	}
}

func TestEventsAndSchedule(t *testing.T) {
	s := newServer(t)
	var got struct {
		Events []struct {
			ID   int64
			Type string
		}
	}
	s.call("GET", "/events?type=order.filled&limit=5", "", &got)
	if len(got.Events) != 1 || got.Events[0].Type != "order.filled" {
		t.Fatalf("events %+v", got)
	}
	s.call("GET", "/events?since_id="+itoa(got.Events[0].ID), "", &got)
	if len(got.Events) != 0 {
		t.Fatalf("since_id ignored %+v", got)
	}
	if code := s.call("POST", "/schedule", `{"cron":"bad","job":"morning_brief"}`, nil); code != 422 {
		t.Fatalf("bad cron %d", code)
	}
	if code := s.call("POST", "/schedule", `{"cron":"30 7 * * *","job":"morning_brief"}`, nil); code != 200 {
		t.Fatalf("schedule %d", code)
	}
}

func itoa(id int64) string { return strconv.FormatInt(id, 10) }
