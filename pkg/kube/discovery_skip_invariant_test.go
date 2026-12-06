package kube

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// discoverySkipHelper is the shared per-item skip path both XRD and MRD
// discovery must call. Returning fmt.Errorf from a single bad item is the
// fail-closed weed fixed for MRDs in #50 and repeated for XRDs in #69.
const discoverySkipHelper = "skipUnusableDefinition"

var discoveryFunctionsRequiringSkip = []string{
	"DiscoverFromXRD",
	"DiscoverMRGVRsFromMRDs",
}

func TestDiscoverySiblingSkipInvariant(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(discoverySourcePath(t))
	if err != nil {
		t.Fatalf("read discovery.go: %v", err)
	}
	if err := assertDiscoveryFunctionsCallSkipHelper(string(src)); err != nil {
		t.Fatal(err)
	}
}

// TestDiscoverySiblingSkipInvariant_CatchesFailClosedXRD replays the pre-#69
// asymmetry: MRD items skipped via the shared helper, XRD items still
// fail-closed with return fmt.Errorf("derive ..."). The invariant must name
// the fix so agents do not reintroduce sibling drift.
func TestDiscoverySiblingSkipInvariant_CatchesFailClosedXRD(t *testing.T) {
	t.Parallel()

	pre69 := `package kube

import "fmt"

func DiscoverFromXRD() error {
	for _, item := range items {
		_, _, _, err := xrdToGVRs(item)
		if err != nil {
			name := item.GetName()
			return fmt.Errorf("derive GVRs from XRD %q: %w", name, err)
		}
	}
	return nil
}

func DiscoverMRGVRsFromMRDs() {
	for _, item := range items {
		_, err := mrdToGVR(item)
		if err != nil {
			skipUnusableDefinition("mrd", item.GetName(), err, mrdSkipReason(err), nil)
			continue
		}
	}
}
`
	err := assertDiscoveryFunctionsCallSkipHelper(pre69)
	if err == nil {
		t.Fatal("expected invariant to fail on pre-#69 fail-closed XRD path")
	}
	if !strings.Contains(err.Error(), discoverySkipHelper) {
		t.Fatalf("error should name the fix %q, got: %v", discoverySkipHelper, err)
	}
	if !strings.Contains(err.Error(), "DiscoverFromXRD") {
		t.Fatalf("error should name DiscoverFromXRD, got: %v", err)
	}
}

func assertDiscoveryFunctionsCallSkipHelper(src string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "discovery.go", src, 0)
	if err != nil {
		return fmt.Errorf("parse discovery source: %w", err)
	}

	funcs := map[string]*ast.FuncDecl{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		funcs[fn.Name.Name] = fn
	}

	var errs []string
	for _, name := range discoveryFunctionsRequiringSkip {
		fn, ok := funcs[name]
		if !ok {
			errs = append(errs, fmt.Sprintf("%s: missing from discovery.go; if renamed, update discoveryFunctionsRequiringSkip", name))
			continue
		}
		if !funcCallsIdent(fn, discoverySkipHelper) {
			errs = append(errs, fmt.Sprintf(
				"%s: malformed items must call %s (warn+count+continue), not fail the whole discovery run — see #50/#69 sibling skip parity",
				name, discoverySkipHelper,
			))
		}
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "\n"))
}

func funcCallsIdent(fn *ast.FuncDecl, name string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		ident, ok := call.Fun.(*ast.Ident)
		if ok && ident.Name == name {
			found = true
			return false
		}
		return true
	})
	return found
}

func discoverySourcePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "discovery.go")
}
