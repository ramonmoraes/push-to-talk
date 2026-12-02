package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

type receivedRequest struct {
	method string
	path   string
	query  string
	header http.Header
	body   string
}

func endpointThatAnswers(t *testing.T, status int, reply string) (*httptest.Server, <-chan receivedRequest) {
	t.Helper()
	received := make(chan receivedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		received <- receivedRequest{method: r.Method, path: r.URL.Path, query: r.URL.RawQuery, header: r.Header.Clone(), body: string(body)}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)
	return server, received
}

func TestTranscriptIsPostedAsJSONWithTheConfiguredHeaders(t *testing.T) {
	server, received := endpointThatAnswers(t, http.StatusOK, "ok")
	config := defaultWebhookConfig()
	config.URL = server.URL + "/hooks/dictation"
	config.Headers = append(config.Headers, WebhookHeader{Name: "Authorization", Value: "Bearer secret"})

	text := `Ele disse "olá", e foi embora` + "\n" + `next line`
	result, err := sendToWebhook(config, WebhookMessage{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	if result.StatusCode != http.StatusOK || result.ResponseBody != "ok" {
		t.Fatalf("result %+v", result)
	}
	got := <-received
	if got.method != http.MethodPost || got.path != "/hooks/dictation" {
		t.Fatalf("got %s %s", got.method, got.path)
	}
	if got.header.Get("Authorization") != "Bearer secret" || got.header.Get("Content-Type") != "application/json" {
		t.Fatalf("headers %v", got.header)
	}
	var payload struct{ Text string }
	if err := json.Unmarshal([]byte(got.body), &payload); err != nil {
		t.Fatalf("body is not JSON: %v: %s", err, got.body)
	}
	if payload.Text != text {
		t.Fatalf("got text %q", payload.Text)
	}
}

func TestURLHeadersAndBodyCanAllUseTheTranscriptDetails(t *testing.T) {
	server, received := endpointThatAnswers(t, http.StatusAccepted, "")
	config := WebhookConfig{
		URL:          server.URL + "/notes?lang={{.Language}}&q={{urlquery .Text}}",
		Method:       "put",
		Headers:      []WebhookHeader{{Name: "X-Model", Value: "{{.Model}}"}, {Name: "  ", Value: "ignored"}},
		BodyTemplate: "{{.Text}} ({{printf \"%.1f\" .AudioSeconds}}s at {{.RecordedAt}})",
	}
	message := WebhookMessage{Text: "café com leite", Language: "pt", Model: "parakeet", AudioSeconds: 2.25, RecordedAt: "2026-12-02T10:00:00Z"}
	if _, err := sendToWebhook(config, message); err != nil {
		t.Fatal(err)
	}
	got := <-received
	if got.method != http.MethodPut {
		t.Fatalf("method %s", got.method)
	}
	if got.query != "lang=pt&q=caf%C3%A9+com+leite" {
		t.Fatalf("query %s", got.query)
	}
	if got.header.Get("X-Model") != "parakeet" {
		t.Fatalf("headers %v", got.header)
	}
	if want := "café com leite (2.2s at 2026-12-02T10:00:00Z)"; got.body != want {
		t.Fatalf("body %q, want %q", got.body, want)
	}
}

func TestAnEndpointErrorIsReportedWithItsResponse(t *testing.T) {
	server, _ := endpointThatAnswers(t, http.StatusUnauthorized, "bad token")
	config := defaultWebhookConfig()
	config.URL = server.URL

	result, err := sendToWebhook(config, WebhookMessage{Text: "hello"})
	if err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err %v", err)
	}
	if result.ResponseBody != "bad token" {
		t.Fatalf("result %+v", result)
	}
}

func TestASlowEndpointIsGivenUpOnAfterTheTimeout(t *testing.T) {
	release := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { <-release }))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(release) })
	config := defaultWebhookConfig()
	config.URL = server.URL
	config.TimeoutSeconds = 1

	startedAt := time.Now()
	if _, err := sendToWebhook(config, WebhookMessage{Text: "hello"}); err == nil {
		t.Fatal("expected a timeout")
	}
	if waited := time.Since(startedAt); waited > 3*time.Second {
		t.Fatalf("waited %s", waited)
	}
}

func TestNothingIsSentBeforeAURLIsSet(t *testing.T) {
	if _, err := sendToWebhook(defaultWebhookConfig(), WebhookMessage{Text: "hello"}); err != errWebhookHasNoURL {
		t.Fatalf("err %v", err)
	}
}

func TestSettingsThatCouldNeverWorkAreRejectedWhenSaved(t *testing.T) {
	broken := map[string]WebhookConfig{
		"no scheme":       {URL: "example.com/hook"},
		"ftp":             {URL: "ftp://example.com/hook"},
		"unknown method":  {URL: "https://example.com", Method: "FETCH"},
		"bad body":        {URL: "https://example.com", BodyTemplate: "{{.Text"},
		"unknown field":   {URL: "https://example.com", BodyTemplate: "{{.Transcript}}"},
		"bad header name": {URL: "https://example.com", Headers: []WebhookHeader{{Name: "Content-Type:", Value: "x"}}},
		"huge timeout":    {URL: "https://example.com", TimeoutSeconds: longestWebhookTimeoutSeconds + 1},
	}
	for name, config := range broken {
		if err := config.Validate(); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if err := defaultWebhookConfig().Validate(); err != nil {
		t.Fatalf("default config rejected: %v", err)
	}
}

func TestWebhookSettingsAreSavedWithoutForgettingTheModelChoice(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := changeSettings(func(settings *savedSettings) { settings.TalkKeyModel = "whisper" }); err != nil {
		t.Fatal(err)
	}
	config := defaultWebhookConfig()
	config.URL = "https://example.com/hook"
	if err := changeSettings(func(settings *savedSettings) {
		settings.Webhook = &config
		settings.WebhookHotkey = "right_option"
	}); err != nil {
		t.Fatal(err)
	}
	loaded := loadSettings()
	if loaded.TalkKeyModel != "whisper" || loaded.WebhookHotkey != "right_option" || loaded.webhookConfigOrDefault().URL != config.URL {
		t.Fatalf("got %+v", loaded)
	}
}

func TestTheSettingsFileIsPrivateBecauseHeadersCanHoldTokens(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := changeSettings(func(settings *savedSettings) { settings.Webhook = &WebhookConfig{} }); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(settingsPath())
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != settingsReadableOnlyByUserBecauseOfTokens {
		t.Fatalf("mode %v", info.Mode().Perm())
	}
}

func TestAnUnknownSavedHotkeyMeansTheWebhookKeyIsOff(t *testing.T) {
	if got := webhookHotkeyByID("caps_lock").ID; got != webhookHotkeyOff {
		t.Fatalf("got %s", got)
	}
	if got := webhookHotkeyByID("right_option").Title; !strings.HasPrefix(got, "Right Option") {
		t.Fatalf("got %s", got)
	}
}

func TestEveryHotkeyChoiceIsADifferentKeyThanCapsLock(t *testing.T) {
	seen := map[int]string{}
	for _, choice := range webhookHotkeyChoices {
		if choice.KeyCode == macVirtualKeyCodeF18 {
			t.Errorf("%s collides with Caps Lock, which is remapped to F18", choice.ID)
		}
		if other, taken := seen[choice.KeyCode]; taken {
			t.Errorf("%s and %s share key code %d", choice.ID, other, choice.KeyCode)
		}
		seen[choice.KeyCode] = choice.ID
	}
}
