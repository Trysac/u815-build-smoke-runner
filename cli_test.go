package buildsmokerunner_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

func runCLI(args ...string) (int, string, string) {
	var out, errb bytes.Buffer
	code := bsr.Run(context.Background(), args, &out, &errb, testDeps())
	return code, out.String(), errb.String()
}

func TestCombineExitCodes(t *testing.T) {
	cases := []struct {
		in   []int
		want int
	}{
		{nil, 3}, {[]int{0, 0}, 0}, {[]int{0, 1}, 1}, {[]int{1, 3}, 3}, {[]int{3, 2, 1}, 2}, {[]int{0, 3}, 3},
	}
	for _, c := range cases {
		if got := bsr.CombineExitCodes(c.in...); got != c.want {
			t.Errorf("%v: got %d want %d", c.in, got, c.want)
		}
	}
	if bsr.ExitCodeFor(nil) != 0 || bsr.ExitCodeFor(errors.New("x")) != 2 {
		t.Error("ExitCodeFor mapping")
	}
}

func TestErrorFormat(t *testing.T) {
	e := &bsr.Error{Code: "usage", Message: "m"}
	if e.Error() != "usage: m" {
		t.Errorf("got %q", e.Error())
	}
}

func TestUsageErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"bogus"},
		{"run", "--nope", "x"},
		{"run", "--plan"},
		{"run", "a.exe", "b.exe", "--plan", "p.json"},
		{"run", "a.exe", "--plan", "--json"},
		{"run", "a.exe", "--plan", "p.json", "--out", "--json"},
		{"manifest"},
		{"manifest", "dir", "--date", "yesterday"},
	}
	for _, c := range cases {
		code, _, stderr := runCLI(c...)
		if code != 2 || !strings.HasPrefix(stderr, "error ") {
			t.Errorf("%v: code %d stderr %q", c, code, stderr)
		}
	}
	if code, out, _ := runCLI("help"); code != 0 || !strings.Contains(out, "smoke run <exe> --plan plan.json") {
		t.Errorf("help: %d %q", code, out)
	}
}

func TestRunWithoutPlanIsPlanMissing(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "pass")
	rec := filepath.Join(t.TempDir(), "rec.txt")
	t.Setenv("FAKE_RECORD_FILE", rec)
	_, exe := newBuild(t)
	code, _, stderr := runCLI("run", exe)
	if code != 2 || !strings.Contains(stderr, "plan-missing") {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	if _, err := os.Stat(rec); err == nil {
		t.Fatal("nothing may be launched")
	}
}

func TestRunWithoutExecutableIsNotMeasured(t *testing.T) {
	plan := writeFile(t, t.TempDir(), "plan.json", passPlan)
	out := filepath.Join(t.TempDir(), "out")
	code, stdout, _ := runCLI("run", "--plan="+plan, "--out", out)
	if code != 3 || !strings.Contains(stdout, "verdict: not_measured") {
		t.Fatalf("code %d stdout %q", code, stdout)
	}
	data, err := os.ReadFile(filepath.Join(out, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := bsr.ValidateToolReport(data); err != nil {
		t.Fatalf("report.json: %v", err)
	}
	blocker := writeFile(t, t.TempDir(), "file.txt", "x")
	code, _, stderr := runCLI("run", "--plan", plan, "--out", filepath.Join(blocker, "sub"))
	if code != 2 || !strings.Contains(stderr, "io-error") {
		t.Fatalf("unwritable report: %d %q", code, stderr)
	}
}

func TestRunCommandPassAndFail(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "pass")
	_, exe := newBuild(t)
	plan := writeFile(t, t.TempDir(), "plan.json", passPlan)
	out := filepath.Join(t.TempDir(), "out")
	code, stdout, _ := runCLI("run", exe, "--plan", plan, "--out", out)
	if code != 0 || !strings.Contains(stdout, "verdict: pass") || !strings.Contains(stdout, "report: report.json") {
		t.Fatalf("code %d stdout %q", code, stdout)
	}
	t.Setenv("FAKE_GAME_MODE", "no-menu")
	short := writeFile(t, t.TempDir(), "short.json", shortPlan)
	code, stdout, _ = runCLI("run", exe, "--plan", short, "--out", filepath.Join(t.TempDir(), "o2"))
	if code != 1 || !strings.Contains(stdout, "verdict: fail") {
		t.Fatalf("code %d stdout %q", code, stdout)
	}
}

func TestManifestCommand(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.txt", "x")
	code, stdout, stderr := runCLI("manifest", dir, "--version", "1.0.0", "--commit", "abc1234", "--engine", "unreal", "--platform", "windows", "--boot-marker", "SMOKE:menu_ready", "--boot-marker=SMOKE:match_started", "--date", "2024-05-01T10:00:00Z")
	if code != 0 || !strings.Contains(stderr, "manifest: 1 file(s)") {
		t.Fatalf("code %d stderr %q", code, stderr)
	}
	if err := bsr.ValidateBuildManifest([]byte(stdout)); err != nil {
		t.Fatalf("c7-build-manifest.v1: %v", err)
	}
	var m bsr.Manifest
	if err := json.Unmarshal([]byte(stdout), &m); err != nil || len(m.BootMarkers) != 2 || m.Date != "2024-05-01T10:00:00Z" {
		t.Fatalf("bad manifest %v %+v", err, m)
	}
	code, _, stderr = runCLI("manifest", t.TempDir(), "--version", "1", "--commit", "abc1234", "--engine", "unity", "--platform", "windows")
	if code != 3 || !strings.Contains(stderr, "empty-input") {
		t.Fatalf("empty build: %d %q", code, stderr)
	}
	code, _, _ = runCLI("manifest", dir, "--version", "1", "--commit", "zz", "--engine", "unity", "--platform", "windows")
	if code != 2 {
		t.Fatalf("bad commit: %d", code)
	}
	if bsr.Main([]string{"help"}, &bytes.Buffer{}, &bytes.Buffer{}) != 0 {
		t.Fatal("Main help")
	}
}

func execBin(t *testing.T, bin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errb bytes.Buffer
	cmd := exec.Command(bin, args...)
	cmd.Stdout = &out
	cmd.Stderr = &errb
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if !errors.As(err, &ee) {
			t.Fatalf("cannot run %s: %v", bin, err)
		}
		code = ee.ExitCode()
	}
	return code, out.String(), errb.String()
}

func TestCommandRunsAsSeparateProcess(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go toolchain not found")
	}
	bin := filepath.Join(t.TempDir(), "smoke")
	if runtime.GOOS == "windows" {
		bin += ".exe"
	}
	if out, err := exec.Command(goBin, "build", "-o", bin, "./cmd/smoke").CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, out)
	}
	code, _, stderr := execBin(t, bin, "run", "game.exe")
	if code != 2 || !strings.Contains(stderr, "plan-missing") {
		t.Fatalf("no plan: %d %q", code, stderr)
	}
	plan := writeFile(t, t.TempDir(), "plan.json", passPlan)
	code, stdout, _ := execBin(t, bin, "run", "--plan", plan, "--out", filepath.Join(t.TempDir(), "o"))
	if code != 3 || !strings.Contains(stdout, "not_measured") {
		t.Fatalf("no exe: %d %q", code, stdout)
	}
	dir := t.TempDir()
	writeFile(t, dir, "a.txt", "x")
	code, stdout, _ = execBin(t, bin, "manifest", dir, "--version", "1", "--commit", "abc1234", "--engine", "unity", "--platform", "windows")
	if code != 0 || bsr.ValidateBuildManifest([]byte(stdout)) != nil {
		t.Fatalf("manifest: %d %q", code, stdout)
	}
}
