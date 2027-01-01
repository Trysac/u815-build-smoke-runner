//go:build windows

package buildsmokerunner

import (
	"context"
	"os"
	"os/exec"
	"strconv"
	"sync"
	"syscall"
	"unsafe"
)

func setProcAttr(_ *exec.Cmd) {}

var (
	kernel32      = syscall.NewLazyDLL("kernel32.dll")
	pCreateJob    = kernel32.NewProc("CreateJobObjectW")
	pSetInfoJob   = kernel32.NewProc("SetInformationJobObject")
	pAssignJob    = kernel32.NewProc("AssignProcessToJobObject")
	pTerminateJob = kernel32.NewProc("TerminateJobObject")
	jobs          sync.Map
)

type jobExtendedLimits struct {
	PerProcessUserTimeLimit int64
	PerJobUserTimeLimit     int64
	LimitFlags              uint32
	MinWorkingSet           uintptr
	MaxWorkingSet           uintptr
	ActiveProcessLimit      uint32
	Affinity                uintptr
	PriorityClass           uint32
	SchedulingClass         uint32
	IoInfo                  [6]uint64
	ProcessMemoryLimit      uintptr
	JobMemoryLimit          uintptr
	PeakProcessMemory       uintptr
	PeakJobMemory           uintptr
}

// attachJob puts the game in a job object that kills all its processes when closed.
func attachJob(cmd *exec.Cmd) {
	h, _, _ := pCreateJob.Call(0, 0)
	if h == 0 {
		return
	}
	var info jobExtendedLimits
	info.LimitFlags = 0x2000 // JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	r, _, _ := pSetInfoJob.Call(h, 9, uintptr(unsafe.Pointer(&info)), unsafe.Sizeof(info))
	if r == 0 {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return
	}
	ph, err := syscall.OpenProcess(0x1F0FFF, false, uint32(cmd.Process.Pid))
	if err != nil {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return
	}
	defer syscall.CloseHandle(ph)
	if r, _, _ := pAssignJob.Call(h, uintptr(ph)); r == 0 {
		_ = syscall.CloseHandle(syscall.Handle(h))
		return
	}
	jobs.Store(cmd.Process.Pid, h)
}

// killTree terminates the job object of the game, then falls back to taskkill /T.
func killTree(cmd *exec.Cmd) {
	if cmd.Process == nil {
		return
	}
	if h, ok := jobs.LoadAndDelete(cmd.Process.Pid); ok {
		_, _, _ = pTerminateJob.Call(h.(uintptr), 1)
		_ = syscall.CloseHandle(syscall.Handle(h.(uintptr)))
	}
	_ = exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
	_ = cmd.Process.Kill()
}

const screenshotScript = `Add-Type -AssemblyName System.Windows.Forms,System.Drawing; ` +
	`$b=[System.Windows.Forms.SystemInformation]::VirtualScreen; ` +
	`$bmp=New-Object System.Drawing.Bitmap $b.Width,$b.Height; ` +
	`$g=[System.Drawing.Graphics]::FromImage($bmp); ` +
	`$g.CopyFromScreen($b.Location,[System.Drawing.Point]::Empty,$b.Size); ` +
	`$bmp.Save($env:SMOKE_SHOT,[System.Drawing.Imaging.ImageFormat]::Png)`

// defaultScreenshot captures the virtual screen to a PNG through PowerShell.
func defaultScreenshot(ctx context.Context, path string) error {
	cmd := exec.CommandContext(ctx, "powershell", "-NoProfile", "-NonInteractive", "-Command", screenshotScript)
	cmd.Env = append(os.Environ(), "SMOKE_SHOT="+path)
	if err := cmd.Run(); err != nil {
		return newErr(CodeScreenshot, "PowerShell screen capture failed")
	}
	return nil
}
