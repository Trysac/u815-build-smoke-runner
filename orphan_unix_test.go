//go:build !windows

package buildsmokerunner_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

func processGone(pid int) bool {
	if b, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid)); err == nil {
		s := string(b)
		i := strings.LastIndex(s, ") ")
		return i >= 0 && len(s) > i+2 && s[i+2] == 'Z'
	}
	return syscall.Kill(pid, 0) != nil
}

func assertChildGone(t *testing.T, pidFile string) {
	t.Helper()
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the game did not start a child: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 60; i++ {
		if processGone(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("child process %d is still running", pid)
}

func TestNoOrphanProcess(t *testing.T) {
	t.Run("no-orphan-process passing", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "child.pid")
		t.Setenv("FAKE_CHILD_PID_FILE", pidFile)
		rep, _ := runMode(t, "pass", passPlan)
		if rep.Verdict != "pass" {
			t.Fatalf("verdict %s", rep.Verdict)
		}
		assertChildGone(t, pidFile)
	})
	t.Run("no-orphan-process failing", func(t *testing.T) {
		pidFile := filepath.Join(t.TempDir(), "child.pid")
		t.Setenv("FAKE_CHILD_PID_FILE", pidFile)
		plan := `{"engine":"unity","steps":[{"name":"menu_ready","marker":"SMOKE:menu_ready","timeout_ms":5000},{"name":"never","marker":"SMOKE:never","timeout_ms":300}]}`
		rep, _ := runMode(t, "pass", plan)
		if rep.Verdict != "fail" || finding(rep, "timeout") == nil {
			t.Fatalf("expected a timeout, got %+v", rep.Findings)
		}
		assertChildGone(t, pidFile)
	})
}

func TestDefaultScreenshotIsWindowsOnly(t *testing.T) {
	t.Setenv("FAKE_GAME_MODE", "pass")
	_, exe := newBuild(t)
	plan := writeFile(t, t.TempDir(), "plan.json", passPlan)
	d := testDeps()
	d.Screenshot = nil
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: plan, OutDir: t.TempDir()}, d)
	if err != nil {
		t.Fatal(err)
	}
	f := finding(rep, "screenshot-failed")
	if rep.Verdict != "fail" || f == nil || !strings.Contains(f.Message, "only implemented on Windows") {
		t.Fatalf("a missing screenshot must never pass: %s %+v", rep.Verdict, rep.Findings)
	}
}
