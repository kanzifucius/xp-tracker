package main

import (
	"go/ast"
	"path/filepath"
	"runtime"
	"testing"
)

// findFunc returns the package-level function named name, or nil.
// Shared by AST invariant tests so helpers are not redeclared across files.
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

func exporterMainSourcePath(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Join(filepath.Dir(file), "main.go")
}
