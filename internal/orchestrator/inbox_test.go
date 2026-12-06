package orchestrator

import "testing"

func TestInboxAddListAck(t *testing.T) {
	s, pool := setupDB(t)
	ctx := t.Context()
	var id int64
	if err := pool.QueryRow(ctx, `INSERT INTO shared.events (source, type, depth) VALUES ('executor', 'risk.breach', 0) RETURNING id`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.AddInbox(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	items, err := s.Inbox(ctx)
	if err != nil || len(items) != 1 || items[0].Type != "risk.breach" {
		t.Fatalf("items %+v err %v", items, err)
	}
	if err := s.AckInbox(ctx, id); err != nil {
		t.Fatal(err)
	}
	if items, _ := s.Inbox(ctx); len(items) != 0 {
		t.Fatalf("acked item still listed: %+v", items)
	}
	if err := s.AckInbox(ctx, id+99); err != ErrNotFound {
		t.Fatalf("ack missing err %v", err)
	}
}
