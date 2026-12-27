package notifier

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"
)

// Event describes an incident transition notification.
type Event struct {
	TargetName string
	TargetURL  string
	State      string // DOWN or RESOLVED
	Reason     string
	OccurredAt time.Time
}

// Notifier dispatches incident notifications to Telegram and Slack webhooks.
type Notifier struct {
	telegramBotToken string
	telegramChatID   string
	telegramBaseURL  string
	slackWebhookURL  string
	httpClient       *http.Client
	logger           *slog.Logger
}

// New creates a Notifier configured for Telegram and/or Slack.
func New(telegramBotToken, telegramChatID, slackWebhookURL string, logger *slog.Logger) *Notifier {
	return &Notifier{
		telegramBotToken: telegramBotToken,
		telegramChatID:   telegramChatID,
		telegramBaseURL:  "https://api.telegram.org",
		slackWebhookURL:  slackWebhookURL,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
		logger: logger,
	}
}

// Send dispatches an alert to all configured notification channels.
func (n *Notifier) Send(ctx context.Context, evt Event) error {
	message := formatMessage(evt)
	var firstErr error

	if n.telegramBotToken != "" && n.telegramChatID != "" {
		if err := n.sendTelegram(ctx, message); err != nil {
			n.logger.Error("failed to deliver Telegram notification", "error", err, "target", evt.TargetName)
			firstErr = err
		}
	}

	if n.slackWebhookURL != "" {
		if err := n.sendSlack(ctx, message); err != nil {
			n.logger.Error("failed to deliver Slack notification", "error", err, "target", evt.TargetName)
			if firstErr == nil {
				firstErr = err
			}
		}
	}

	return firstErr
}

func (n *Notifier) sendTelegram(ctx context.Context, text string) error {
	endpoint := fmt.Sprintf("%s/bot%s/sendMessage", n.telegramBaseURL, n.telegramBotToken)
	body, err := json.Marshal(map[string]string{
		"chat_id": n.telegramChatID,
		"text":    text,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("telegram returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func (n *Notifier) sendSlack(ctx context.Context, text string) error {
	body, err := json.Marshal(map[string]string{
		"text": text,
	})
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, n.slackWebhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.httpClient.Do(req)
	if err != nil {
		return err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 {
		return fmt.Errorf("slack returned HTTP %d", resp.StatusCode)
	}
	return nil
}

func formatMessage(evt Event) string {
	prefix := "[RESOLVED]"
	if evt.State == "DOWN" {
		prefix = "[CRITICAL ALERT]"
	}
	return fmt.Sprintf(
		"%s PulseGuard Uptime Monitor\nTarget: %s\nURL: %s\nStatus: %s\nDetails: %s\nTime: %s",
		prefix,
		evt.TargetName,
		evt.TargetURL,
		evt.State,
		evt.Reason,
		evt.OccurredAt.UTC().Format(time.RFC3339),
	)
}
