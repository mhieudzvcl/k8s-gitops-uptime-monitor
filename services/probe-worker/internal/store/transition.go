package store

import (
	"fmt"

	"github.com/mhieudzvcl/k8s-gitops-uptime-monitor/services/probe-worker/internal/prober"
)

// EvaluateStateTransition computes the next target status, consecutive failure counter,
// and whether an alertable incident transition (DOWN or RESOLVED) occurred.
func EvaluateStateTransition(
	currentStatus string,
	consecutiveFailures int,
	res prober.Result,
	failureThreshold int,
) (nextStatus string, nextFailures int, transition Transition) {
	if failureThreshold < 1 {
		failureThreshold = 3
	}

	if res.Status == "UP" {
		if currentStatus == "DOWN" {
			transition = Transition{
				StateChanged: true,
				NewState:     "RESOLVED",
				Reason:       fmt.Sprintf("Target recovered with HTTP %d (%.2f ms)", res.StatusCode, res.LatencyMs),
			}
		}
		return "UP", 0, transition
	}

	nextFailures = consecutiveFailures + 1
	nextStatus = currentStatus

	if nextFailures >= failureThreshold {
		nextStatus = "DOWN"
		if currentStatus != "DOWN" {
			transition = Transition{
				StateChanged: true,
				NewState:     "DOWN",
				Reason:       fmt.Sprintf("Failed %d consecutive probes: %s", nextFailures, res.ErrorMessage),
			}
		}
		return nextStatus, nextFailures, transition
	}

	if nextStatus == "UNKNOWN" || nextStatus == "UP" {
		nextStatus = "DEGRADED"
	}
	return nextStatus, nextFailures, transition
}
