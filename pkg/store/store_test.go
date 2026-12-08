package store

import (
	"sort"
	"sync"
	"testing"
	"time"
)

func TestNew(t *testing.T) {
	s := New()
	if s.ClaimCount() != 0 {
		t.Errorf("expected 0 claims, got %d", s.ClaimCount())
	}
	if s.XRCount() != 0 {
		t.Errorf("expected 0 XRs, got %d", s.XRCount())
	}
}

func TestReplaceClaims(t *testing.T) {
	s := New()

	claims := []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a", Ready: true},
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "b", Ready: false},
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns2", Name: "c", Ready: true},
	}
	s.ReplaceClaims("g1/v1/k1s", claims)

	if s.ClaimCount() != 3 {
		t.Fatalf("expected 3 claims, got %d", s.ClaimCount())
	}

	snap := s.SnapshotClaims()
	if len(snap) != 3 {
		t.Fatalf("expected 3 in snapshot, got %d", len(snap))
	}
}

func TestReplaceClaims_RemovesStale(t *testing.T) {
	s := New()

	s.ReplaceClaims("g1/v1/k1s", []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a"},
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "b"},
	})
	if s.ClaimCount() != 2 {
		t.Fatalf("expected 2, got %d", s.ClaimCount())
	}

	// Replace with smaller set — "b" should be removed.
	s.ReplaceClaims("g1/v1/k1s", []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a"},
	})
	if s.ClaimCount() != 1 {
		t.Fatalf("expected 1 after replace, got %d", s.ClaimCount())
	}
}

func TestReplaceClaims_DifferentGVRs(t *testing.T) {
	s := New()

	s.ReplaceClaims("g1/v1/k1s", []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a"},
	})
	s.ReplaceClaims("g1/v1/k2s", []ClaimInfo{
		{GVR: "g1/v1/k2s", Group: "g1", Kind: "K2", Namespace: "ns1", Name: "x"},
	})

	if s.ClaimCount() != 2 {
		t.Fatalf("expected 2 claims across GVRs, got %d", s.ClaimCount())
	}

	// Replacing one GVR with empty should only remove that GVR's entries.
	s.ReplaceClaims("g1/v1/k1s", nil)
	if s.ClaimCount() != 1 {
		t.Fatalf("expected 1 claim after removing g1/v1/k1s, got %d", s.ClaimCount())
	}

	snap := s.SnapshotClaims()
	if snap[0].Kind != "K2" {
		t.Errorf("expected K2, got %s", snap[0].Kind)
	}
}

func TestReplaceClaims_SameNameAcrossGVRs(t *testing.T) {
	s := New()

	// Distinct claim kinds can share namespace/name; GVR-aware keys must keep both.
	s.ReplaceClaims("g1/v1/apps", []ClaimInfo{
		{GVR: "g1/v1/apps", Group: "g1", Kind: "App", Namespace: "team-a", Name: "app", Ready: true},
	})
	s.ReplaceClaims("g1/v1/databases", []ClaimInfo{
		{GVR: "g1/v1/databases", Group: "g1", Kind: "Database", Namespace: "team-a", Name: "app", Ready: false},
	})

	if s.ClaimCount() != 2 {
		t.Fatalf("expected 2 claims with identical namespace/name across GVRs, got %d", s.ClaimCount())
	}

	kinds := map[string]bool{}
	for _, c := range s.SnapshotClaims() {
		kinds[c.Kind] = true
		if c.Namespace != "team-a" || c.Name != "app" {
			t.Fatalf("unexpected claim identity: %+v", c)
		}
	}
	if !kinds["App"] || !kinds["Database"] {
		t.Fatalf("expected both App and Database claims, got %v", kinds)
	}

	s.ReplaceClaims("g1/v1/apps", nil)
	if s.ClaimCount() != 1 {
		t.Fatalf("expected 1 claim after clearing apps GVR, got %d", s.ClaimCount())
	}
	if got := s.SnapshotClaims()[0].Kind; got != "Database" {
		t.Fatalf("expected Database to remain, got %s", got)
	}
}

func TestReplaceXRs(t *testing.T) {
	s := New()

	xrs := []XRInfo{
		{GVR: "g1/v1/xk1s", Group: "g1", Kind: "XK1", Name: "xr1", Composition: "comp-a", Ready: true},
		{GVR: "g1/v1/xk1s", Group: "g1", Kind: "XK1", Name: "xr2", Composition: "comp-b", Ready: false},
	}
	s.ReplaceXRs("g1/v1/xk1s", xrs)

	if s.XRCount() != 2 {
		t.Fatalf("expected 2 XRs, got %d", s.XRCount())
	}

	snap := s.SnapshotXRs()
	if len(snap) != 2 {
		t.Fatalf("expected 2 in snapshot, got %d", len(snap))
	}
}

func TestReplaceXRs_RemovesStale(t *testing.T) {
	s := New()

	s.ReplaceXRs("g1/v1/xk1s", []XRInfo{
		{GVR: "g1/v1/xk1s", Group: "g1", Kind: "XK1", Name: "xr1"},
		{GVR: "g1/v1/xk1s", Group: "g1", Kind: "XK1", Name: "xr2"},
	})
	s.ReplaceXRs("g1/v1/xk1s", []XRInfo{
		{GVR: "g1/v1/xk1s", Group: "g1", Kind: "XK1", Name: "xr1"},
	})

	if s.XRCount() != 1 {
		t.Fatalf("expected 1 XR after replace, got %d", s.XRCount())
	}
}

func TestEnrichClaimCompositions(t *testing.T) {
	s := New()

	// Add XRs first.
	s.ReplaceXRs("g1/v1/xpostgres", []XRInfo{
		{GVR: "g1/v1/xpostgres", Group: "g1", Kind: "XPostgreSQL", Name: "xr-abc", Composition: "comp-prod"},
		{GVR: "g1/v1/xpostgres", Group: "g1", Kind: "XPostgreSQL", Name: "xr-def", Composition: "comp-dev"},
	})

	// Add claims referencing XRs.
	s.ReplaceClaims("g1/v1/postgres", []ClaimInfo{
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db1", XRRef: "xr-abc"},
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db2", XRRef: "xr-def"},
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db3", XRRef: ""}, // no ref
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db4", XRRef: "xr-missing"},
	})

	s.EnrichClaimCompositions()

	snap := s.SnapshotClaims()
	byName := make(map[string]ClaimInfo)
	for _, c := range snap {
		byName[c.Name] = c
	}

	if byName["db1"].Composition != "comp-prod" {
		t.Errorf("db1: expected comp-prod, got %q", byName["db1"].Composition)
	}
	if byName["db2"].Composition != "comp-dev" {
		t.Errorf("db2: expected comp-dev, got %q", byName["db2"].Composition)
	}
	if byName["db3"].Composition != "" {
		t.Errorf("db3: expected empty composition, got %q", byName["db3"].Composition)
	}
	if byName["db4"].Composition != "" {
		t.Errorf("db4: expected empty composition (missing XR), got %q", byName["db4"].Composition)
	}
}

func TestEnrichXRClaims(t *testing.T) {
	s := New()

	s.ReplaceXRs("g1/v1/xpostgres", []XRInfo{
		{GVR: "g1/v1/xpostgres", Group: "g1", Kind: "XPostgreSQL", Name: "xr-abc"},
		{GVR: "g1/v1/xpostgres", Group: "g1", Kind: "XPostgreSQL", Name: "xr-def", ClaimName: "label-claim", ClaimNS: "label-ns"},
		{GVR: "g1/v1/xpostgres", Group: "g1", Kind: "XPostgreSQL", Name: "xr-orphan"},
	})

	s.ReplaceClaims("g1/v1/postgres", []ClaimInfo{
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db1", XRRef: "xr-abc"},
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns2", Name: "db2", XRRef: "xr-def"},
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db3", XRRef: ""},
		{GVR: "g1/v1/postgres", Group: "g1", Kind: "PostgreSQL", Namespace: "ns1", Name: "db4", XRRef: "xr-missing"},
	})

	s.EnrichXRClaims()

	snap := s.SnapshotXRs()
	byName := make(map[string]XRInfo)
	for _, x := range snap {
		byName[x.Name] = x
	}

	if byName["xr-abc"].ClaimName != "db1" {
		t.Errorf("xr-abc: expected claim name db1, got %q", byName["xr-abc"].ClaimName)
	}
	if byName["xr-abc"].ClaimNS != "ns1" {
		t.Errorf("xr-abc: expected claim namespace ns1, got %q", byName["xr-abc"].ClaimNS)
	}
	if byName["xr-def"].ClaimName != "label-claim" {
		t.Errorf("xr-def: expected label-derived claim name preserved, got %q", byName["xr-def"].ClaimName)
	}
	if byName["xr-def"].ClaimNS != "label-ns" {
		t.Errorf("xr-def: expected label-derived claim namespace preserved, got %q", byName["xr-def"].ClaimNS)
	}
	if byName["xr-orphan"].ClaimName != "" {
		t.Errorf("xr-orphan: expected empty claim name, got %q", byName["xr-orphan"].ClaimName)
	}
}

func TestEnrichMRClaims_PrefersNamespacedXR(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xwidgets", []XRInfo{
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Namespace: "team-a", Name: "widget", ClaimName: "claim-a", ClaimNS: "team-a"},
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Namespace: "team-b", Name: "widget", ClaimName: "claim-b", ClaimNS: "team-b"},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "team-b", Name: "resource", XRName: "widget"},
	})

	s.EnrichMRClaims()

	mrs := s.SnapshotMRs()
	if len(mrs) != 1 {
		t.Fatalf("expected one MR, got %d", len(mrs))
	}
	if mrs[0].ClaimName != "claim-b" || mrs[0].ClaimNS != "team-b" {
		t.Fatalf("expected team-b XR linkage, got %q/%q", mrs[0].ClaimName, mrs[0].ClaimNS)
	}
	if mrs[0].XRKind != "XWidget" || mrs[0].XRNamespace != "team-b" || mrs[0].XRGroup != "g1" {
		t.Fatalf("expected typed XR parent XWidget/team-b/g1, got %q/%q/%q",
			mrs[0].XRKind, mrs[0].XRNamespace, mrs[0].XRGroup)
	}
}

func TestEnrichMRClaims_AmbiguousXRLeavesTypedLabelsEmpty(t *testing.T) {
	s := New()
	// Two XR kinds share the same namespace/name — composite label alone is ambiguous.
	s.ReplaceXRs("g1/v1/xwidgets", []XRInfo{
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Namespace: "team-a", Name: "shared", ClaimName: "c1", ClaimNS: "team-a"},
	})
	s.ReplaceXRs("g1/v1/xgadgets", []XRInfo{
		{GVR: "g1/v1/xgadgets", Group: "g1", Kind: "XGadget", Namespace: "team-a", Name: "shared", ClaimName: "c2", ClaimNS: "team-a"},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "team-a", Name: "resource", XRName: "shared"},
	})

	s.EnrichMRClaims()

	mrs := s.SnapshotMRs()
	if len(mrs) != 1 {
		t.Fatalf("expected one MR, got %d", len(mrs))
	}
	if mrs[0].XRKind != "" || mrs[0].XRNamespace != "" || mrs[0].XRGroup != "" {
		t.Fatalf("expected empty typed XR labels when ambiguous, got kind=%q ns=%q group=%q",
			mrs[0].XRKind, mrs[0].XRNamespace, mrs[0].XRGroup)
	}
	if mrs[0].ClaimName != "" || mrs[0].ClaimNS != "" {
		t.Fatalf("expected no claim enrichment when XR match is ambiguous, got %q/%q",
			mrs[0].ClaimName, mrs[0].ClaimNS)
	}
}

func TestEnrichMROwners_FromOwnerRefs(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1", UID: "uid-net-1"},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{
			GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource",
			Namespace: "team-a", Name: "nop-1", XRName: "root-app",
			OwnerXRName: "net-1", OwnerXRKind: "XNetwork", OwnerXRGroup: "g1", OwnerXRUID: "uid-net-1",
		},
	})
	s.EnrichMROwners()
	got := s.SnapshotMRs()[0]
	if got.OwnerXRName != "net-1" || got.OwnerXRKind != "XNetwork" || got.OwnerXRNamespace != "team-a" || got.OwnerXRGroup != "g1" || got.OwnerXRUID != "uid-net-1" {
		t.Fatalf("owner: got %q/%q/%q/%q/%q", got.OwnerXRName, got.OwnerXRKind, got.OwnerXRNamespace, got.OwnerXRGroup, got.OwnerXRUID)
	}
	if got.XRName != "root-app" {
		t.Fatalf("composite xr_name must stay root-app, got %q", got.XRName)
	}
}

func TestEnrichMROwners_RejectsSameNameReplacement(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1", UID: "uid-net-new"},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{
			GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource",
			Namespace: "team-a", Name: "nop-1",
			OwnerXRName: "net-1", OwnerXRKind: "XNetwork", OwnerXRGroup: "g1", OwnerXRUID: "uid-net-old",
		},
	})
	s.EnrichMROwners()
	got := s.SnapshotMRs()[0]
	if got.OwnerXRName != "" || got.OwnerXRUID != "" {
		t.Fatalf("stale owner UID must not attach to same-name replacement, got name=%q uid=%q",
			got.OwnerXRName, got.OwnerXRUID)
	}
}

func TestEnrichMROwners_ResourceRefsFallback(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{
			GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1",
			ResourceRefs: []ComposedRef{{APIVersion: "nop.crossplane.io/v1alpha1", Kind: "NopResource", Name: "nop-1"}},
		},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{
			GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource",
			Namespace: "team-a", Name: "nop-1", XRName: "root-app",
		},
	})
	s.EnrichMROwners()
	got := s.SnapshotMRs()[0]
	if got.OwnerXRName != "net-1" || got.OwnerXRKind != "XNetwork" {
		t.Fatalf("expected resourceRefs owner net-1/XNetwork, got %q/%q", got.OwnerXRName, got.OwnerXRKind)
	}
}

func TestEnrichMROwners_AmbiguousResourceRefsCleared(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{
			GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1",
			ResourceRefs: []ComposedRef{{Kind: "NopResource", Name: "nop-1"}},
		},
	})
	s.ReplaceXRs("g1/v1/xvaults", []XRInfo{
		{
			GVR: "g1/v1/xvaults", Group: "g1", Kind: "XVault", Namespace: "team-a", Name: "vault-1",
			ResourceRefs: []ComposedRef{{Kind: "NopResource", Name: "nop-1"}},
		},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource",
			Namespace: "team-a", Name: "nop-1", XRName: "root"},
	})
	s.EnrichMROwners()
	got := s.SnapshotMRs()[0]
	if got.OwnerXRName != "" || got.OwnerXRKind != "" {
		t.Fatalf("ambiguous resourceRefs must leave owner empty, got %q/%q", got.OwnerXRName, got.OwnerXRKind)
	}
}

func TestEnrichXRParents_ResolvesNamespacedParent(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xapps", []XRInfo{
		{GVR: "g1/v1/xapps", Group: "g1", Kind: "XApp", Namespace: "team-a", Name: "app-1", UID: "uid-app-1"},
	})
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{
			GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1", UID: "uid-net-1",
			ParentKind: "XApp", ParentName: "app-1", ParentGroup: "g1", ParentUID: "uid-app-1",
		},
	})

	s.EnrichXRParents()

	byName := map[string]XRInfo{}
	for _, xr := range s.SnapshotXRs() {
		byName[xr.Name] = xr
	}
	child := byName["net-1"]
	if child.ParentKind != "XApp" || child.ParentName != "app-1" || child.ParentNamespace != "team-a" || child.ParentGroup != "g1" || child.ParentUID != "uid-app-1" {
		t.Fatalf("expected resolved parent XApp/app-1/team-a/g1/uid-app-1, got %q/%q/%q/%q/%q",
			child.ParentKind, child.ParentName, child.ParentNamespace, child.ParentGroup, child.ParentUID)
	}
	root := byName["app-1"]
	if root.ParentName != "" {
		t.Fatalf("root should keep empty parent_name, got %q", root.ParentName)
	}
}

func TestEnrichXRParents_ClearsMissingParent(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{
			GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1",
			ParentKind: "XApp", ParentName: "missing", ParentGroup: "g1", ParentUID: "uid-missing",
		},
	})
	s.EnrichXRParents()
	got := s.SnapshotXRs()[0]
	if got.ParentName != "" || got.ParentKind != "" || got.ParentNamespace != "" || got.ParentGroup != "" || got.ParentUID != "" {
		t.Fatalf("expected parent cleared when missing, got kind=%q name=%q ns=%q group=%q uid=%q",
			got.ParentKind, got.ParentName, got.ParentNamespace, got.ParentGroup, got.ParentUID)
	}
}

func TestEnrichXRParents_RejectsSameNameReplacement(t *testing.T) {
	s := New()
	// Parent recreated with the same name but a new UID; child's ownerRef still
	// points at the deleted owner's UID.
	s.ReplaceXRs("g1/v1/xapps", []XRInfo{
		{GVR: "g1/v1/xapps", Group: "g1", Kind: "XApp", Namespace: "team-a", Name: "app-1", UID: "uid-app-new"},
	})
	s.ReplaceXRs("g1/v1/xnetworks", []XRInfo{
		{
			GVR: "g1/v1/xnetworks", Group: "g1", Kind: "XNetwork", Namespace: "team-a", Name: "net-1",
			ParentKind: "XApp", ParentName: "app-1", ParentGroup: "g1", ParentUID: "uid-app-old",
		},
	})
	s.EnrichXRParents()
	got := s.SnapshotXRs()
	var child XRInfo
	for _, xr := range got {
		if xr.Name == "net-1" {
			child = xr
		}
	}
	if child.ParentName != "" || child.ParentUID != "" {
		t.Fatalf("stale owner UID must not attach to same-name replacement, got name=%q uid=%q",
			child.ParentName, child.ParentUID)
	}
}

func TestEnrichMRClaims_ClearsStaleTypedLabelsWhenAmbiguous(t *testing.T) {
	s := New()
	s.ReplaceXRs("g1/v1/xwidgets", []XRInfo{
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Namespace: "team-a", Name: "shared"},
	})
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource",
			Namespace: "team-a", Name: "resource", XRName: "shared",
			XRKind: "XWidget", XRNamespace: "team-a", XRGroup: "g1"},
	})
	s.EnrichMRClaims()
	if got := s.SnapshotMRs()[0]; got.XRKind != "XWidget" {
		t.Fatalf("precondition: expected XWidget, got %q", got.XRKind)
	}

	// Second XR kind with the same name makes the match ambiguous.
	s.ReplaceXRs("g1/v1/xgadgets", []XRInfo{
		{GVR: "g1/v1/xgadgets", Group: "g1", Kind: "XGadget", Namespace: "team-a", Name: "shared"},
	})
	s.EnrichMRClaims()

	got := s.SnapshotMRs()[0]
	if got.XRKind != "" || got.XRGroup != "" || got.XRNamespace != "" {
		t.Fatalf("expected typed labels cleared when ambiguous, got kind=%q ns=%q group=%q",
			got.XRKind, got.XRNamespace, got.XRGroup)
	}
}

func TestReplaceMRs(t *testing.T) {
	s := New()
	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "default", Name: "nop-1", XRName: "xr-1"},
	})
	if s.MRCount() != 1 {
		t.Fatalf("expected 1 MR, got %d", s.MRCount())
	}
}

func TestReplacePackages(t *testing.T) {
	s := New()
	s.ReplacePackages("pkg.crossplane.io/v1/providers", []PackageInfo{
		{GVR: "pkg.crossplane.io/v1/providers", Kind: "Provider", Name: "provider-nop", Healthy: true, Installed: true},
	})
	s.ReplacePackages("pkg.crossplane.io/v1beta1/functions", []PackageInfo{
		{GVR: "pkg.crossplane.io/v1beta1/functions", Kind: "Function", Name: "function-patch-and-transform", Healthy: false, Installed: true},
	})
	if s.PackageCount() != 2 {
		t.Fatalf("expected 2 packages, got %d", s.PackageCount())
	}

	// Same metadata name across kinds must not collide.
	s.ReplacePackages("pkg.crossplane.io/v1/providers", []PackageInfo{
		{GVR: "pkg.crossplane.io/v1/providers", Kind: "Provider", Name: "shared", Healthy: true, Installed: true},
	})
	s.ReplacePackages("pkg.crossplane.io/v1beta1/functions", []PackageInfo{
		{GVR: "pkg.crossplane.io/v1beta1/functions", Kind: "Function", Name: "shared", Healthy: true, Installed: true},
	})
	if s.PackageCount() != 2 {
		t.Fatalf("expected provider+function with same name to coexist, got %d", s.PackageCount())
	}

	// Stale GVR entries are removed on replace.
	s.ReplacePackages("pkg.crossplane.io/v1/providers", nil)
	if s.PackageCount() != 1 {
		t.Fatalf("expected 1 package after clearing providers, got %d", s.PackageCount())
	}
	pkgs := s.SnapshotPackages()
	if len(pkgs) != 1 || pkgs[0].Kind != "Function" {
		t.Fatalf("expected remaining Function, got %#v", pkgs)
	}
}

func TestEnrichMRClaims(t *testing.T) {
	s := New()

	s.ReplaceXRs("g1/v1/xwidgets", []XRInfo{
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Name: "xr-abc", ClaimName: "widget-a", ClaimNS: "team-alpha"},
		{GVR: "g1/v1/xwidgets", Group: "g1", Kind: "XWidget", Name: "xr-labeled", ClaimName: "direct-claim", ClaimNS: "direct-ns"},
	})

	s.ReplaceMRs("nop.crossplane.io/v1alpha1/nopresources", []MRInfo{
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "default", Name: "nop-1", XRName: "xr-abc"},
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "default", Name: "nop-2", XRName: "xr-labeled", ClaimName: "label-claim", ClaimNS: "label-ns"},
		{GVR: "nop.crossplane.io/v1alpha1/nopresources", Group: "nop.crossplane.io", Kind: "NopResource", Namespace: "default", Name: "nop-3", XRName: "xr-missing"},
	})

	s.EnrichMRClaims()

	snap := s.SnapshotMRs()
	byName := make(map[string]MRInfo)
	for _, m := range snap {
		byName[m.Name] = m
	}

	if byName["nop-1"].ClaimName != "widget-a" || byName["nop-1"].ClaimNS != "team-alpha" {
		t.Errorf("nop-1: expected claim widget-a/team-alpha, got %q/%q", byName["nop-1"].ClaimName, byName["nop-1"].ClaimNS)
	}
	if byName["nop-1"].XRKind != "XWidget" || byName["nop-1"].XRGroup != "g1" || byName["nop-1"].XRNamespace != "" {
		t.Errorf("nop-1: expected typed XR XWidget/g1/\"\", got %q/%q/%q",
			byName["nop-1"].XRKind, byName["nop-1"].XRGroup, byName["nop-1"].XRNamespace)
	}
	if byName["nop-2"].ClaimName != "label-claim" || byName["nop-2"].ClaimNS != "label-ns" {
		t.Errorf("nop-2: expected label-derived claim preserved, got %q/%q", byName["nop-2"].ClaimName, byName["nop-2"].ClaimNS)
	}
	if byName["nop-2"].XRKind != "XWidget" || byName["nop-2"].XRGroup != "g1" {
		t.Errorf("nop-2: expected typed XR even when claim labels set, got kind=%q group=%q",
			byName["nop-2"].XRKind, byName["nop-2"].XRGroup)
	}
	if byName["nop-3"].ClaimName != "" {
		t.Errorf("nop-3: expected empty claim name, got %q", byName["nop-3"].ClaimName)
	}
	if byName["nop-3"].XRKind != "" || byName["nop-3"].XRGroup != "" {
		t.Errorf("nop-3: expected empty typed XR fields when XR missing, got kind=%q group=%q",
			byName["nop-3"].XRKind, byName["nop-3"].XRGroup)
	}
}

func TestSnapshotClaims_IsCopy(t *testing.T) {
	s := New()
	s.ReplaceClaims("g1/v1/k1s", []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a"},
	})

	snap := s.SnapshotClaims()
	snap[0].Name = "mutated"

	snap2 := s.SnapshotClaims()
	if snap2[0].Name != "a" {
		t.Errorf("snapshot mutation leaked: got %s", snap2[0].Name)
	}
}

func TestConcurrentAccess(t *testing.T) {
	s := New()
	var wg sync.WaitGroup
	now := time.Now()

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			claims := make([]ClaimInfo, 100)
			for j := range claims {
				claims[j] = ClaimInfo{
					GVR:       "g1/v1/k1s",
					Group:     "g1",
					Kind:      "K1",
					Namespace: "ns",
					Name:      "claim-" + time.Now().String(),
					Ready:     j%2 == 0,
					CreatedAt: now,
				}
			}
			s.ReplaceClaims("g1/v1/k1s", claims)
		}(i)
	}

	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = s.SnapshotClaims()
			_ = s.ClaimCount()
		}()
	}

	wg.Wait()
}

func TestSnapshotClaims_Deterministic(t *testing.T) {
	s := New()
	s.ReplaceClaims("g1/v1/k1s", []ClaimInfo{
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "c"},
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "a"},
		{GVR: "g1/v1/k1s", Group: "g1", Kind: "K1", Namespace: "ns1", Name: "b"},
	})

	snap := s.SnapshotClaims()
	sort.Slice(snap, func(i, j int) bool {
		return snap[i].Name < snap[j].Name
	})

	if snap[0].Name != "a" || snap[1].Name != "b" || snap[2].Name != "c" {
		t.Errorf("unexpected order: %v", snap)
	}
}
