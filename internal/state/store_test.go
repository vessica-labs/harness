package state

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestStoreClaimsTicketAndWorkerOnlyOnceAndOrdersEvents(t *testing.T) {
	ctx := context.Background()
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	epic, err := store.CreateEpic(ctx, EpicSpec{Title: "Test", Body: "Intent"}, "abc", "main", "origin", "main", "epic-key")
	if err != nil {
		t.Fatal(err)
	}
	// The same idempotency key returns the original epic.
	again, err := store.CreateEpic(ctx, EpicSpec{Title: "Changed", Body: "Changed"}, "def", "main", "origin", "main", "epic-key")
	if err != nil || again.ID != epic.ID {
		t.Fatalf("again=%+v err=%v", again, err)
	}
	run, err := store.CreateRun(ctx, epic, "run_test", "harness/test", "/tmp/integration")
	if err != nil {
		t.Fatal(err)
	}
	ticket := Ticket{ID: "ticket_test", RunID: run.ID, Key: "EPIC-01", Type: "feature", Title: "Test", Body: "Test", AcceptanceCriteria: []string{"works"}, OwnedPaths: []string{"internal/test"}, FocusedChecks: []string{"go test"}, EstimatedComplexity: "s", Wave: 0}
	if err := store.ReplacePlan(ctx, run.ID, "s", "one ticket", nil, []Ticket{ticket}); err != nil {
		t.Fatal(err)
	}

	var ticketWins atomic.Int32
	var workerWins atomic.Int32
	var wait sync.WaitGroup
	for i := 0; i < 12; i++ {
		wait.Add(1)
		go func(index int) {
			defer wait.Done()
			if ok, _ := store.ClaimTicket(ctx, run.ID, ticket.Key, "agent", time.Minute); ok {
				ticketWins.Add(1)
			}
			if ok, _ := store.ClaimWorker(ctx, run.ID, 100+index, time.Minute); ok {
				workerWins.Add(1)
			}
		}(i)
	}
	wait.Wait()
	if ticketWins.Load() != 1 || workerWins.Load() != 1 {
		t.Fatalf("ticket wins=%d worker wins=%d", ticketWins.Load(), workerWins.Load())
	}
	for i := 0; i < 3; i++ {
		if _, err := store.AppendEvent(ctx, run.ID, "test", map[string]any{"index": i}); err != nil {
			t.Fatal(err)
		}
	}
	events, err := store.ListEvents(ctx, run.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 3 || !(events[0].Seq < events[1].Seq && events[1].Seq < events[2].Seq) {
		t.Fatalf("events=%+v", events)
	}
}
