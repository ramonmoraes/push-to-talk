package main

import (
	"github.com/wailsapp/wails/v2/pkg/runtime"
)

type OutboxView struct {
	Waiting []Delivery   `json:"waiting"`
	Counts  OutboxCounts `json:"counts"`
}

func (a *App) openOutboxAndStartDelivering() {
	box, err := openOutbox(databasePath())
	if err != nil {
		runtime.LogErrorf(a.ctx, "webhook outbox unavailable, failed sends will not be kept: %v", err)
		return
	}
	a.outbox = box
	a.outboxWorker = startOutboxWorker(box, a.currentWebhookConfig, a.showDeliveryOutcome)
	a.outboxChanged()
}

func (a *App) closeOutbox() {
	if a.outboxWorker != nil {
		a.outboxWorker.Stop()
	}
	if a.outbox != nil {
		a.outbox.Close()
	}
}

func (a *App) showDeliveryOutcome(outcome deliveryOutcome) {
	defer a.outboxChanged()
	if outcome.err != nil {
		runtime.LogErrorf(a.ctx, "webhook outbox: %v", outcome.err)
	}
	delivery := outcome.delivery
	if delivery.ID == 0 {
		return
	}
	text := delivery.Message.Text
	runNumbersRestartEachLaunchSoOnlyAFirstAttemptOwnsTheOverlay := delivery.Attempts == 0
	if !runNumbersRestartEachLaunchSoOnlyAFirstAttemptOwnsTheOverlay {
		delivery.Run = 0
	}
	if outcome.failure == nil {
		runtime.LogInfof(a.ctx, "outbox #%d (run %d): sent %q, %s in %dms after %d earlier attempts",
			delivery.ID, delivery.Run, text, outcome.result.Status, outcome.result.DurationMs, delivery.Attempts)
		a.showOutcomeThenHide(delivery.Run, text, "Sent ✓", overlayLingersAfterWebhookAccepted)
		return
	}
	failure := outcome.failure
	whatHappensNext := "held in Outbox"
	if failure.worthRetryingByItself {
		whatHappensNext = "queued, retrying"
	}
	runtime.LogErrorf(a.ctx, "outbox #%d (run %d): not sent (%s, %s) %q %s",
		delivery.ID, delivery.Run, failure.summary, whatHappensNext, text, outcome.result.ResponseBody)
	a.showOutcomeThenHide(delivery.Run, text, "Not sent: "+failure.summary+" · "+whatHappensNext, overlayLingersAfterWebhookFailed)
}

func (a *App) outboxChanged() {
	if a.outboxWorker != nil {
		a.outboxWorker.Poke()
	}
	if a.outbox == nil {
		return
	}
	counts, err := a.outbox.Counts()
	if err != nil {
		runtime.LogErrorf(a.ctx, "webhook outbox: %v", err)
		return
	}
	showOutboxWaitingInMenuBar(counts.waiting())
	runtime.EventsEmit(a.ctx, eventOutboxChanged, counts)
}

func (a *App) retryHeldDeliveriesWithTheNewSettings() {
	if a.outbox == nil {
		return
	}
	retried, err := a.outbox.RetryHeld()
	if err != nil {
		runtime.LogErrorf(a.ctx, "webhook outbox: %v", err)
		return
	}
	if retried > 0 {
		runtime.LogInfof(a.ctx, "retrying %d held dictations with the new webhook settings", retried)
	}
	a.outboxChanged()
}

func (a *App) openOutboxWindow() {
	a.openWindow()
	runtime.EventsEmit(a.ctx, eventOpenOutbox)
}

func (a *App) Outbox() (OutboxView, error) {
	if a.outbox == nil {
		return OutboxView{Waiting: []Delivery{}}, errOutboxUnavailable
	}
	waiting, err := a.outbox.Waiting()
	if err != nil {
		return OutboxView{}, err
	}
	counts, err := a.outbox.Counts()
	return OutboxView{Waiting: waiting, Counts: counts}, err
}

func (a *App) changeOutbox(change func(*outbox) error) error {
	if a.outbox == nil {
		return errOutboxUnavailable
	}
	defer a.outboxChanged()
	return change(a.outbox)
}

func (a *App) RetryDelivery(id int64) error {
	return a.changeOutbox(func(box *outbox) error { return box.RetryNow(id) })
}

func (a *App) RetryAllDeliveries() error {
	return a.changeOutbox(func(box *outbox) error { _, err := box.RetryAllWaiting(); return err })
}

func (a *App) DiscardDelivery(id int64) error {
	return a.changeOutbox(func(box *outbox) error { return box.Discard(id) })
}

func (a *App) DiscardAllWaitingDeliveries() error {
	return a.changeOutbox(func(box *outbox) error { _, err := box.DiscardAllWaiting(); return err })
}

func (a *App) ClearSentDeliveries() error {
	return a.changeOutbox(func(box *outbox) error { _, err := box.ClearSent(); return err })
}
