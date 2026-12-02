package main

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

type scriptedEndpoint struct {
	mu       sync.Mutex
	status   func(body string) int
	header   http.Header
	received []string
}

func (e *scriptedEndpoint) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	e.mu.Lock()
	e.received = append(e.received, string(body))
	status, header := e.status(string(body)), e.header
	e.mu.Unlock()
	for name, values := range header {
		w.Header()[name] = values
	}
	w.WriteHeader(status)
}

func (e *scriptedEndpoint) answer(status func(body string) int) {
	e.mu.Lock()
	e.status = status
	e.mu.Unlock()
}

func (e *scriptedEndpoint) bodies() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	return append([]string(nil), e.received...)
}

func always(status int) func(string) int { return func(string) int { return status } }

func workerAgainst(t *testing.T, box *outbox, endpoint *scriptedEndpoint) (*outboxWorker, *[]deliveryOutcome) {
	t.Helper()
	server := httptest.NewServer(endpoint)
	t.Cleanup(server.Close)
	config := WebhookConfig{URL: server.URL, BodyTemplate: "{{.ID}} {{.Text}}"}
	var outcomes []deliveryOutcome
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return &outboxWorker{
		outbox:    box,
		config:    func() WebhookConfig { return config },
		send:      sendToWebhookUnlessCancelled,
		onOutcome: func(o deliveryOutcome) { outcomes = append(outcomes, o) },
		ctx:       ctx,
	}, &outcomes
}

func TestWhileTheServerIsDownTheQueueWaitsThenGoesOutInOrder(t *testing.T) {
	box, clock, _ := openTestOutbox(t)
	endpoint := &scriptedEndpoint{status: always(http.StatusServiceUnavailable)}
	worker, _ := workerAgainst(t, box, endpoint)
	first := enqueueText(t, box, 1, "first")
	enqueueText(t, box, 2, "second")

	worker.deliverDueUntilTheServerLooksDown()
	if got := len(endpoint.bodies()); got != 1 {
		t.Fatalf("a down server was asked %d times in one round, want 1", got)
	}
	retrying, _ := box.Get(first.ID)
	if retrying.State != DeliveryRetrying || retrying.LastError != "503 Service Unavailable" || retrying.LastStatus != 503 {
		t.Fatalf("got %+v", retrying)
	}

	endpoint.answer(always(http.StatusOK))
	clock.advance(waitBeforeRetryAfterAttempt[0] + time.Second)
	worker.deliverDueUntilTheServerLooksDown()
	bodies := endpoint.bodies()
	if len(bodies) != 3 || !strings.HasSuffix(bodies[1], "first") || !strings.HasSuffix(bodies[2], "second") {
		t.Fatalf("bodies %q", bodies)
	}
	if bodies[0] != bodies[1] {
		t.Fatalf("the retry changed the payload: %q then %q", bodies[0], bodies[1])
	}
	if counts, _ := box.Counts(); counts != (OutboxCounts{Sent: 2}) {
		t.Fatalf("counts %+v", counts)
	}
}

func TestARejectedDictationIsHeldAndTheOthersStillGo(t *testing.T) {
	box, _, _ := openTestOutbox(t)
	endpoint := &scriptedEndpoint{status: func(body string) int {
		if strings.HasSuffix(body, "rejected") {
			return http.StatusUnprocessableEntity
		}
		return http.StatusCreated
	}}
	worker, outcomes := workerAgainst(t, box, endpoint)
	rejected := enqueueText(t, box, 1, "rejected")
	accepted := enqueueText(t, box, 2, "accepted")

	worker.deliverDueUntilTheServerLooksDown()
	if held, _ := box.Get(rejected.ID); held.State != DeliveryHeld || held.LastError != "422 Unprocessable Entity" {
		t.Fatalf("got %+v", held)
	}
	if sent, _ := box.Get(accepted.ID); sent.State != DeliverySent || sent.SentMs == 0 {
		t.Fatalf("got %+v", sent)
	}
	if len(*outcomes) != 2 || (*outcomes)[0].failure == nil || (*outcomes)[1].failure != nil {
		t.Fatalf("outcomes %+v", *outcomes)
	}
	mustNotBeDue(t, box)
}

func TestAServerAskingToWaitIsGivenThatLong(t *testing.T) {
	box, clock, _ := openTestOutbox(t)
	endpoint := &scriptedEndpoint{status: always(http.StatusTooManyRequests), header: http.Header{"Retry-After": {"600"}}}
	worker, _ := workerAgainst(t, box, endpoint)
	delivery := enqueueText(t, box, 1, "hello")

	worker.deliverDueUntilTheServerLooksDown()
	retrying, _ := box.Get(delivery.ID)
	if want := clock.now().Add(10 * time.Minute).UnixMilli(); retrying.NextAttemptMs != want {
		t.Fatalf("next attempt in %s, want 10m", time.Duration(retrying.NextAttemptMs-clock.now().UnixMilli())*time.Millisecond)
	}
}

func TestRetriesBackOffAndSettleAtHalfAnHour(t *testing.T) {
	cases := map[int]time.Duration{1: 30 * time.Second, 2: time.Minute, 3: 2 * time.Minute, 4: 5 * time.Minute, 5: 30 * time.Minute, 40: 30 * time.Minute}
	for attempts, want := range cases {
		if got := waitBeforeRetrying(attempts, 0); got != want {
			t.Errorf("after %d attempts: %s, want %s", attempts, got, want)
		}
	}
	if got := waitBeforeRetrying(1, 48*time.Hour); got != longestRetryAfterHonoured {
		t.Errorf("Retry-After of 48h gave %s", got)
	}
}

func TestFailuresAreDescribedShortlyAndSortedIntoRetryOrHold(t *testing.T) {
	closed, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	unreachableURL := "http://" + closed.Addr().String()
	closed.Close()
	_, refusedErr := sendToWebhook(WebhookConfig{URL: unreachableURL}, WebhookMessage{Text: "x"})

	refused := classifyDeliveryFailure(WebhookResult{}, refusedErr, time.Second)
	if !refused.worthRetryingByItself || refused.summary != "server unreachable (connection refused)" {
		t.Errorf("connection refused: %+v", refused)
	}
	timedOut := classifyDeliveryFailure(WebhookResult{}, context.DeadlineExceeded, 10*time.Second)
	if !timedOut.worthRetryingByItself || timedOut.summary != "timed out after 10s" {
		t.Errorf("timeout: %+v", timedOut)
	}
	noURL := classifyDeliveryFailure(WebhookResult{}, errWebhookHasNoURL, time.Second)
	if noURL.worthRetryingByItself {
		t.Errorf("no URL: %+v", noURL)
	}
	for status, retried := range map[int]bool{400: false, 401: false, 404: false, 408: true, 429: true, 500: true, 502: true} {
		failure := classifyDeliveryFailure(WebhookResult{StatusCode: status, Status: http.StatusText(status)}, nil, time.Second)
		if failure.worthRetryingByItself != retried {
			t.Errorf("%d: retried %v, want %v", status, failure.worthRetryingByItself, retried)
		}
	}
}

func TestTheRunningWorkerDeliversAsSoonAsItIsPoked(t *testing.T) {
	box, _, _ := openTestOutbox(t)
	box.now = time.Now
	endpoint := &scriptedEndpoint{status: always(http.StatusOK)}
	server := httptest.NewServer(endpoint)
	defer server.Close()
	delivered := make(chan deliveryOutcome, 1)
	worker := startOutboxWorker(box, func() WebhookConfig { return WebhookConfig{URL: server.URL} }, func(o deliveryOutcome) { delivered <- o })
	defer worker.Stop()

	enqueueText(t, box, 1, "hello")
	worker.Poke()
	select {
	case outcome := <-delivered:
		if outcome.failure != nil || outcome.err != nil {
			t.Fatalf("outcome %+v", outcome)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("not delivered")
	}
}
