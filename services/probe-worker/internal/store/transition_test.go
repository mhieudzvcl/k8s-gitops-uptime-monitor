package store

import (
	"testing"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/prober"
)

func TestEvaluateStateTransitionAntiFlap(t *testing.T) {
	failRes := prober.Result{Status: "DOWN", StatusCode: 503, ErrorMessage: "unexpected HTTP status 503"}
	okRes := prober.Result{Status: "UP", StatusCode: 200, LatencyMs: 41.2}

	// Failure 1 of 3 -> DEGRADED, no alert yet
	status, fails, tr := EvaluateStateTransition("UP", 0, failRes, 3)
	if status != "DEGRADED" || fails != 1 || tr.StateChanged {
		t.Fatalf("unexpected step 1: status=%s fails=%d tr=%+v", status, fails, tr)
	}

	// Failure 2 of 3 -> DEGRADED, no alert yet
	status, fails, tr = EvaluateStateTransition(status, fails, failRes, 3)
	if status != "DEGRADED" || fails != 2 || tr.StateChanged {
		t.Fatalf("unexpected step 2: status=%s fails=%d tr=%+v", status, fails, tr)
	}

	// Failure 3 of 3 -> DOWN + alert fired
	status, fails, tr = EvaluateStateTransition(status, fails, failRes, 3)
	if status != "DOWN" || fails != 3 || !tr.StateChanged || tr.NewState != "DOWN" {
		t.Fatalf("unexpected step 3: status=%s fails=%d tr=%+v", status, fails, tr)
	}

	// Failure 4 while already DOWN -> stays DOWN, does not spam duplicate alert
	status, fails, tr = EvaluateStateTransition(status, fails, failRes, 3)
	if status != "DOWN" || fails != 4 || tr.StateChanged {
		t.Fatalf("unexpected step 4: status=%s fails=%d tr=%+v", status, fails, tr)
	}

	// Recovery -> UP + RESOLVED alert
	status, fails, tr = EvaluateStateTransition(status, fails, okRes, 3)
	if status != "UP" || fails != 0 || !tr.StateChanged || tr.NewState != "RESOLVED" {
		t.Fatalf("unexpected recovery: status=%s fails=%d tr=%+v", status, fails, tr)
	}
}
