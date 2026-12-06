package kube

import (
	"fmt"
	"strings"
	"testing"
)

func TestMRPollConcurrencyFitsClientBurst(t *testing.T) {
	t.Parallel()

	if err := assertMRPollFitsBurst(mrPollConcurrency, clientBurst, clientQPS); err != nil {
		t.Fatal(err)
	}
}

func TestMRPollConcurrencyFitsClientBurst_CatchesOversizedPool(t *testing.T) {
	t.Parallel()

	err := assertMRPollFitsBurst(500, 200, 100)
	if err == nil {
		t.Fatal("expected failure when mrPollConcurrency exceeds clientBurst")
	}
	if !strings.Contains(err.Error(), "mrPollConcurrency") || !strings.Contains(err.Error(), "clientBurst") {
		t.Fatalf("error should name mrPollConcurrency and clientBurst, got: %v", err)
	}
}

func assertMRPollFitsBurst(concurrency, burst int, qps float32) error {
	if concurrency < 1 {
		return fmt.Errorf("mrPollConcurrency must be >= 1, got %d", concurrency)
	}
	if burst < 1 {
		return fmt.Errorf("clientBurst must be >= 1, got %d", burst)
	}
	if qps < 1 {
		return fmt.Errorf("clientQPS must be >= 1, got %v", qps)
	}
	if concurrency > burst {
		return fmt.Errorf("mrPollConcurrency (%d) exceeds clientBurst (%d) — keep both in pkg/kube/ratelimit.go so the MR poll pool fits the client burst allowance", concurrency, burst)
	}
	return nil
}
