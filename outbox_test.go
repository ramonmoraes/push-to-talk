package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

type fakeClock struct{ at time.Time }

func (c *fakeClock) now() time.Time          { return c.at }
func (c *fakeClock) advance(d time.Duration) { c.at = c.at.Add(d) }

func openTestOutbox(t *testing.T) (*outbox, *fakeClock, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), databaseFileName)
	box, err := openOutbox(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { box.Close() })
	clock := &fakeClock{at: time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)}
	box.now = clock.now
	return box, clock, path
}

func enqueueText(t *testing.T, box *outbox, run int64, text string) Delivery {
	t.Helper()
	delivery, err := box.Enqueue(run, WebhookMessage{Text: text, Language: "pt"}, box.now())
	if err != nil {
		t.Fatal(err)
	}
	return delivery
}

func mustBeDue(t *testing.T, box *outbox) Delivery {
	t.Helper()
	due, found, err := box.OldestDue()
	if err != nil || !found {
		t.Fatalf("nothing due (err %v)", err)
	}
	return due
}

func mustNotBeDue(t *testing.T, box *outbox) {
	t.Helper()
	due, found, err := box.OldestDue()
	if err != nil || found {
		t.Fatalf("unexpectedly due: %+v (err %v)", due, err)
	}
}

func TestAQueuedDictationSurvivesQuittingTheApp(t *testing.T) {
	box, _, path := openTestOutbox(t)
	enqueueText(t, box, 7, "lembrar do contrato")
	box.Close()

	reopened, err := openOutbox(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reopened.Close()
	due := mustBeDue(t, reopened)
	if due.Message.Text != "lembrar do contrato" || due.Message.Language != "pt" || due.Run != 7 {
		t.Fatalf("got %+v", due)
	}
}

func TestEveryDeliveryKeepsTheSameIDForTheServerToSpotDuplicates(t *testing.T) {
	box, _, _ := openTestOutbox(t)
	first := enqueueText(t, box, 1, "a")
	second := enqueueText(t, box, 2, "b")
	if first.DeliveryID == "" || first.DeliveryID == second.DeliveryID {
		t.Fatalf("ids %q %q", first.DeliveryID, second.DeliveryID)
	}
	if first.Message.ID != first.DeliveryID || mustBeDue(t, box).Message.ID != first.DeliveryID {
		t.Fatalf("message id %q, delivery id %q", first.Message.ID, first.DeliveryID)
	}
}

func TestARetryingDeliveryWaitsForItsNextAttempt(t *testing.T) {
	box, clock, _ := openTestOutbox(t)
	delivery := enqueueText(t, box, 1, "hello")
	failure := deliveryFailure{summary: "server unreachable", worthRetryingByItself: true}
	if err := box.MarkFailed(delivery.ID, failure, clock.now().Add(30*time.Second)); err != nil {
		t.Fatal(err)
	}
	mustNotBeDue(t, box)
	clock.advance(31 * time.Second)
	if due := mustBeDue(t, box); due.Attempts != 1 || due.LastError != "server unreachable" {
		t.Fatalf("got %+v", due)
	}
}

func TestAHeldDeliveryWaitsUntilTheSettingsChange(t *testing.T) {
	box, clock, _ := openTestOutbox(t)
	delivery := enqueueText(t, box, 1, "hello")
	if err := box.MarkFailed(delivery.ID, deliveryFailure{summary: "401 Unauthorized", status: 401}, clock.now()); err != nil {
		t.Fatal(err)
	}
	clock.advance(24 * time.Hour)
	mustNotBeDue(t, box)
	if retried, err := box.RetryHeld(); err != nil || retried != 1 {
		t.Fatalf("retried %d, err %v", retried, err)
	}
	mustBeDue(t, box)
}

func TestCleaningUpRemovesOnlyWhatWasAskedFor(t *testing.T) {
	box, clock, _ := openTestOutbox(t)
	sent := enqueueText(t, box, 1, "sent")
	held := enqueueText(t, box, 2, "held")
	enqueueText(t, box, 3, "retrying")
	if err := box.MarkSent(sent.ID, 200); err != nil {
		t.Fatal(err)
	}
	if err := box.MarkFailed(held.ID, deliveryFailure{summary: "400 Bad Request", status: 400}, clock.now()); err != nil {
		t.Fatal(err)
	}
	if counts, _ := box.Counts(); counts != (OutboxCounts{Retrying: 1, Held: 1, Sent: 1}) {
		t.Fatalf("counts %+v", counts)
	}
	if err := box.Discard(sent.ID); err != errDeliveryNotWaiting {
		t.Fatalf("discarding a sent row: %v", err)
	}
	if cleared, err := box.ClearSent(); err != nil || cleared != 1 {
		t.Fatalf("cleared %d, err %v", cleared, err)
	}
	if err := box.Discard(held.ID); err != nil {
		t.Fatal(err)
	}
	waiting, _ := box.Waiting()
	if len(waiting) != 1 || waiting[0].Message.Text != "retrying" {
		t.Fatalf("waiting %+v", waiting)
	}
	if discarded, err := box.DiscardAllWaiting(); err != nil || discarded != 1 {
		t.Fatalf("discarded %d, err %v", discarded, err)
	}
	if counts, _ := box.Counts(); counts != (OutboxCounts{}) {
		t.Fatalf("counts %+v", counts)
	}
}

func TestReopeningTheDatabaseDoesNotRerunMigrations(t *testing.T) {
	box, _, path := openTestOutbox(t)
	box.Close()
	for range 2 {
		reopened, err := openOutbox(path)
		if err != nil {
			t.Fatal(err)
		}
		var version int
		if err := reopened.db.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil || version != len(schemaMigrationsInOrder) {
			t.Fatalf("version %d, err %v", version, err)
		}
		reopened.Close()
	}
}

func TestTheDatabaseIsPrivateBecauseItHoldsWhatYouSaid(t *testing.T) {
	_, _, path := openTestOutbox(t)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != databaseFileReadableOnlyByYou {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}
