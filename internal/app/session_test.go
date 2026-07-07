package app

import (
	"testing"
	"time"
)

func TestStoreHostControlsTimer(t *testing.T) {
	store := NewStore()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 2})
	if _, err := store.Command(session.ID, "guest", "start"); err == nil {
		t.Fatal("expected non-host control to fail")
	}
	running, err := store.Command(session.ID, "host", "start")
	if err != nil {
		t.Fatal(err)
	}
	if running.Status != StatusActive {
		t.Fatalf("status = %s, want active", running.Status)
	}
}

func TestStoreSharedControlAllowsGuestCommands(t *testing.T) {
	store := NewStore()
	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 2})
	if _, err := store.Join(session.ID, "guest", "Guest"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Command(session.ID, "guest", "start"); err == nil {
		t.Fatal("expected guest command to fail before shared control is enabled")
	}
	if _, err := store.SetSharedControl(session.ID, "guest", true); err == nil {
		t.Fatal("expected guest permission toggle to fail")
	}
	if _, err := store.SetSharedControl(session.ID, "host", true); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Command(session.ID, "guest", "start"); err != nil {
		t.Fatalf("guest command with shared control failed: %v", err)
	}
}

func TestStoreMessages(t *testing.T) {
	store := NewStore()
	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host"})
	if _, err := store.AddMessage(session.ID, "host", "Host", "   "); err == nil {
		t.Fatal("expected empty message to fail")
	}
	long := ""
	for i := 0; i < MaxMessageLength+10; i++ {
		long += "x"
	}
	updated, err := store.AddMessage(session.ID, "host", "Host", long)
	if err != nil {
		t.Fatal(err)
	}
	if got := len([]rune(updated.Messages[0].Text)); got != MaxMessageLength {
		t.Fatalf("message length = %d, want %d", got, MaxMessageLength)
	}
	for i := 0; i < MaxMessages+5; i++ {
		if _, err := store.AddMessage(session.ID, "host", "Host", "hello"); err != nil {
			t.Fatal(err)
		}
	}
	updated, ok := store.Get(session.ID)
	if !ok {
		t.Fatal("missing session")
	}
	if len(updated.Messages) != MaxMessages {
		t.Fatalf("message count = %d, want %d", len(updated.Messages), MaxMessages)
	}
}

func TestStoreAdvancesPhase(t *testing.T) {
	store := NewStore()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 1})
	if _, err := store.Command(session.ID, "host", "start"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(61 * time.Second)
	snapshot, ok := store.Get(session.ID)
	if !ok {
		t.Fatal("missing session")
	}
	if snapshot.Phase != PhaseBreak {
		t.Fatalf("phase = %s, want break", snapshot.Phase)
	}
}

func TestStoreTickEmitsCompletionOnce(t *testing.T) {
	store := NewStore()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 1})
	if _, err := store.Command(session.ID, "host", "start"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Minute)
	updated, completion, ok := store.Tick(session.ID)
	if !ok {
		t.Fatal("missing session")
	}
	if completion == nil {
		t.Fatal("expected completion")
	}
	if updated.CompletedCount != 1 {
		t.Fatalf("completed count = %d, want 1", updated.CompletedCount)
	}
	_, completion, ok = store.Tick(session.ID)
	if !ok {
		t.Fatal("missing session")
	}
	if completion != nil {
		t.Fatal("expected native completion to emit only once")
	}
}

func TestStoreResetDoesNotEmitCompletion(t *testing.T) {
	store := NewStore()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 1})
	if _, err := store.Command(session.ID, "host", "start"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Command(session.ID, "host", "reset"); err != nil {
		t.Fatal(err)
	}
	now = now.Add(3 * time.Minute)
	updated, completion, ok := store.Tick(session.ID)
	if !ok {
		t.Fatal("missing session")
	}
	if completion != nil {
		t.Fatal("reset should not emit completion")
	}
	if updated.CompletedCount != 0 {
		t.Fatalf("completed count = %d, want 0", updated.CompletedCount)
	}
}

func TestStoreCompletionCanRepeatAfterRestart(t *testing.T) {
	store := NewStore()
	now := time.Date(2026, 7, 7, 10, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }

	session := store.Create(CreateSessionInput{PeerID: "host", PeerName: "Host", FocusMins: 1, BreakMins: 1, Rounds: 1})
	for want := int64(1); want <= 2; want++ {
		if _, err := store.Command(session.ID, "host", "start"); err != nil {
			t.Fatal(err)
		}
		now = now.Add(3 * time.Minute)
		updated, completion, ok := store.Tick(session.ID)
		if !ok {
			t.Fatal("missing session")
		}
		if completion == nil {
			t.Fatal("expected completion")
		}
		if updated.CompletedCount != want {
			t.Fatalf("completed count = %d, want %d", updated.CompletedCount, want)
		}
	}
}
