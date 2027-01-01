//go:build windows

package buildsmokerunner_test

import (
	"context"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"unsafe"

	bsr "github.com/Trysac/u815-build-smoke-runner"
)

const fakeWindowWidth, fakeWindowHeight = 320, 200

// The fake game opens a real captioned window, off screen and without taking the focus, and serves its messages.
func init() {
	fakeWindow = func(ready func()) {
		runtime.LockOSThread()
		user := syscall.NewLazyDLL("user32.dll")
		class, _ := syscall.UTF16PtrFromString("STATIC")
		title, _ := syscall.UTF16PtrFromString("fake game")
		const captionedVisible, noActivateTool = 0x90C80000, 0x08000080
		off := -4000
		_, _, _ = user.NewProc("CreateWindowExW").Call(noActivateTool, uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(title)),
			captionedVisible, uintptr(off), uintptr(off), fakeWindowWidth, fakeWindowHeight, 0, 0, 0, 0)
		ready()
		var msg [12]uintptr
		for {
			r, _, _ := user.NewProc("GetMessageW").Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
			if int32(r) <= 0 {
				return
			}
			_, _, _ = user.NewProc("DispatchMessageW").Call(uintptr(unsafe.Pointer(&msg)))
		}
	}
}

func runWithRealCapture(t *testing.T, mode string) (*bsr.Report, string) {
	t.Helper()
	t.Setenv("FAKE_GAME_MODE", mode)
	_, exe := newBuild(t)
	out := filepath.Join(t.TempDir(), "out")
	d := testDeps()
	d.Screenshot = nil
	plan := writeFile(t, t.TempDir(), "plan.json", passPlan)
	rep, err := bsr.RunSmoke(context.Background(), bsr.Options{Exe: exe, PlanPath: plan, OutDir: out}, d)
	if err != nil {
		t.Fatal(err)
	}
	return rep, filepath.Join(out, "screenshot.png")
}

func TestScreenshotHoldsOnlyTheGameWindow(t *testing.T) {
	rep, shot := runWithRealCapture(t, "window")
	if rep.Verdict != "pass" {
		t.Fatalf("verdict %s %+v", rep.Verdict, rep.Findings)
	}
	f, err := os.Open(shot)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	// Display scaling multiplies both sides by the same factor, so the shape identifies the window.
	b := img.Bounds()
	if b.Dx() < fakeWindowWidth || b.Dx()*fakeWindowHeight-b.Dy()*fakeWindowWidth > 2*fakeWindowWidth ||
		b.Dy()*fakeWindowWidth-b.Dx()*fakeWindowHeight > 2*fakeWindowWidth || b.Dx() > 4*fakeWindowWidth {
		t.Fatalf("the image is not the game window: %v", b)
	}
}

func TestGameWithoutWindowNeverCapturesTheDesktop(t *testing.T) {
	rep, shot := runWithRealCapture(t, "pass")
	f := finding(rep, "screenshot-failed")
	if rep.Verdict != "fail" || f == nil || !strings.Contains(f.Message, "no window") {
		t.Fatalf("expected screenshot-failed, got %s %+v", rep.Verdict, rep.Findings)
	}
	if _, err := os.Stat(shot); !os.IsNotExist(err) {
		t.Fatalf("no image may be written without a game window: %v", err)
	}
}
