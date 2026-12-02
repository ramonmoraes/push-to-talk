package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"text/template"
	"time"
)

const (
	defaultWebhookMethod         = http.MethodPost
	defaultWebhookTimeoutSeconds = 10
	longestWebhookTimeoutSeconds = 300
	responseBodyBytesWorthKeep   = 500
	defaultWebhookBodyTemplate   = `{"text": {{json .Text}}}`
)

var webhookMethods = []string{http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodGet, http.MethodDelete}

var errWebhookHasNoURL = errors.New("set the webhook URL first")

type WebhookHeader struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type WebhookConfig struct {
	URL            string          `json:"url"`
	Method         string          `json:"method"`
	Headers        []WebhookHeader `json:"headers"`
	BodyTemplate   string          `json:"body"`
	TimeoutSeconds int             `json:"timeoutSeconds"`
}

type WebhookMessage struct {
	ID           string
	Text         string
	Language     string
	Model        string
	AudioSeconds float64
	RecordedAt   string
}

type WebhookResult struct {
	StatusCode   int    `json:"status"`
	Status       string `json:"statusText"`
	ResponseBody string `json:"response"`
	DurationMs   int64  `json:"ms"`
	retryAfter   time.Duration
}

func defaultWebhookConfig() WebhookConfig {
	return WebhookConfig{
		Method:         defaultWebhookMethod,
		Headers:        []WebhookHeader{{Name: "Content-Type", Value: "application/json"}},
		BodyTemplate:   defaultWebhookBodyTemplate,
		TimeoutSeconds: defaultWebhookTimeoutSeconds,
	}
}

func (c WebhookConfig) withDefaultsFilledIn() WebhookConfig {
	c.URL = strings.TrimSpace(c.URL)
	c.Method = strings.ToUpper(strings.TrimSpace(c.Method))
	if c.Method == "" {
		c.Method = defaultWebhookMethod
	}
	if c.TimeoutSeconds <= 0 {
		c.TimeoutSeconds = defaultWebhookTimeoutSeconds
	}
	var headers []WebhookHeader
	for _, header := range c.Headers {
		header.Name = strings.TrimSpace(header.Name)
		if header.Name != "" {
			headers = append(headers, header)
		}
	}
	c.Headers = headers
	return c
}

func (c WebhookConfig) Validate() error {
	c = c.withDefaultsFilledIn()
	if c.URL != "" {
		if err := validateWebhookURLTemplate(c.URL); err != nil {
			return err
		}
	}
	if !slices.Contains(webhookMethods, c.Method) {
		return fmt.Errorf("method %q is not one of %s", c.Method, strings.Join(webhookMethods, ", "))
	}
	if c.TimeoutSeconds > longestWebhookTimeoutSeconds {
		return fmt.Errorf("timeout must be at most %d seconds", longestWebhookTimeoutSeconds)
	}
	for _, header := range c.Headers {
		if strings.ContainsAny(header.Name, " :\r\n") {
			return fmt.Errorf("header name %q can't contain spaces, colons or line breaks", header.Name)
		}
		if _, err := renderWebhookTemplate("header "+header.Name, header.Value, sampleWebhookMessage); err != nil {
			return err
		}
	}
	_, err := renderWebhookTemplate("body", c.BodyTemplate, sampleWebhookMessage)
	return err
}

var sampleWebhookMessage = WebhookMessage{ID: "sample", Text: "sample", Language: LangEnglish, Model: "sample", RecordedAt: time.Now().Format(time.RFC3339)}

func validateWebhookURLTemplate(rawURL string) error {
	if _, err := renderWebhookTemplate("URL", rawURL, sampleWebhookMessage); err != nil {
		return err
	}
	withoutPlaceholders := strings.SplitN(rawURL, "{{", 2)[0]
	parsed, err := url.Parse(withoutPlaceholders)
	if err != nil {
		return fmt.Errorf("URL: %w", err)
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return fmt.Errorf("URL must start with http:// or https://")
	}
	if parsed.Host == "" {
		return fmt.Errorf("URL has no host")
	}
	return nil
}

func parseWebhookTemplate(name, text string) (*template.Template, error) {
	parsed, err := template.New(name).Option("missingkey=error").Funcs(template.FuncMap{"json": jsonEncoded}).Parse(text)
	if err != nil {
		return nil, fmt.Errorf("%s template: %w", name, err)
	}
	return parsed, nil
}

func jsonEncoded(value any) (string, error) {
	encoded, err := json.Marshal(value)
	return string(encoded), err
}

func renderWebhookTemplate(name, text string, message WebhookMessage) (string, error) {
	parsed, err := parseWebhookTemplate(name, text)
	if err != nil {
		return "", err
	}
	var rendered strings.Builder
	if err := parsed.Execute(&rendered, message); err != nil {
		return "", fmt.Errorf("%s template: %w", name, err)
	}
	return rendered.String(), nil
}

func buildWebhookRequest(ctx context.Context, config WebhookConfig, message WebhookMessage) (*http.Request, error) {
	config = config.withDefaultsFilledIn()
	if config.URL == "" {
		return nil, errWebhookHasNoURL
	}
	if err := config.Validate(); err != nil {
		return nil, err
	}
	target, err := renderWebhookTemplate("URL", config.URL, message)
	if err != nil {
		return nil, err
	}
	body, err := renderWebhookTemplate("body", config.BodyTemplate, message)
	if err != nil {
		return nil, err
	}
	var bodyReader io.Reader
	if body != "" {
		bodyReader = strings.NewReader(body)
	}
	request, err := http.NewRequestWithContext(ctx, config.Method, target, bodyReader)
	if err != nil {
		return nil, err
	}
	for _, header := range config.Headers {
		value, err := renderWebhookTemplate("header "+header.Name, header.Value, message)
		if err != nil {
			return nil, err
		}
		if strings.EqualFold(header.Name, "Host") {
			request.Host = value
			continue
		}
		request.Header.Add(header.Name, value)
	}
	return request, nil
}

func sendToWebhook(config WebhookConfig, message WebhookMessage) (WebhookResult, error) {
	return sendToWebhookUnlessCancelled(context.Background(), config, message)
}

func sendToWebhookUnlessCancelled(parent context.Context, config WebhookConfig, message WebhookMessage) (WebhookResult, error) {
	config = config.withDefaultsFilledIn()
	ctx, cancel := context.WithTimeout(parent, time.Duration(config.TimeoutSeconds)*time.Second)
	defer cancel()
	request, err := buildWebhookRequest(ctx, config, message)
	if err != nil {
		return WebhookResult{}, err
	}
	startedAt := time.Now()
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return WebhookResult{}, err
	}
	defer response.Body.Close()
	responseStart, _ := io.ReadAll(io.LimitReader(response.Body, responseBodyBytesWorthKeep))
	result := WebhookResult{
		StatusCode:   response.StatusCode,
		Status:       response.Status,
		ResponseBody: string(bytes.TrimSpace(responseStart)),
		DurationMs:   time.Since(startedAt).Milliseconds(),
		retryAfter:   parseRetryAfter(response.Header.Get("Retry-After"), time.Now()),
	}
	endpointAccepted := response.StatusCode >= 200 && response.StatusCode < 300
	if !endpointAccepted {
		return result, fmt.Errorf("endpoint answered %s", response.Status)
	}
	return result, nil
}

func parseRetryAfter(header string, now time.Time) time.Duration {
	header = strings.TrimSpace(header)
	if header == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(header); err == nil && seconds > 0 {
		return time.Duration(seconds) * time.Second
	}
	if at, err := http.ParseTime(header); err == nil && at.After(now) {
		return at.Sub(now)
	}
	return 0
}
