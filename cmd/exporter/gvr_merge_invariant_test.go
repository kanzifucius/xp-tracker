package main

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

const applyDiscoveredInventoryName = "ApplyDiscoveredInventory"

// Discovery install must go through Config.ApplyDiscoveredInventory so env
// CLAIM_GVRS/XR_GVRS/MR_GVRS merges cannot be forgotten (#55).
func TestApplyDiscoveredUsesConfigMerge(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(mainSourcePathForMerge(t))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if err := assertApplyDiscoveredInventory(string(src)); err != nil {
		t.Fatal(err)
	}
}

// TestApplyDiscoveredUsesConfigMerge_CatchesPre55Overwrite replays installing
// discovery via ReplaceInventory / raw assign without env merge.
func TestApplyDiscoveredUsesConfigMerge_CatchesPre55Overwrite(t *testing.T) {
	t.Parallel()

	pre55 := `package main

func applyDiscoveredGVRs() {
	cfg.ReplaceInventory(config.DiscoveredInventory{
		ClaimGVRs: claimGVRs,
		XRGVRs:    xrGVRs,
		MRGVRs:    mrGVRs,
	})
}
`
	err := assertApplyDiscoveredInventory(pre55)
	if err == nil {
		t.Fatal("expected invariant to fail when ApplyDiscoveredInventory is missing")
	}
	if !strings.Contains(err.Error(), applyDiscoveredInventoryName) {
		t.Fatalf("error should name %q, got: %v", applyDiscoveredInventoryName, err)
	}
}

func assertApplyDiscoveredInventory(src string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", src, 0)
	if err != nil {
		return fmt.Errorf("parse main.go: %w", err)
	}

	fn := findFunc(file, "applyDiscoveredGVRs")
	if fn == nil {
		// Whole-file scan when the helper is inlined into run in a fixture.
		fn = findFunc(file, "run")
	}
	if fn == nil {
		// Fixture may only define applyDiscoveredGVRs without run.
		for _, decl := range file.Decls {
			if f, ok := decl.(*ast.FuncDecl); ok {
				fn = f
				break
			}
		}
	}
	if fn == nil {
		return fmt.Errorf("applyDiscoveredGVRs: missing; discovery install must call %s (see #55)", applyDiscoveredInventoryName)
	}

	if !funcCallsSelector(fn, applyDiscoveredInventoryName) {
		return fmt.Errorf("applyDiscoveredGVRs must call Config.%s so env GVR overrides merge with discovery (see #55) — do not ReplaceInventory with discovery-only slices", applyDiscoveredInventoryName)
	}
	if funcCallsIdentOrSelector(fn, "ReplaceInventory") {
		return fmt.Errorf("applyDiscoveredGVRs must not call ReplaceInventory; use %s which merges Env* (#55)", applyDiscoveredInventoryName)
	}
	if funcCallsIdentOrSelector(fn, "mergeGVRs") {
		return fmt.Errorf("do not merge GVRs in main; %s merges Env* inside config (#55)", applyDiscoveredInventoryName)
	}
	return nil
}

func funcCallsSelector(fn *ast.FuncDecl, sel string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		s, ok := call.Fun.(*ast.SelectorExpr)
		if ok && s.Sel.Name == sel {
			found = true
			return false
		}
		return true
	})
	return found
}

func funcCallsIdentOrSelector(fn *ast.FuncDecl, name string) bool {
	found := false
	ast.Inspect(fn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := call.Fun.(type) {
		case *ast.Ident:
			if fun.Name == name {
				found = true
				return false
			}
		case *ast.SelectorExpr:
			if fun.Sel.Name == name {
				found = true
				return false
			}
		}
		return true
	})
	return found
}

func findFunc(file *ast.File, name string) *ast.FuncDecl {
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Recv != nil {
			continue
		}
		if fn.Name.Name == name {
			return fn
		}
	}
	return nil
}

func mainSourcePathForMerge(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "main.go")
}
