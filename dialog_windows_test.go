//go:build windows

package buildsmokerunner_test

import (
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
	"unsafe"
)

const alivePlan = `{"engine":"unity","steps":[],"alive_ms":1500}`

// The fake game opens a real window of the standard dialog class, off screen and without taking the focus.
func init() {
	fakeDialog = func() {
		runtime.LockOSThread()
		class, _ := syscall.UTF16PtrFromString("#32770")
		const visiblePopup, noActivateTool = 0x90000000, 0x08000080
		off := -4000
		create := syscall.NewLazyDLL("user32.dll").NewProc("CreateWindowExW")
		_, _, _ = create.Call(noActivateTool, uintptr(unsafe.Pointer(class)), 0, visiblePopup, uintptr(off), uintptr(off), 20, 20, 0, 0, 0, 0)
	}
}

func TestSilentDialogIsFoundWithoutLogLines(t *testing.T) {
	plan := strings.ReplaceAll(shortPlan, `"timeout_ms":400`, `"timeout_ms":1500`)
	rep, _ := runMode(t, "silent-dialog", plan)
	f := finding(rep, "process-still-alive")
	if rep.Verdict != "fail" || f == nil || !strings.Contains(f.Message, "dialog") {
		t.Fatalf("expected process-still-alive for the dialog, got %s %+v", rep.Verdict, rep.Findings)
	}
}

func TestSilentDialogFailsAPlanWithoutMarkers(t *testing.T) {
	rep, _ := runMode(t, "silent-dialog", alivePlan)
	if rep.Verdict != "fail" || finding(rep, "process-still-alive") == nil {
		t.Fatalf("a dialog must not pass as an open game: %s %+v", rep.Verdict, rep.Findings)
	}
	rep, _ = runMode(t, "silent", alivePlan)
	if rep.Verdict != "pass" {
		t.Fatalf("a game without a dialog passes: %s %+v", rep.Verdict, rep.Findings)
	}
}

func TestNoOrphanProcessOnWindows(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv("FAKE_CHILD_PID_FILE", pidFile)
	rep, _ := runMode(t, "pass", passPlan)
	if rep.Verdict != "pass" {
		t.Fatalf("verdict %s %+v", rep.Verdict, rep.Findings)
	}
	b, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the game did not start a child: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		t.Fatal(err)
	}
	const synchronize, stillWaiting = 0x00100000, 0x102
	for i := 0; i < 60; i++ {
		h, err := syscall.OpenProcess(synchronize, false, uint32(pid))
		if err != nil {
			return
		}
		r, _ := syscall.WaitForSingleObject(h, 50)
		_ = syscall.CloseHandle(h)
		if r != stillWaiting {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("child process %d is still running", pid)
}
