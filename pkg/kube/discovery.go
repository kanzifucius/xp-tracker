package kube

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/client-go/dynamic"

	"github.com/kanzifucius/xp-tracker/pkg/config"
	"github.com/kanzifucius/xp-tracker/pkg/metrics"
)

// Sentinel errors returned when deriving a GVR from an XRD, MRD, or shared
// apiExtensionSpec fails. Mapped to short Prometheus reason labels in
// xrdSkipReason / mrdSkipReason so operators can alert without crashing the
// exporter.
var (
	errMissingGroup                   = errors.New("missing spec.group")
	errMissingPlural                  = errors.New("missing spec.names.plural")
	errMissingVersions                = errors.New("missing spec.versions")
	errNoStorageOrServedVersion       = errors.New("no storage or served version found")
	errNoReferenceableOrServedVersion = errors.New("no referenceable or served version found")
)

const packageLabelKey = "pkg.crossplane.io/package"

var xrdV1GVR = schema.GroupVersionResource{
	Group:    "apiextensions.crossplane.io",
	Version:  "v1",
	Resource: "compositeresourcedefinitions",
}

var xrdV2GVR = schema.GroupVersionResource{
	Group:    "apiextensions.crossplane.io",
	Version:  "v2",
	Resource: "compositeresourcedefinitions",
}

var mrdGVR = schema.GroupVersionResource{
	Group:    "apiextensions.crossplane.io",
	Version:  "v1alpha1",
	Resource: "managedresourcedefinitions",
}

// DiscoverFromXRD discovers claim and XR GVRs from Crossplane v1 and v2 XRDs.
// The returned scope map is keyed by group/version/resource.
func DiscoverFromXRD(ctx context.Context, client dynamic.Interface) ([]schema.GroupVersionResource, []schema.GroupVersionResource, map[string]config.ResourceScope, error) {
	claimSet := map[string]schema.GroupVersionResource{}
	xrSet := map[string]schema.GroupVersionResource{}
	xrScopes := map[string]config.ResourceScope{}

	for _, xrdGVR := range []schema.GroupVersionResource{xrdV1GVR, xrdV2GVR} {
		list, err := client.Resource(xrdGVR).List(ctx, metav1.ListOptions{})
		if err != nil {
			return nil, nil, nil, fmt.Errorf("list %s compositeresourcedefinitions: %w", xrdGVR.Version, err)
		}

		for _, item := range list.Items {
			xrGVR, claimGVR, hasClaim, err := xrdToGVRs(item)
			if err != nil {
				skipUnusableDefinition("xrd", item.GetName(), err, xrdSkipReason(err), metrics.XRDDiscoverySkipped)
				continue
			}

			key := gvrKey(xrGVR)
			xrSet[key] = xrGVR
			xrScopes[key] = xrdScope(item, xrdGVR.Version)
			if hasClaim {
				claimSet[gvrKey(claimGVR)] = claimGVR
			}
		}
	}

	return mapToSortedSlice(claimSet), mapToSortedSlice(xrSet), xrScopes, nil
}

// DiscoverMRGVRsFromMRDs discovers provider Managed Resource GVRs from Active
// Crossplane ManagedResourceDefinitions.
func DiscoverMRGVRsFromMRDs(ctx context.Context, client dynamic.Interface) ([]schema.GroupVersionResource, map[string]string, map[string]config.ResourceScope, error) {
	list, err := client.Resource(mrdGVR).List(ctx, metav1.ListOptions{})
	if err != nil {
		return nil, nil, nil, fmt.Errorf("list managedresourcedefinitions: %w", err)
	}

	gvrSet := map[string]schema.GroupVersionResource{}
	providerNames := map[string]string{}
	scopes := map[string]config.ResourceScope{}

	for _, item := range list.Items {
		if !isActiveMRD(item) {
			continue
		}

		mrGVR, err := mrdToGVR(item)
		if err != nil {
			skipUnusableDefinition("mrd", item.GetName(), err, mrdSkipReason(err), metrics.MRDDiscoverySkipped)
			continue
		}

		key := gvrKey(mrGVR)
		gvrSet[key] = mrGVR
		providerNames[key] = providerFromMRD(item)
		scopes[key] = mrdScope(item, mrGVR.Group)
	}

	return mapToSortedSlice(gvrSet), providerNames, scopes, nil
}

func xrdScope(xrd unstructured.Unstructured, apiVersion string) config.ResourceScope {
	if scope, found, _ := unstructured.NestedString(xrd.Object, "spec", "scope"); found {
		switch config.ResourceScope(scope) {
		case config.ResourceScopeNamespaced, config.ResourceScopeCluster, config.ResourceScopeLegacyCluster:
			return config.ResourceScope(scope)
		}
	}
	if apiVersion == "v2" {
		return config.ResourceScopeNamespaced
	}
	return config.ResourceScopeLegacyCluster
}

func mrdScope(mrd unstructured.Unstructured, group string) config.ResourceScope {
	if scope, found, _ := unstructured.NestedString(mrd.Object, "spec", "scope"); found {
		switch config.ResourceScope(scope) {
		case config.ResourceScopeNamespaced, config.ResourceScopeCluster, config.ResourceScopeLegacyCluster:
			return config.ResourceScope(scope)
		}
	}
	if strings.Contains(group, ".m.") {
		return config.ResourceScopeNamespaced
	}
	return config.ResourceScopeLegacyCluster
}

func isActiveMRD(mrd unstructured.Unstructured) bool {
	state, found, err := unstructured.NestedString(mrd.Object, "spec", "state")
	if err != nil || !found {
		return false
	}
	return state == "Active"
}

func providerFromMRD(mrd unstructured.Unstructured) string {
	if pkg := mrd.GetLabels()[packageLabelKey]; pkg != "" {
		return pkg
	}
	for _, ref := range mrd.GetOwnerReferences() {
		if ref.Kind == "Provider" && ref.Name != "" {
			return ref.Name
		}
	}
	return ""
}

func mrdToGVR(mrd unstructured.Unstructured) (schema.GroupVersionResource, error) {
	return apiExtensionSpecToGVR(mrd)
}

func apiExtensionSpecToGVR(obj unstructured.Unstructured) (schema.GroupVersionResource, error) {
	group, found, err := unstructured.NestedString(obj.Object, "spec", "group")
	if err != nil || !found || group == "" {
		return schema.GroupVersionResource{}, errMissingGroup
	}

	plural, found, err := unstructured.NestedString(obj.Object, "spec", "names", "plural")
	if err != nil || !found || plural == "" {
		return schema.GroupVersionResource{}, errMissingPlural
	}

	version, err := selectCRDVersion(obj)
	if err != nil {
		return schema.GroupVersionResource{}, err
	}

	return schema.GroupVersionResource{
		Group:    group,
		Version:  version,
		Resource: plural,
	}, nil
}

func selectCRDVersion(crd unstructured.Unstructured) (string, error) {
	versions, found, err := unstructured.NestedSlice(crd.Object, "spec", "versions")
	if err != nil || !found || len(versions) == 0 {
		return "", errMissingVersions
	}

	for _, v := range versions {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		storage, storageFound, _ := unstructured.NestedBool(vm, "storage")
		name, _, _ := unstructured.NestedString(vm, "name")
		if storageFound && storage && name != "" {
			return name, nil
		}
	}

	for _, v := range versions {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		served, servedFound, _ := unstructured.NestedBool(vm, "served")
		name, _, _ := unstructured.NestedString(vm, "name")
		if servedFound && served && name != "" {
			return name, nil
		}
	}

	return "", errNoStorageOrServedVersion
}

// skipUnusableDefinition warns, increments the skip counter, and is the only
// supported per-item failure path for XRD/MRD discovery (#50, #69).
func skipUnusableDefinition(kind, name string, err error, reason string, counter *prometheus.CounterVec) {
	if name == "" {
		name = "<unknown>"
	}
	slog.Warn("skipping "+kind+" with unusable spec", kind, name, "reason", reason, "error", err)
	counter.WithLabelValues(reason).Inc()
}

// mrdSkipReason maps a GVR-derivation error to a short Prometheus label value.
func mrdSkipReason(err error) string {
	switch {
	case errors.Is(err, errMissingGroup):
		return metrics.MRDSkipReasonMissingGroup
	case errors.Is(err, errMissingPlural):
		return metrics.MRDSkipReasonMissingPlural
	case errors.Is(err, errMissingVersions):
		return metrics.MRDSkipReasonMissingVersions
	case errors.Is(err, errNoStorageOrServedVersion):
		return metrics.MRDSkipReasonNoStorageOrServedVersion
	default:
		return metrics.MRDSkipReasonOther
	}
}

func xrdToGVRs(xrd unstructured.Unstructured) (schema.GroupVersionResource, schema.GroupVersionResource, bool, error) {
	group, found, err := unstructured.NestedString(xrd.Object, "spec", "group")
	if err != nil || !found || group == "" {
		return schema.GroupVersionResource{}, schema.GroupVersionResource{}, false, errMissingGroup
	}

	xrPlural, found, err := unstructured.NestedString(xrd.Object, "spec", "names", "plural")
	if err != nil || !found || xrPlural == "" {
		return schema.GroupVersionResource{}, schema.GroupVersionResource{}, false, errMissingPlural
	}

	version, err := selectVersion(xrd)
	if err != nil {
		return schema.GroupVersionResource{}, schema.GroupVersionResource{}, false, err
	}

	xrGVR := schema.GroupVersionResource{
		Group:    group,
		Version:  version,
		Resource: xrPlural,
	}

	claimPlural, found, err := unstructured.NestedString(xrd.Object, "spec", "claimNames", "plural")
	if err != nil || !found || claimPlural == "" {
		return xrGVR, schema.GroupVersionResource{}, false, nil
	}

	claimGVR := schema.GroupVersionResource{
		Group:    group,
		Version:  version,
		Resource: claimPlural,
	}
	return xrGVR, claimGVR, true, nil
}

func selectVersion(xrd unstructured.Unstructured) (string, error) {
	versions, found, err := unstructured.NestedSlice(xrd.Object, "spec", "versions")
	if err != nil || !found || len(versions) == 0 {
		return "", errMissingVersions
	}

	for _, v := range versions {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		referenceable, _, _ := unstructured.NestedBool(vm, "referenceable")
		name, _, _ := unstructured.NestedString(vm, "name")
		if referenceable && name != "" {
			return name, nil
		}
	}

	for _, v := range versions {
		vm, ok := v.(map[string]interface{})
		if !ok {
			continue
		}
		served, servedFound, _ := unstructured.NestedBool(vm, "served")
		name, _, _ := unstructured.NestedString(vm, "name")
		if servedFound && served && name != "" {
			return name, nil
		}
	}

	return "", errNoReferenceableOrServedVersion
}

// xrdSkipReason maps a GVR-derivation error to a short Prometheus label value.
func xrdSkipReason(err error) string {
	switch {
	case errors.Is(err, errMissingGroup):
		return metrics.XRDSkipReasonMissingGroup
	case errors.Is(err, errMissingPlural):
		return metrics.XRDSkipReasonMissingPlural
	case errors.Is(err, errMissingVersions):
		return metrics.XRDSkipReasonMissingVersions
	case errors.Is(err, errNoReferenceableOrServedVersion):
		return metrics.XRDSkipReasonNoReferenceableOrServedVersion
	default:
		return metrics.XRDSkipReasonOther
	}
}

func mapToSortedSlice(items map[string]schema.GroupVersionResource) []schema.GroupVersionResource {
	keys := make([]string, 0, len(items))
	for key := range items {
		keys = append(keys, key)
	}
	sort.Strings(keys)

	out := make([]schema.GroupVersionResource, 0, len(keys))
	for _, key := range keys {
		out = append(out, items[key])
	}
	return out
}

func gvrKey(gvr schema.GroupVersionResource) string {
	return gvr.Group + "/" + gvr.Version + "/" + gvr.Resource
}
