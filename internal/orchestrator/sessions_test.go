package orchestrator

import (
	"errors"
	"strings"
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

func appendText(t *testing.T, s *Sessions, sess session.Session, author, text string) {
	t.Helper()
	ev := session.NewEvent("inv")
	ev.Author = author
	ev.LLMResponse = model.LLMResponse{Content: genai.NewContentFromText(text, genai.RoleUser)}
	if err := s.AppendEvent(t.Context(), sess, ev); err != nil {
		t.Fatal(err)
	}
}

func TestListSessionsNewestFirstWithTitles(t *testing.T) {
	_, pool := setupDB(t)
	s := NewSessions(pool)
	create := func() session.Session {
		c, err := s.Create(t.Context(), &session.CreateRequest{AppName: CHAT_APP, UserID: CHAT_USER})
		if err != nil {
			t.Fatal(err)
		}
		return c.Session
	}
	older, empty, newer := create(), create(), create()
	appendText(t, s, older, "chat", "greeting")
	appendText(t, s, older, "user", strings.Repeat("é", 100))
	appendText(t, s, older, "chat", "reply")
	appendText(t, s, newer, "user", "how is HBAR?")
	_ = empty

	list, err := s.Recent(t.Context(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 || list[0].ID != newer.ID() || list[1].ID != older.ID() {
		t.Fatalf("list %+v", list)
	}
	if list[0].Title != "how is HBAR?" || list[0].Messages != 1 || list[1].Messages != 3 {
		t.Fatalf("list %+v", list)
	}
	if list[1].Title != strings.Repeat("é", SESSION_TITLE_RUNES) {
		t.Fatalf("title %q", list[1].Title)
	}
	if one, _ := s.Recent(t.Context(), 1); len(one) != 1 {
		t.Fatalf("limit ignored: %d", len(one))
	}
}
