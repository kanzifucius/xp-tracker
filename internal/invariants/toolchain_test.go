package invariants_test

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// Toolchain pins must agree across go.mod, .mise.toml, and CI. Agents and
// humans otherwise drift them (e.g. Go security bumps like #78) while AGENTS.md
// still hard-codes stale versions.
func TestToolchainPinsAligned(t *testing.T) {
	t.Parallel()

	root := repoRoot(t)
	goMod := mustReadGoVersion(t, filepath.Join(root, "go.mod"))
	miseGo, miseLint := mustReadMisePins(t, filepath.Join(root, ".mise.toml"))
	ciLint := mustReadCIGolangCIVersion(t, filepath.Join(root, ".github", "workflows", "ci.yml"))

	if err := assertToolchainPins(goMod, miseGo, miseLint, ciLint); err != nil {
		t.Fatal(err)
	}

	agents := filepath.Join(root, "AGENTS.md")
	if err := assertAgentsOmitsToolchainVersions(mustReadFile(t, agents)); err != nil {
		t.Fatalf("%s: %v", agents, err)
	}
}

func TestAgentsOmitsToolchainVersions_CatchesHardcodedPins(t *testing.T) {
	t.Parallel()

	stale := "# AGENTS\n- Go is provided (`go 1.26.10`, see go.mod)\n- golangci-lint 2.9.0 is installed\n"
	err := assertAgentsOmitsToolchainVersions(stale)
	if err == nil {
		t.Fatal("expected AGENTS.md check to fail on hardcoded toolchain versions")
	}
	if !strings.Contains(err.Error(), "go.mod") && !strings.Contains(err.Error(), ".mise.toml") {
		t.Fatalf("error should point at pin source files, got: %v", err)
	}
}

func TestToolchainPinsAligned_CatchesDrift(t *testing.T) {
	t.Parallel()

	// Replay a go.mod security bump that left .mise.toml / CI behind.
	err := assertToolchainPins("1.26.11", "1.26.10", "2.9.0", "2.9.0")
	if err == nil {
		t.Fatal("expected pin check to fail when go.mod and .mise.toml disagree")
	}
	if !strings.Contains(err.Error(), "go.mod") || !strings.Contains(err.Error(), ".mise.toml") {
		t.Fatalf("error should name the disagreeing files, got: %v", err)
	}

	err = assertToolchainPins("1.26.11", "1.26.11", "2.9.0", "2.8.0")
	if err == nil {
		t.Fatal("expected pin check to fail when CI golangci-lint disagrees with .mise.toml")
	}
	if !strings.Contains(err.Error(), "golangci-lint") {
		t.Fatalf("error should name golangci-lint, got: %v", err)
	}
}

func assertToolchainPins(goMod, miseGo, miseLint, ciLint string) error {
	var errs []string
	if goMod != miseGo {
		errs = append(errs, fmt.Sprintf("Go version drift: go.mod=%q .mise.toml=%q — update both (and drop version literals from AGENTS.md; point at these files)", goMod, miseGo))
	}
	if miseLint != ciLint {
		errs = append(errs, fmt.Sprintf("golangci-lint version drift: .mise.toml=%q .github/workflows/ci.yml=%q — keep CI version: in sync with .mise.toml", miseLint, ciLint))
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "\n"))
}

func mustReadGoVersion(t *testing.T, path string) string {
	t.Helper()
	data := mustReadFile(t, path)
	sc := bufio.NewScanner(strings.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "go ") {
			return strings.TrimSpace(strings.TrimPrefix(line, "go "))
		}
	}
	t.Fatalf("no go directive in %s", path)
	return ""
}

func mustReadMisePins(t *testing.T, path string) (goVer, lintVer string) {
	t.Helper()
	data := []byte(mustReadFile(t, path))
	goRe := regexp.MustCompile(`(?m)^go\s*=\s*"([^"]+)"`)
	lintRe := regexp.MustCompile(`(?m)^"golangci-lint"\s*=\s*"([^"]+)"`)
	if m := goRe.FindSubmatch(data); m != nil {
		goVer = string(m[1])
	}
	if m := lintRe.FindSubmatch(data); m != nil {
		lintVer = string(m[1])
	}
	if goVer == "" || lintVer == "" {
		t.Fatalf("missing go or golangci-lint pin in %s (go=%q lint=%q)", path, goVer, lintVer)
	}
	return goVer, lintVer
}

func mustReadCIGolangCIVersion(t *testing.T, path string) string {
	t.Helper()
	data := []byte(mustReadFile(t, path))
	// Prefer the pin immediately under golangci-lint-action.
	actionRe := regexp.MustCompile(`golangci/golangci-lint-action[^\n]*\n(?:\s+[^\n]*\n)*?\s+version:\s*v?([0-9]+\.[0-9]+\.[0-9]+)`)
	if m := actionRe.FindSubmatch(data); m != nil {
		return string(m[1])
	}
	t.Fatalf("no golangci-lint version: pin in %s", path)
	return ""
}

func assertAgentsOmitsToolchainVersions(content string) error {
	var errs []string
	if regexp.MustCompile(`(?i)go\s+1\.\d+`).MatchString(content) {
		errs = append(errs, `do not hard-code "go 1.x" here — pin lives in go.mod / .mise.toml (enforced by TestToolchainPinsAligned)`)
	}
	if regexp.MustCompile(`(?i)golangci-lint\s+\d+\.\d+`).MatchString(content) {
		errs = append(errs, `do not hard-code "golangci-lint N.N" here — pin lives in .mise.toml / CI`)
	}
	if len(errs) == 0 {
		return nil
	}
	return fmt.Errorf("%s", strings.Join(errs, "\n"))
}

func mustReadFile(t *testing.T, path string) string {
	t.Helper()
	// Paths are constructed from runtime.Caller → repo root + fixed filenames.
	data, err := os.ReadFile(path) //nolint:gosec // G304: fixed repo-relative pin files only
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func repoRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	// internal/invariants -> repo root
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}
