package kube

import (
	"strings"
	"testing"

	"github.com/kanzifucius/xp-tracker/pkg/config"
)

func TestDefaultPollConcurrencyFitsClientBurst(t *testing.T) {
	t.Parallel()

	if err := ValidatePollConcurrency(DefaultMRPollConcurrency, DefaultXRPollConcurrency); err != nil {
		t.Fatal(err)
	}
}

func TestValidatePollConcurrency_CatchesOversizedPool(t *testing.T) {
	t.Parallel()

	err := ValidatePollConcurrency(500, DefaultXRPollConcurrency)
	if err == nil {
		t.Fatal("expected failure when MR_POLL_CONCURRENCY exceeds clientBurst")
	}
	if !strings.Contains(err.Error(), "MR_POLL_CONCURRENCY") || !strings.Contains(err.Error(), "clientBurst") {
		t.Fatalf("error should name MR_POLL_CONCURRENCY and clientBurst, got: %v", err)
	}

	err = ValidatePollConcurrency(DefaultMRPollConcurrency, 500)
	if err == nil {
		t.Fatal("expected failure when XR_POLL_CONCURRENCY exceeds clientBurst")
	}
	if !strings.Contains(err.Error(), "XR_POLL_CONCURRENCY") {
		t.Fatalf("error should name XR_POLL_CONCURRENCY, got: %v", err)
	}
}

func TestConfigDefaultsMatchRatelimitDefaults(t *testing.T) {
	// Not parallel: clears env via t.Setenv.
	for _, k := range []string{"MR_POLL_CONCURRENCY", "XR_POLL_CONCURRENCY", "LIST_PAGE_SIZE"} {
		t.Setenv(k, "")
	}

	cfg, err := config.Load()
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if cfg.MRPollConcurrency != DefaultMRPollConcurrency {
		t.Errorf("config MRPollConcurrency default %d != kube DefaultMRPollConcurrency %d", cfg.MRPollConcurrency, DefaultMRPollConcurrency)
	}
	if cfg.XRPollConcurrency != DefaultXRPollConcurrency {
		t.Errorf("config XRPollConcurrency default %d != kube DefaultXRPollConcurrency %d", cfg.XRPollConcurrency, DefaultXRPollConcurrency)
	}
	if cfg.ListPageSize != DefaultListPageSize {
		t.Errorf("config ListPageSize default %d != kube DefaultListPageSize %d", cfg.ListPageSize, DefaultListPageSize)
	}
}
