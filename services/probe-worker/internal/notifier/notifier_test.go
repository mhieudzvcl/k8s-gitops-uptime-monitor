package notifier

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNotifierSlackAndTelegramDelivery(t *testing.T) {
	var slackPayload map[string]string
	slackSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&slackPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer slackSrv.Close()

	var telegramPayload map[string]string
	telegramSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewDecoder(r.Body).Decode(&telegramPayload)
		w.WriteHeader(http.StatusOK)
	}))
	defer telegramSrv.Close()

	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	n := New("test-bot-token", "123456", slackSrv.URL, logger)
	n.telegramBaseURL = telegramSrv.URL

	err := n.Send(context.Background(), Event{
		TargetName: "Production API",
		TargetURL:  "https://api.example.com",
		State:      "DOWN",
		Reason:     "3 consecutive probe failures: HTTP 503",
		OccurredAt: time.Now().UTC(),
	})
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if !strings.Contains(slackPayload["text"], "Production API") {
		t.Fatalf("expected Slack payload to include target name, got %q", slackPayload["text"])
	}
	if telegramPayload["chat_id"] != "123456" {
		t.Fatalf("expected Telegram chat_id 123456, got %q", telegramPayload["chat_id"])
	}
}
