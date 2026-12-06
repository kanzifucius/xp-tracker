package metrics

import (
	"fmt"
	"strings"
	"testing"
)

// Inventory claim/XR/MR series must not carry "composition" as a Prometheus
// label. It was removed in #28 (cardinality / wrong grain); composition stays
// store-only for enrichment. Opt-in helper label "composition_revision" is
// allowed on helper metrics only.
const forbiddenInventoryCompositionLabel = "composition"

func TestInventoryCollectorsForbidCompositionLabel(t *testing.T) {
	t.Parallel()

	sets := map[string][]string{
		"claimLabels":           claimLabels,
		"xrLabelsBase":          xrLabelsBase,
		"xrLabelsWithParent":    xrLabelsWithParent,
		"mrLabels(false,false)": mrLabelNames(false, false),
		"mrLabels(true,true)":   mrLabelNames(true, true),
		"packageLabels":         packageLabels,
	}
	for name, labels := range sets {
		if err := assertNoExactLabel(labels, forbiddenInventoryCompositionLabel); err != nil {
			t.Errorf("%s: %v — keep composition out of inventory metric dimensions (see #28); use store enrichment only", name, err)
		}
	}
}

// TestInventoryCollectorsForbidCompositionLabel_CatchesPre28 replays the
// pre-#28 claim label set that still had "composition" and asserts the rule
// fails with a message that names the fix.
func TestInventoryCollectorsForbidCompositionLabel_CatchesPre28(t *testing.T) {
	t.Parallel()

	pre28ClaimLabels := []string{"group", "kind", "namespace", "composition", "creator", "team"}
	err := assertNoExactLabel(pre28ClaimLabels, forbiddenInventoryCompositionLabel)
	if err == nil {
		t.Fatal("expected ban to fail on pre-#28 claim labels that included composition")
	}
	if !strings.Contains(err.Error(), forbiddenInventoryCompositionLabel) {
		t.Fatalf("error should name %q, got: %v", forbiddenInventoryCompositionLabel, err)
	}
}

func TestHelperIdentityMayIncludeCompositionRevision(t *testing.T) {
	t.Parallel()

	// composition_revision is a different label on opt-in helpers (#83), not
	// the banned inventory dimension "composition".
	withRev := append(append([]string{}, helperIdentityLabels...), "uid", "composition_revision")
	if err := assertNoExactLabel(withRev, forbiddenInventoryCompositionLabel); err != nil {
		t.Fatalf("composition_revision on helpers must remain allowed: %v", err)
	}
	if !containsExact(withRev, "composition_revision") {
		t.Fatal("expected composition_revision in helper identity extension")
	}
}

func assertNoExactLabel(labels []string, forbidden string) error {
	for _, label := range labels {
		if label == forbidden {
			return fmt.Errorf("forbidden label %q present", forbidden)
		}
	}
	return nil
}

func containsExact(labels []string, want string) bool {
	for _, label := range labels {
		if label == want {
			return true
		}
	}
	return false
}
