package kube

import "fmt"

// Client-side rate limits and poll concurrency are coupled: worker pools must
// fit inside Burst, and QPS must absorb steady-state list traffic.
// Keep these defaults together; TestDefaultPollConcurrencyFitsClientBurst
// enforces the inequality so the constraint cannot drift.
const ClientQPS float32 = 100

const (
	ClientBurst              = 200
	DefaultMRPollConcurrency = 20
	DefaultXRPollConcurrency = 20
	DefaultListPageSize      = 500
)

// ValidatePollConcurrency checks that inventory poll worker counts fit the
// client burst allowance. Call after config.Load so env overrides cannot
// silently exceed Burst.
func ValidatePollConcurrency(mrConcurrency, xrConcurrency int) error {
	if err := assertPollConcurrencyFitsBurst("MR_POLL_CONCURRENCY", mrConcurrency, ClientBurst, ClientQPS); err != nil {
		return err
	}
	return assertPollConcurrencyFitsBurst("XR_POLL_CONCURRENCY", xrConcurrency, ClientBurst, ClientQPS)
}

func assertPollConcurrencyFitsBurst(name string, concurrency, burst int, qps float32) error {
	if concurrency < 1 {
		return fmt.Errorf("%s must be >= 1, got %d", name, concurrency)
	}
	if burst < 1 {
		return fmt.Errorf("clientBurst must be >= 1, got %d", burst)
	}
	if qps < 1 {
		return fmt.Errorf("clientQPS must be >= 1, got %v", qps)
	}
	if concurrency > burst {
		return fmt.Errorf("%s (%d) exceeds clientBurst (%d) — keep poll pools within the client burst allowance (defaults in pkg/kube/ratelimit.go)", name, concurrency, burst)
	}
	return nil
}
