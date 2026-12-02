package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

const (
	longestWaitBetweenOutboxChecks = time.Minute
	longestRetryAfterHonoured      = 24 * time.Hour
)

var waitBeforeRetryAfterAttempt = []time.Duration{
	30 * time.Second,
	time.Minute,
	2 * time.Minute,
	5 * time.Minute,
	30 * time.Minute,
}

func waitBeforeRetrying(attemptsSoFar int, serverAskedToWait time.Duration) time.Duration {
	step := min(max(attemptsSoFar, 1), len(waitBeforeRetryAfterAttempt)) - 1
	return max(waitBeforeRetryAfterAttempt[step], min(serverAskedToWait, longestRetryAfterHonoured))
}

type deliveryFailure struct {
	summary               string
	status                int
	worthRetryingByItself bool
	retryAfter            time.Duration
}

func statusWorthRetrying(status int) bool {
	switch status {
	case http.StatusRequestTimeout, http.StatusTooEarly, http.StatusTooManyRequests:
		return true
	}
	return status >= http.StatusInternalServerError
}

func classifyDeliveryFailure(result WebhookResult, err error, timeout time.Duration) deliveryFailure {
	if result.StatusCode != 0 {
		return deliveryFailure{
			summary:               result.Status,
			status:                result.StatusCode,
			worthRetryingByItself: statusWorthRetrying(result.StatusCode),
			retryAfter:            result.retryAfter,
		}
	}
	var dnsErr *net.DNSError
	var requestErr *url.Error
	switch {
	case errors.Is(err, errWebhookHasNoURL):
		return deliveryFailure{summary: "no webhook URL set"}
	case errors.Is(err, context.DeadlineExceeded):
		return deliveryFailure{summary: fmt.Sprintf("timed out after %s", timeout), worthRetryingByItself: true}
	case errors.As(err, &dnsErr):
		return deliveryFailure{summary: "could not find " + dnsErr.Name, worthRetryingByItself: true}
	case errors.As(err, &requestErr) && requestErr.Timeout():
		return deliveryFailure{summary: fmt.Sprintf("timed out after %s", timeout), worthRetryingByItself: true}
	case errors.As(err, &requestErr):
		return deliveryFailure{summary: "server unreachable (" + innermostReason(requestErr.Err) + ")", worthRetryingByItself: true}
	}
	return deliveryFailure{summary: err.Error()}
}

type deliveryOutcome struct {
	delivery Delivery
	result   WebhookResult
	failure  *deliveryFailure
	err      error
}

type outboxWorker struct {
	outbox    *outbox
	config    func() WebhookConfig
	send      func(context.Context, WebhookConfig, WebhookMessage) (WebhookResult, error)
	onOutcome func(deliveryOutcome)

	wake     chan struct{}
	cancel   context.CancelFunc
	ctx      context.Context
	stopOnce sync.Once
	done     chan struct{}
}

func startOutboxWorker(box *outbox, config func() WebhookConfig, onOutcome func(deliveryOutcome)) *outboxWorker {
	ctx, cancel := context.WithCancel(context.Background())
	worker := &outboxWorker{
		outbox:    box,
		config:    config,
		send:      sendToWebhookUnlessCancelled,
		onOutcome: onOutcome,
		wake:      make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
		done:      make(chan struct{}),
	}
	go worker.deliverWhateverIsDueUntilStopped()
	return worker
}

func (w *outboxWorker) Poke() {
	select {
	case w.wake <- struct{}{}:
	default:
	}
}

func (w *outboxWorker) Stop() {
	w.stopOnce.Do(func() {
		w.cancel()
		<-w.done
	})
}

func (w *outboxWorker) deliverWhateverIsDueUntilStopped() {
	defer close(w.done)
	for {
		w.deliverDueUntilTheServerLooksDown()
		timer := time.NewTimer(w.untilNextCheck())
		select {
		case <-w.ctx.Done():
			timer.Stop()
			return
		case <-w.wake:
			timer.Stop()
		case <-timer.C:
		}
	}
}

func (w *outboxWorker) untilNextCheck() time.Duration {
	next, scheduled, err := w.outbox.NextAttemptAt()
	if err != nil || !scheduled {
		return longestWaitBetweenOutboxChecks
	}
	return min(max(time.Until(next), 0), longestWaitBetweenOutboxChecks)
}

func (w *outboxWorker) deliverDueUntilTheServerLooksDown() {
	for w.ctx.Err() == nil {
		delivery, found, err := w.outbox.OldestDue()
		if err != nil {
			w.onOutcome(deliveryOutcome{err: err})
			return
		}
		if !found {
			return
		}
		serverLooksDown := w.deliver(delivery)
		if serverLooksDown {
			return
		}
	}
}

func (w *outboxWorker) deliver(delivery Delivery) (serverLooksDown bool) {
	config := w.config().withDefaultsFilledIn()
	result, sendErr := w.send(w.ctx, config, delivery.Message)
	if w.ctx.Err() != nil {
		return true
	}
	if sendErr == nil {
		err := w.outbox.MarkSent(delivery.ID, result.StatusCode)
		w.onOutcome(deliveryOutcome{delivery: delivery, result: result, err: err})
		return false
	}
	failure := classifyDeliveryFailure(result, sendErr, time.Duration(config.TimeoutSeconds)*time.Second)
	nextAttempt := w.outbox.now().Add(waitBeforeRetrying(delivery.Attempts+1, failure.retryAfter))
	err := w.outbox.MarkFailed(delivery.ID, failure, nextAttempt)
	w.onOutcome(deliveryOutcome{delivery: delivery, result: result, failure: &failure, err: err})
	return failure.worthRetryingByItself
}

func innermostReason(err error) string {
	message := err.Error()
	if lastColon := strings.LastIndex(message, ": "); lastColon >= 0 {
		return message[lastColon+len(": "):]
	}
	return message
}
