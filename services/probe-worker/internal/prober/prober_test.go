package prober

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestProberHTTPAndTLS(t *testing.T) {
	t.Run("healthy 200 endpoint returns UP", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		}))
		defer srv.Close()

		p := New(srv.Client())
		res := p.Check(context.Background(), srv.URL, 5*time.Second)

		if res.Status != "UP" {
			t.Fatalf("expected UP, got %s (%s)", res.Status, res.ErrorMessage)
		}
		if res.StatusCode != http.StatusOK {
			t.Fatalf("expected status 200, got %d", res.StatusCode)
		}
		if res.SSLExpiryDays != -1 {
			t.Fatalf("expected -1 SSL days for plain HTTP, got %d", res.SSLExpiryDays)
		}
	})

	t.Run("503 endpoint returns DOWN", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusServiceUnavailable)
		}))
		defer srv.Close()

		p := New(srv.Client())
		res := p.Check(context.Background(), srv.URL, 5*time.Second)

		if res.Status != "DOWN" {
			t.Fatalf("expected DOWN, got %s", res.Status)
		}
		if res.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("expected status 503, got %d", res.StatusCode)
		}
	})

	t.Run("slow endpoint times out cleanly", func(t *testing.T) {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			time.Sleep(250 * time.Millisecond)
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		p := New(srv.Client())
		res := p.Check(context.Background(), srv.URL, 50*time.Millisecond)

		if res.Status != "DOWN" {
			t.Fatalf("expected DOWN on timeout, got %s", res.Status)
		}
	})

	t.Run("HTTPS endpoint extracts TLS expiry days", func(t *testing.T) {
		srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}))
		defer srv.Close()

		p := New(srv.Client())
		res := p.Check(context.Background(), srv.URL, 5*time.Second)

		if res.Status != "UP" {
			t.Fatalf("expected UP for TLS server, got %s (%s)", res.Status, res.ErrorMessage)
		}
		if res.SSLExpiryDays < 0 {
			t.Fatalf("expected non-negative SSL expiry days, got %d", res.SSLExpiryDays)
		}
	})
}
