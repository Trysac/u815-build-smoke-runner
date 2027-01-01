//go:build windows

package buildsmokerunner

import (
	"context"
	"image"
	"image/png"
	"os"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

var (
	gdi32              = syscall.NewLazyDLL("gdi32.dll")
	pGetWindowRect     = user32.NewProc("GetWindowRect")
	pPrintWindow       = user32.NewProc("PrintWindow")
	pGetDC             = user32.NewProc("GetDC")
	pReleaseDC         = user32.NewProc("ReleaseDC")
	pSetThreadDPI      = user32.NewProc("SetThreadDpiAwarenessContext")
	pCreateCompatDC    = gdi32.NewProc("CreateCompatibleDC")
	pDeleteDC          = gdi32.NewProc("DeleteDC")
	pCreateDIBSection  = gdi32.NewProc("CreateDIBSection")
	pSelectObject      = gdi32.NewProc("SelectObject")
	pDeleteObject      = gdi32.NewProc("DeleteObject")
	errNoWindow        = newErr(CodeScreenshot, "the game shows no window to capture")
	errBlankWindow     = newErr(CodeScreenshot, "the captured game window is a single flat colour")
	errCaptureFailed   = newErr(CodeScreenshot, "Windows could not draw the game window")
	errCaptureTimedOut = newErr(CodeScreenshot, "the game window did not answer the capture in time")
)

const (
	captureTries   = 15
	capturePause   = 200 * time.Millisecond
	captureTimeout = 10 * time.Second
	maxWindowSide  = 16384
)

type winRect struct{ Left, Top, Right, Bottom int32 }

func (r winRect) size() (int, int) { return int(r.Right - r.Left), int(r.Bottom - r.Top) }

type bitmapInfo struct {
	Size          uint32
	Width, Height int32
	Planes, Bits  uint16
	Compression   uint32
	ImageSize     uint32
	XPels, YPels  int32
	Used, Needed  uint32
	_             [4]byte
}

// defaultScreenshot saves the largest visible window of the game as a PNG. It never captures the
// desktop: other windows may hold private content, so without a game window it fails.
func defaultScreenshot(ctx context.Context, pid int, path string) error {
	ctx, cancel := context.WithTimeout(ctx, captureTimeout)
	defer cancel()
	type result struct {
		img *image.RGBA
		err error
	}
	// PrintWindow waits for the game, so a frozen game must not block the tool.
	done := make(chan result, 1)
	go func() {
		img, err := captureWithRetries(ctx, pid)
		done <- result{img, err}
	}()
	select {
	case <-ctx.Done():
		return errCaptureTimedOut
	case r := <-done:
		if r.err != nil {
			return r.err
		}
		return savePNG(r.img, path)
	}
}

func captureWithRetries(ctx context.Context, pid int) (*image.RGBA, error) {
	// The thread is not unlocked, so its DPI setting ends with the goroutine.
	runtime.LockOSThread()
	if pSetThreadDPI.Find() == nil {
		const perMonitorV2 = ^uintptr(3)
		_, _, _ = pSetThreadDPI.Call(perMonitorV2)
	}
	var err error
	for i := 0; i < captureTries && ctx.Err() == nil; i++ {
		var img *image.RGBA
		if img, err = captureGameWindow(pid); err == nil {
			return img, nil
		}
		time.Sleep(capturePause)
	}
	return nil, err
}

func captureGameWindow(pid int) (*image.RGBA, error) {
	w, rect := largestWindow(pid)
	if w == 0 {
		return nil, errNoWindow
	}
	img, err := drawWindow(w, rect)
	if err != nil {
		return nil, err
	}
	if flat(img) {
		return nil, errBlankWindow
	}
	return img, nil
}

// largestWindow finds the biggest visible top-level window that belongs to a process of the game.
func largestWindow(pid int) (uintptr, winRect) {
	var best uintptr
	var bestRect winRect
	area := 0
	eachVisibleWindow(pid, nil, func(w uintptr) bool {
		var r winRect
		ok, _, _ := pGetWindowRect.Call(w, uintptr(unsafe.Pointer(&r)))
		width, height := r.size()
		if ok == 0 || width <= 0 || height <= 0 || width > maxWindowSide || height > maxWindowSide {
			return true
		}
		if width*height > area {
			best, bestRect, area = w, r, width*height
		}
		return true
	})
	return best, bestRect
}

func drawWindow(w uintptr, rect winRect) (*image.RGBA, error) {
	width, height := rect.size()
	screen, _, _ := pGetDC.Call(0)
	if screen == 0 {
		return nil, errCaptureFailed
	}
	defer func() { _, _, _ = pReleaseDC.Call(0, screen) }()
	dc, _, _ := pCreateCompatDC.Call(screen)
	if dc == 0 {
		return nil, errCaptureFailed
	}
	defer func() { _, _, _ = pDeleteDC.Call(dc) }()
	// A negative height stores the rows from top to bottom.
	info := bitmapInfo{Size: 40, Width: int32(width), Height: -int32(height), Planes: 1, Bits: 32}
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return nil, errCaptureFailed
	}
	defer func() { _, _, _ = pDeleteObject.Call(bmp) }()
	old, _, _ := pSelectObject.Call(dc, bmp)
	const renderFullContent = 2
	ok, _, _ := pPrintWindow.Call(w, dc, renderFullContent)
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	bgra := unsafe.Slice((*byte)(bits), len(img.Pix))
	for i := 0; i < len(bgra); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = bgra[i+2], bgra[i+1], bgra[i], 0xff
	}
	_, _, _ = pSelectObject.Call(dc, old)
	if ok == 0 {
		return nil, errCaptureFailed
	}
	return img, nil
}

func flat(img *image.RGBA) bool {
	for i := 4; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[0] || img.Pix[i+1] != img.Pix[1] || img.Pix[i+2] != img.Pix[2] {
			return false
		}
	}
	return true
}

func savePNG(img image.Image, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}
