package orchestrator

import (
	"errors"
	"testing"

	"google.golang.org/adk/model"
	"google.golang.org/adk/session"
	"google.golang.org/genai"
)

func TestSessionsPersistAcrossRestart(t *testing.T) {
	_, pool := setupDB(t)
	ctx := t.Context()
	first := NewSessions(pool)
	created, err := first.Create(ctx, &session.CreateRequest{AppName: CHAT_APP, UserID: CHAT_USER})
	if err != nil {
		t.Fatal(err)
	}
	ev := session.NewEvent("inv1")
	ev.Author = "user"
	ev.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText("how is HBAR?", genai.RoleUser)}
	if err := first.AppendEvent(ctx, created.Session, ev); err != nil {
		t.Fatal(err)
	}

	restarted := NewSessions(pool)
	got, err := restarted.Get(ctx, &session.GetRequest{AppName: CHAT_APP, UserID: CHAT_USER, SessionID: created.Session.ID()})
	if err != nil {
		t.Fatal(err)
	}
	if got.Session.Events().Len() != 1 || got.Session.Events().At(0).Content.Parts[0].Text != "how is HBAR?" {
		t.Fatalf("events not restored: %d", got.Session.Events().Len())
	}
	msgs, err := restarted.Messages(ctx, created.Session.ID())
	if err != nil || len(msgs) != 1 || msgs[0].Role != "user" {
		t.Fatalf("messages %+v err %v", msgs, err)
	}
	if _, err := restarted.Get(ctx, &session.GetRequest{AppName: CHAT_APP, UserID: CHAT_USER, SessionID: "999"}); !errors.Is(err, session.ErrNotFound) {
		t.Fatalf("missing session err %v", err)
	}
}
