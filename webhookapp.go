package main

import (
	"fmt"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

func (settings savedSettings) webhookConfigOrDefault() WebhookConfig {
	if settings.Webhook == nil {
		return defaultWebhookConfig()
	}
	return settings.Webhook.withDefaultsFilledIn()
}

func (a *App) setUpWebhookKey(settings savedSettings) {
	hotkey := webhookHotkeyByID(settings.WebhookHotkey)
	a.webhook = settings.webhookConfigOrDefault()
	a.webhookHotkeyID = hotkey.ID
	listWebhookHotkeysInMenuBar(webhookHotkeyChoices, hotkey.ID)
	onWebhookMenuChoices(a.useWebhookHotkey, a.openWebhookSettings, a.openOutboxWindow)
	a.openOutboxAndStartDelivering()
	listenForWebhookKey(hotkey)
	go turnTalkKeyEdgesIntoGestures(webhookKeyEdges, holdLongerThanThisToTalk, talkKeyGestures{
		pressed:     a.warmMicrophoneInCaseThisBecomesAHold,
		tapped:      a.discardWarmMicrophone,
		holdStarted: func() { a.startHeldKeyRecording(transcriptSentToWebhook) },
		holdEnded:   func() { a.stopHeldKeyRecording(transcriptSentToWebhook) },
	})
	if hotkey.ID != webhookHotkeyOff {
		runtime.LogInfof(a.ctx, "hold %s to send the transcript to the webhook", hotkey.Title)
	}
}

func (a *App) useWebhookHotkey(hotkeyID string) {
	hotkey := webhookHotkeyByID(hotkeyID)
	a.mu.Lock()
	a.webhookHotkeyID = hotkey.ID
	urlMissing := a.webhook.URL == ""
	a.mu.Unlock()
	listenForWebhookKey(hotkey)
	listWebhookHotkeysInMenuBar(webhookHotkeyChoices, hotkey.ID)
	if err := changeSettings(func(settings *savedSettings) { settings.WebhookHotkey = hotkey.ID }); err != nil {
		runtime.LogErrorf(a.ctx, "could not save the webhook key: %v", err)
	}
	if hotkey.ID == webhookHotkeyOff {
		runtime.LogInfo(a.ctx, "webhook key turned off")
		return
	}
	runtime.LogInfof(a.ctx, "hold %s to send the transcript to the webhook", hotkey.Title)
	if urlMissing {
		a.openWebhookSettings()
	}
}

func (a *App) openWebhookSettings() {
	a.openWindow()
	runtime.EventsEmit(a.ctx, eventOpenWebhook)
}

func (a *App) WebhookSettings() WebhookSettingsView {
	a.mu.Lock()
	defer a.mu.Unlock()
	return WebhookSettingsView{
		Config:      a.webhook,
		HotkeyTitle: webhookHotkeyByID(a.webhookHotkeyID).Title,
		Methods:     webhookMethods,
	}
}

func (a *App) SaveWebhookSettings(config WebhookConfig) error {
	config = config.withDefaultsFilledIn()
	if err := config.Validate(); err != nil {
		return err
	}
	if err := changeSettings(func(settings *savedSettings) { settings.Webhook = &config }); err != nil {
		return fmt.Errorf("could not save: %w", err)
	}
	a.mu.Lock()
	a.webhook = config
	a.mu.Unlock()
	runtime.LogInfof(a.ctx, "webhook now sends %s %s", config.Method, config.URL)
	a.retryHeldDeliveriesWithTheNewSettings()
	return nil
}

func (a *App) SendTestToWebhook(config WebhookConfig) (WebhookResult, error) {
	result, err := sendToWebhook(config, WebhookMessage{
		ID:         webhookTestDeliveryID,
		Text:       webhookTestText,
		Language:   LangEnglish,
		Model:      a.currentTalkKeyModel(),
		RecordedAt: time.Now().Format(time.RFC3339),
	})
	if err != nil {
		runtime.LogInfof(a.ctx, "webhook test failed: %v", err)
	}
	if err != nil && result.ResponseBody != "" {
		return result, fmt.Errorf("%w\n%s", err, result.ResponseBody)
	}
	return result, err
}

func (a *App) currentWebhookConfig() WebhookConfig {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.webhook
}

func (a *App) sendToWebhookIfAsked(recording *liveRecording) {
	if recording.destination != transcriptSentToWebhook {
		return
	}
	a.saveRecordingForDiagnosis(recording)
	message := recording.webhookMessage()
	if message.Text == "" {
		runtime.LogInfof(a.ctx, "run %d: no speech heard, nothing sent to the webhook", recording.number)
		a.hideOverlayIfStillShowing(recording.number)
		return
	}
	a.showOverlayIfStillShowing(recording.number, message.Text, "Sending…")
	if a.outbox == nil {
		go a.sendOnceWithoutTheOutbox(recording.number, a.currentWebhookConfig(), message)
		return
	}
	if _, err := a.outbox.Enqueue(recording.number, message, recording.startedAt); err != nil {
		runtime.LogErrorf(a.ctx, "run %d: could not queue the dictation, sending once without the outbox: %v", recording.number, err)
		go a.sendOnceWithoutTheOutbox(recording.number, a.currentWebhookConfig(), message)
		return
	}
	a.outboxChanged()
}

func (a *App) sendOnceWithoutTheOutbox(run int64, config WebhookConfig, message WebhookMessage) {
	result, err := sendToWebhook(config, message)
	if err != nil {
		failure := classifyDeliveryFailure(result, err, time.Duration(config.withDefaultsFilledIn().TimeoutSeconds)*time.Second)
		runtime.LogErrorf(a.ctx, "run %d: webhook did not take %q: %v %s", run, message.Text, err, result.ResponseBody)
		a.showOutcomeThenHide(run, message.Text, "Not sent: "+failure.summary, overlayLingersAfterWebhookFailed)
		return
	}
	runtime.LogInfof(a.ctx, "run %d: sent %q to the webhook, %s in %dms", run, message.Text, result.Status, result.DurationMs)
	a.showOutcomeThenHide(run, message.Text, "Sent ✓", overlayLingersAfterWebhookAccepted)
}

func (a *App) showOutcomeThenHide(run int64, text, outcome string, linger time.Duration) {
	a.showOverlayIfStillShowing(run, text, outcome)
	time.AfterFunc(linger, func() { a.hideOverlayIfStillShowing(run) })
}

func (a *App) showOverlayIfStillShowing(run int64, text, status string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runShowingTheOverlay == run {
		showOverlay(lastPartThatFitsTheOverlay(text, status))
	}
}

func (a *App) hideOverlayIfStillShowing(run int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.runShowingTheOverlay == run {
		a.runShowingTheOverlay = 0
		hideOverlay()
	}
}
