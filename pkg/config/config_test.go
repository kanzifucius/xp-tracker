package config

import (
	"log/slog"
	"os"
	"testing"

	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestParseGVR_Valid(t *testing.T) {
	tests := []struct {
		input string
		want  schema.GroupVersionResource
	}{
		{
			input: "platform.example.org/v1alpha1/postgresqlinstances",
			want: schema.GroupVersionResource{
				Group: "platform.example.org", Version: "v1alpha1", Resource: "postgresqlinstances",
			},
		},
		{
			input: "apps/v1/deployments",
			want: schema.GroupVersionResource{
				Group: "apps", Version: "v1", Resource: "deployments",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseGVR(tt.input)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("got %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestParseGVR_Invalid(t *testing.T) {
	tests := []string{
		"",
		"only-one-segment",
		"two/segments",
		"//",
		"group//resource",
		"/version/resource",
		"group/version/",
	}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			_, err := ParseGVR(input)
			if err == nil {
				t.Errorf("expected error for input %q, got nil", input)
			}
		})
	}
}

func TestParseGVRs_Valid(t *testing.T) {
	input := "platform.example.org/v1alpha1/postgresqlinstances, platform.example.org/v1alpha1/kafkatopics"
	gvrs, err := ParseGVRs(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gvrs) != 2 {
		t.Fatalf("expected 2 GVRs, got %d", len(gvrs))
	}
	if gvrs[0].Resource != "postgresqlinstances" {
		t.Errorf("expected postgresqlinstances, got %s", gvrs[0].Resource)
	}
	if gvrs[1].Resource != "kafkatopics" {
		t.Errorf("expected kafkatopics, got %s", gvrs[1].Resource)
	}
}

func TestParseGVRs_Empty(t *testing.T) {
	_, err := ParseGVRs("")
	if err == nil {
		t.Error("expected error for empty input")
	}
}

func TestParseGVRs_TrailingComma(t *testing.T) {
	input := "platform.example.org/v1alpha1/postgresqlinstances,"
	gvrs, err := ParseGVRs(input)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gvrs) != 1 {
		t.Fatalf("expected 1 GVR, got %d", len(gvrs))
	}
}

func TestLoad_Defaults(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS": "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":    "platform.example.org/v1alpha1/xpostgresqlinstances",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if cfg.CompositionLabelKey != "crossplane.io/composition-name" {
		t.Errorf("expected default composition label key, got %s", cfg.CompositionLabelKey)
	}
	if cfg.PollIntervalSeconds != 30 {
		t.Errorf("expected default poll interval 30, got %d", cfg.PollIntervalSeconds)
	}
	if cfg.MRPollConcurrency != 20 {
		t.Errorf("expected default MR poll concurrency 20, got %d", cfg.MRPollConcurrency)
	}
	if cfg.XRPollConcurrency != 20 {
		t.Errorf("expected default XR poll concurrency 20, got %d", cfg.XRPollConcurrency)
	}
	if cfg.ListPageSize != 500 {
		t.Errorf("expected default list page size 500, got %d", cfg.ListPageSize)
	}
	if cfg.DiscoveryIntervalSeconds != 300 {
		t.Errorf("expected default discovery interval 300, got %d", cfg.DiscoveryIntervalSeconds)
	}
	if cfg.MetricsAddr != ":8080" {
		t.Errorf("expected default metrics addr :8080, got %s", cfg.MetricsAddr)
	}
	if cfg.LogLevel != slog.LevelInfo {
		t.Errorf("expected default log level info, got %s", cfg.LogLevel)
	}
	if len(cfg.Namespaces) != 0 {
		t.Errorf("expected no namespaces, got %v", cfg.Namespaces)
	}
	if len(cfg.EnvClaimGVRs) != 1 || len(cfg.EnvXRGVRs) != 1 {
		t.Errorf("expected env GVR overrides to be captured, got claims=%d xrs=%d",
			len(cfg.EnvClaimGVRs), len(cfg.EnvXRGVRs))
	}
	if !cfg.MRXRParentLabels {
		t.Error("expected MRXRParentLabels default true")
	}
	if !cfg.XRParentLabels {
		t.Error("expected XRParentLabels default true")
	}
}

func TestLoad_AllOptions(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":                 "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":                    "platform.example.org/v1alpha1/xpostgresqlinstances",
		"KUBE_NAMESPACE_SCOPE":       "team-a, team-b",
		"CREATOR_ANNOTATION_KEY":     "platform.example.org/creator",
		"TEAM_ANNOTATION_KEY":        "platform.example.org/team",
		"COMPOSITION_LABEL_KEY":      "custom.io/comp",
		"MR_XR_PARENT_LABELS":        "false",
		"XR_PARENT_LABELS":           "false",
		"POLL_INTERVAL_SECONDS":      "15",
		"MR_POLL_CONCURRENCY":        "40",
		"XR_POLL_CONCURRENCY":        "10",
		"LIST_PAGE_SIZE":             "250",
		"DISCOVERY_INTERVAL_SECONDS": "60",
		"METRICS_ADDR":               ":9090",
		"LOG_LEVEL":                  "debug",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(cfg.Namespaces) != 2 || cfg.Namespaces[0] != "team-a" || cfg.Namespaces[1] != "team-b" {
		t.Errorf("unexpected namespaces: %v", cfg.Namespaces)
	}
	if cfg.CreatorAnnotationKey != "platform.example.org/creator" {
		t.Errorf("unexpected creator key: %s", cfg.CreatorAnnotationKey)
	}
	if cfg.TeamAnnotationKey != "platform.example.org/team" {
		t.Errorf("unexpected team key: %s", cfg.TeamAnnotationKey)
	}
	if cfg.CompositionLabelKey != "custom.io/comp" {
		t.Errorf("unexpected composition label key: %s", cfg.CompositionLabelKey)
	}
	if cfg.MRXRParentLabels {
		t.Error("expected MRXRParentLabels false when MR_XR_PARENT_LABELS=false")
	}
	if cfg.XRParentLabels {
		t.Error("expected XRParentLabels false when XR_PARENT_LABELS=false")
	}
	if cfg.PollIntervalSeconds != 15 {
		t.Errorf("unexpected poll interval: %d", cfg.PollIntervalSeconds)
	}
	if cfg.MRPollConcurrency != 40 {
		t.Errorf("unexpected MR poll concurrency: %d", cfg.MRPollConcurrency)
	}
	if cfg.XRPollConcurrency != 10 {
		t.Errorf("unexpected XR poll concurrency: %d", cfg.XRPollConcurrency)
	}
	if cfg.ListPageSize != 250 {
		t.Errorf("unexpected list page size: %d", cfg.ListPageSize)
	}
	if cfg.DiscoveryIntervalSeconds != 60 {
		t.Errorf("unexpected discovery interval: %d", cfg.DiscoveryIntervalSeconds)
	}
	if cfg.MetricsAddr != ":9090" {
		t.Errorf("unexpected metrics addr: %s", cfg.MetricsAddr)
	}
	if cfg.LogLevel != slog.LevelDebug {
		t.Errorf("unexpected log level: %s", cfg.LogLevel)
	}
}

func TestLoad_MRXRParentLabels(t *testing.T) {
	t.Run("true", func(t *testing.T) {
		setEnvs(t, map[string]string{"MR_XR_PARENT_LABELS": "yes"})
		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !cfg.MRXRParentLabels {
			t.Error("expected true")
		}
	})
	t.Run("invalid", func(t *testing.T) {
		setEnvs(t, map[string]string{"MR_XR_PARENT_LABELS": "maybe"})
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid MR_XR_PARENT_LABELS")
		}
	})
}

func TestLoad_XRParentLabels(t *testing.T) {
	t.Run("false", func(t *testing.T) {
		setEnvs(t, map[string]string{"XR_PARENT_LABELS": "0"})
		cfg, err := Load()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if cfg.XRParentLabels {
			t.Error("expected false")
		}
	})
	t.Run("invalid", func(t *testing.T) {
		setEnvs(t, map[string]string{"XR_PARENT_LABELS": "maybe"})
		if _, err := Load(); err == nil {
			t.Fatal("expected error for invalid XR_PARENT_LABELS")
		}
	})
}

func TestParseLogLevel(t *testing.T) {
	tests := []struct {
		input   string
		want    slog.Level
		wantErr bool
	}{
		{input: "debug", want: slog.LevelDebug},
		{input: "INFO", want: slog.LevelInfo},
		{input: " warn ", want: slog.LevelWarn},
		{input: "warning", want: slog.LevelWarn},
		{input: "error", want: slog.LevelError},
		{input: "trace", wantErr: true},
		{input: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			got, err := ParseLogLevel(tt.input)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tt.input)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tt.want {
				t.Errorf("ParseLogLevel(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func TestLoad_InvalidLogLevel(t *testing.T) {
	setEnvs(t, map[string]string{
		"LOG_LEVEL": "verbose",
	})

	if _, err := Load(); err == nil {
		t.Error("expected error for invalid LOG_LEVEL")
	}
}

func TestLoad_DiscoveryIntervalZeroDisables(t *testing.T) {
	setEnvs(t, map[string]string{
		"DISCOVERY_INTERVAL_SECONDS": "0",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.DiscoveryIntervalSeconds != 0 {
		t.Errorf("expected discovery interval 0 (disabled), got %d", cfg.DiscoveryIntervalSeconds)
	}
}

func TestLoad_InvalidDiscoveryInterval(t *testing.T) {
	setEnvs(t, map[string]string{
		"DISCOVERY_INTERVAL_SECONDS": "-1",
	})

	if _, err := Load(); err == nil {
		t.Error("expected error for negative DISCOVERY_INTERVAL_SECONDS")
	}
}

func TestSnapshotAndApplyDiscoveredInventory(t *testing.T) {
	cfg := &Config{
		ClaimGVRs: []schema.GroupVersionResource{
			{Group: "g", Version: "v1", Resource: "claims"},
		},
		XRGVRs: []schema.GroupVersionResource{
			{Group: "g", Version: "v1", Resource: "xrs"},
		},
	}

	snap := cfg.SnapshotPollTargets()
	if len(snap.ClaimGVRs) != 1 || len(snap.XRGVRs) != 1 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	cfg.ApplyDiscoveredInventory(DiscoveredInventory{
		ClaimGVRs: []schema.GroupVersionResource{
			{Group: "g", Version: "v1", Resource: "claims"},
			{Group: "g", Version: "v1", Resource: "moreclaims"},
		},
		XRGVRs: []schema.GroupVersionResource{
			{Group: "g", Version: "v1", Resource: "xrs"},
			{Group: "g", Version: "v1", Resource: "morexrs"},
		},
		XRGVRSScopes:    map[string]ResourceScope{"g/v1/morexrs": ResourceScopeNamespaced},
		MRGVRSScopes:    map[string]ResourceScope{},
		MRProviderNames: map[string]string{},
	})

	snap = cfg.SnapshotPollTargets()
	if len(snap.ClaimGVRs) != 2 || len(snap.XRGVRs) != 2 {
		t.Fatalf("unexpected inventory after apply: %+v", snap)
	}
	if !cfg.IsNamespacedXR(schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "morexrs"}) {
		t.Error("expected morexrs to be namespaced after apply")
	}
}

func TestApplyDiscoveredInventory_AlwaysMergesEnv(t *testing.T) {
	t.Parallel()

	extraClaim := schema.GroupVersionResource{Group: "env", Version: "v1", Resource: "extraclaims"}
	extraXR := schema.GroupVersionResource{Group: "env", Version: "v1", Resource: "extraxrs"}
	extraMR := schema.GroupVersionResource{Group: "env", Version: "v1", Resource: "extramrs"}
	discoveredClaim := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "claims"}
	discoveredXR := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "xrs"}
	discoveredMR := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "mrs"}

	cfg := &Config{
		EnvClaimGVRs: []schema.GroupVersionResource{extraClaim},
		EnvXRGVRs:    []schema.GroupVersionResource{extraXR},
		EnvMRGVRs:    []schema.GroupVersionResource{extraMR},
	}
	cfg.ApplyDiscoveredInventory(DiscoveredInventory{
		ClaimGVRs:       []schema.GroupVersionResource{discoveredClaim},
		XRGVRs:          []schema.GroupVersionResource{discoveredXR},
		MRGVRs:          []schema.GroupVersionResource{discoveredMR},
		XRGVRSScopes:    map[string]ResourceScope{},
		MRGVRSScopes:    map[string]ResourceScope{},
		MRProviderNames: map[string]string{},
	})

	snap := cfg.SnapshotPollTargets()
	assertContainsGVR(t, snap.ClaimGVRs, "env/v1/extraclaims")
	assertContainsGVR(t, snap.XRGVRs, "env/v1/extraxrs")
	assertContainsGVR(t, snap.MRGVRs, "env/v1/extramrs")
	assertContainsGVR(t, snap.ClaimGVRs, "g/v1/claims")
}

// TestApplyDiscoveredInventory_CatchesPre55Overwrite shows that installing
// discovery-only slices via a raw assign (pre-#55) drops env overrides, while
// ApplyDiscoveredInventory keeps them.
func TestApplyDiscoveredInventory_CatchesPre55Overwrite(t *testing.T) {
	t.Parallel()

	extra := schema.GroupVersionResource{Group: "env", Version: "v1", Resource: "extraclaims"}
	discovered := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "claims"}

	// Pre-#55 mistake: assign discovered over inventory and ignore Env*.
	broken := &Config{EnvClaimGVRs: []schema.GroupVersionResource{extra}}
	broken.ClaimGVRs = []schema.GroupVersionResource{discovered}
	if containsGVR(broken.ClaimGVRs, "env/v1/extraclaims") {
		t.Fatal("precondition: raw assign must drop env override")
	}

	fixed := &Config{EnvClaimGVRs: []schema.GroupVersionResource{extra}}
	fixed.ApplyDiscoveredInventory(DiscoveredInventory{
		ClaimGVRs: []schema.GroupVersionResource{discovered},
	})
	if !containsGVR(fixed.ClaimGVRs, "env/v1/extraclaims") {
		t.Fatal("ApplyDiscoveredInventory must merge EnvClaimGVRs (see #55) — do not assign discovery over ClaimGVRs")
	}
}

func TestMergeGVRs(t *testing.T) {
	t.Parallel()

	a := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "as"}
	b := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "bs"}
	dup := schema.GroupVersionResource{Group: "g", Version: "v1", Resource: "as"}

	got := MergeGVRs([]schema.GroupVersionResource{a}, []schema.GroupVersionResource{dup, b})
	if len(got) != 2 {
		t.Fatalf("expected 2 GVRs, got %d", len(got))
	}
	if gvrKey(got[0]) != "g/v1/as" || gvrKey(got[1]) != "g/v1/bs" {
		t.Fatalf("unexpected merge order/content: %v", got)
	}
}

func assertContainsGVR(t *testing.T, gvrs []schema.GroupVersionResource, want string) {
	t.Helper()
	if !containsGVR(gvrs, want) {
		t.Fatalf("expected GVR %q in %v", want, gvrs)
	}
}

func containsGVR(gvrs []schema.GroupVersionResource, want string) bool {
	for _, gvr := range gvrs {
		if gvrKey(gvr) == want {
			return true
		}
	}
	return false
}

func TestLoad_WithoutStaticGVRs(t *testing.T) {
	// Clear all env vars
	setEnvs(t, map[string]string{})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error without static GVRs: %v", err)
	}
	if len(cfg.ClaimGVRs) != 0 {
		t.Errorf("expected zero claim GVRs, got %d", len(cfg.ClaimGVRs))
	}
	if len(cfg.XRGVRs) != 0 {
		t.Errorf("expected zero XR GVRs, got %d", len(cfg.XRGVRs))
	}
}

func TestLoad_InvalidPollInterval(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":            "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":               "platform.example.org/v1alpha1/xpostgresqlinstances",
		"POLL_INTERVAL_SECONDS": "abc",
	})

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid POLL_INTERVAL_SECONDS")
	}
}

func TestLoad_InvalidPollConcurrency(t *testing.T) {
	setEnvs(t, map[string]string{
		"MR_POLL_CONCURRENCY": "0",
	})
	if _, err := Load(); err == nil {
		t.Error("expected error for zero MR_POLL_CONCURRENCY")
	}

	setEnvs(t, map[string]string{
		"XR_POLL_CONCURRENCY": "nope",
	})
	if _, err := Load(); err == nil {
		t.Error("expected error for invalid XR_POLL_CONCURRENCY")
	}

	setEnvs(t, map[string]string{
		"LIST_PAGE_SIZE": "-1",
	})
	if _, err := Load(); err == nil {
		t.Error("expected error for invalid LIST_PAGE_SIZE")
	}
}

func TestLoad_ZeroPollInterval(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":            "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":               "platform.example.org/v1alpha1/xpostgresqlinstances",
		"POLL_INTERVAL_SECONDS": "0",
	})

	_, err := Load()
	if err == nil {
		t.Error("expected error for zero POLL_INTERVAL_SECONDS")
	}
}

func TestLoad_StoreBackendDefaults(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS": "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":    "platform.example.org/v1alpha1/xpostgresqlinstances",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.StoreBackend != "memory" {
		t.Errorf("expected default store backend 'memory', got %q", cfg.StoreBackend)
	}
	if cfg.S3KeyPrefix != "xp-tracker" {
		t.Errorf("expected default S3 key prefix 'xp-tracker', got %q", cfg.S3KeyPrefix)
	}
	if cfg.S3Region != "us-east-1" {
		t.Errorf("expected default S3 region 'us-east-1', got %q", cfg.S3Region)
	}
	if cfg.S3Bucket != "" {
		t.Errorf("expected empty S3 bucket, got %q", cfg.S3Bucket)
	}
	if cfg.S3Endpoint != "" {
		t.Errorf("expected empty S3 endpoint, got %q", cfg.S3Endpoint)
	}
}

func TestLoad_StoreBackendS3(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":    "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":       "platform.example.org/v1alpha1/xpostgresqlinstances",
		"STORE_BACKEND": "s3",
		"S3_BUCKET":     "my-snapshots",
		"S3_KEY_PREFIX": "prod/xp",
		"S3_REGION":     "eu-west-1",
		"S3_ENDPOINT":   "http://minio:9000",
	})

	cfg, err := Load()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.StoreBackend != "s3" {
		t.Errorf("expected store backend 's3', got %q", cfg.StoreBackend)
	}
	if cfg.S3Bucket != "my-snapshots" {
		t.Errorf("expected S3 bucket 'my-snapshots', got %q", cfg.S3Bucket)
	}
	if cfg.S3KeyPrefix != "prod/xp" {
		t.Errorf("expected S3 key prefix 'prod/xp', got %q", cfg.S3KeyPrefix)
	}
	if cfg.S3Region != "eu-west-1" {
		t.Errorf("expected S3 region 'eu-west-1', got %q", cfg.S3Region)
	}
	if cfg.S3Endpoint != "http://minio:9000" {
		t.Errorf("expected S3 endpoint 'http://minio:9000', got %q", cfg.S3Endpoint)
	}
}

func TestLoad_StoreBackendS3MissingBucket(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":    "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":       "platform.example.org/v1alpha1/xpostgresqlinstances",
		"STORE_BACKEND": "s3",
	})

	_, err := Load()
	if err == nil {
		t.Error("expected error when STORE_BACKEND=s3 but S3_BUCKET is missing")
	}
}

func TestLoad_StoreBackendInvalid(t *testing.T) {
	setEnvs(t, map[string]string{
		"CLAIM_GVRS":    "platform.example.org/v1alpha1/postgresqlinstances",
		"XR_GVRS":       "platform.example.org/v1alpha1/xpostgresqlinstances",
		"STORE_BACKEND": "redis",
	})

	_, err := Load()
	if err == nil {
		t.Error("expected error for invalid STORE_BACKEND")
	}
}

// setEnvs sets environment variables for the duration of the test and clears
// all config-related env vars first to ensure clean state.
func setEnvs(t *testing.T, envs map[string]string) {
	t.Helper()
	keys := []string{
		"CLAIM_GVRS", "XR_GVRS", "MR_GVRS", "KUBE_NAMESPACE_SCOPE",
		"CREATOR_ANNOTATION_KEY", "TEAM_ANNOTATION_KEY",
		"COMPOSITION_LABEL_KEY", "COMPOSITE_LABEL_KEY",
		"MR_XR_PARENT_LABELS",
		"XR_PARENT_LABELS",
		"MR_OWNER_XR_LABELS",
		"XR_CHILD_INFO_METRIC", "MR_OWNER_INFO_METRIC",
		"CONDITION_TRANSITION_TIMESTAMPS", "CONDITION_MESSAGE_INFO", "RESOURCE_IDENTITY_LABELS",
		"POLL_INTERVAL_SECONDS", "MR_POLL_CONCURRENCY", "XR_POLL_CONCURRENCY", "LIST_PAGE_SIZE",
		"DISCOVERY_INTERVAL_SECONDS", "METRICS_ADDR",
		"LOG_LEVEL",
		"STORE_BACKEND", "S3_BUCKET", "S3_KEY_PREFIX", "S3_REGION", "S3_ENDPOINT",
	}
	for _, k := range keys {
		if err := os.Unsetenv(k); err != nil {
			t.Fatalf("failed to unset %s: %v", k, err)
		}
	}
	for k, v := range envs {
		t.Setenv(k, v)
	}
}
