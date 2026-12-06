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

// /readyz must flip ready only after Poller.FirstPollDone (#55). A fixed
// time.Sleep before SetReady races a slow first poll and was the previous bug.
func TestReadyzWaitsOnFirstPollDone(t *testing.T) {
	t.Parallel()

	src, err := os.ReadFile(mainSourcePath(t))
	if err != nil {
		t.Fatalf("read main.go: %v", err)
	}
	if err := assertReadyzUsesFirstPollDone(string(src)); err != nil {
		t.Fatal(err)
	}
}

// TestReadyzWaitsOnFirstPollDone_CatchesSleepHack replays the pre-#55
// readiness path (time.Sleep then SetReady) and asserts the invariant fails
// naming FirstPollDone.
func TestReadyzWaitsOnFirstPollDone_CatchesSleepHack(t *testing.T) {
	t.Parallel()

	pre55 := `package main

import "time"

func run() error {
	go func() {
		time.Sleep(100 * time.Millisecond)
		srv.SetReady()
	}()
	return nil
}
`
	err := assertReadyzUsesFirstPollDone(pre55)
	if err == nil {
		t.Fatal("expected invariant to fail on pre-#55 time.Sleep readiness hack")
	}
	msg := err.Error()
	if !strings.Contains(msg, "FirstPollDone") {
		t.Fatalf("error should name FirstPollDone, got: %v", err)
	}
	if !strings.Contains(msg, "time.Sleep") {
		t.Fatalf("error should mention time.Sleep, got: %v", err)
	}
}

func assertReadyzUsesFirstPollDone(src string) error {
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "main.go", src, 0)
	if err != nil {
		return fmt.Errorf("parse main.go: %w", err)
	}

	runFn := findFunc(file, "run")
	if runFn == nil {
		return fmt.Errorf("run: missing from main.go; if renamed, update readyz invariant")
	}

	hasSetReady := false
	hasFirstPollDone := false
	hasSleep := false
	ast.Inspect(runFn, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch name := callName(call); name {
		case "SetReady":
			hasSetReady = true
		case "FirstPollDone":
			hasFirstPollDone = true
		case "Sleep":
			if isTimeSleep(call) {
				hasSleep = true
			}
		}
		return true
	})

	var errs []string
	if !hasSetReady {
		errs = append(errs, "run must call SetReady so /readyz can become ready")
	}
	if !hasFirstPollDone {
		errs = append(errs, "run must wait on Poller.FirstPollDone before SetReady (see #55) — do not use time.Sleep for readiness")
	}
	if hasSleep {
		errs = append(errs, "run must not call time.Sleep for readiness; wait on FirstPollDone instead (see #55)")
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "\n"))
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

func callName(call *ast.CallExpr) string {
	switch fun := call.Fun.(type) {
	case *ast.Ident:
		return fun.Name
	case *ast.SelectorExpr:
		return fun.Sel.Name
	default:
		return ""
	}
}

func isTimeSleep(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || sel.Sel.Name != "Sleep" {
		return false
	}
	ident, ok := sel.X.(*ast.Ident)
	return ok && ident.Name == "time"
}

func mainSourcePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "main.go")
}
