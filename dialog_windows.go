//go:build windows

package buildsmokerunner

import (
	"os/exec"
	"syscall"
	"unsafe"
)

var (
	user32            = syscall.NewLazyDLL("user32.dll")
	pFindWindowEx     = user32.NewProc("FindWindowExW")
	pWindowThreadProc = user32.NewProc("GetWindowThreadProcessId")
	pIsWindowVisible  = user32.NewProc("IsWindowVisible")
	pQueryJob         = kernel32.NewProc("QueryInformationJobObject")
)

const (
	// dialogClass is the window class Windows gives to every standard dialog and message box.
	dialogClass = "#32770"
	maxJobPIDs  = 1024
	maxWindows  = 4096
)

type jobProcessList struct {
	Assigned uint32
	InList   uint32
	PIDs     [maxJobPIDs]uintptr
}

// treePIDs lists the processes of the game: its job object, or only the main process without one.
func treePIDs(pid int) map[uint32]bool {
	pids := map[uint32]bool{uint32(pid): true}
	h, ok := jobs.Load(pid)
	if !ok {
		return pids
	}
	var list jobProcessList
	const basicProcessIDList = 3
	r, _, _ := pQueryJob.Call(h.(uintptr), basicProcessIDList, uintptr(unsafe.Pointer(&list)), unsafe.Sizeof(list), 0)
	if r == 0 {
		return pids
	}
	for i := 0; i < int(list.InList) && i < maxJobPIDs; i++ {
		pids[uint32(list.PIDs[i])] = true
	}
	return pids
}

// eachVisibleWindow calls visit for the visible top-level windows of the game, of one class or of any
// class when class is nil, until visit returns false.
func eachVisibleWindow(pid int, class *uint16, visit func(w uintptr) bool) {
	pids := treePIDs(pid)
	var w uintptr
	for i := 0; i < maxWindows; i++ {
		w, _, _ = pFindWindowEx.Call(0, w, uintptr(unsafe.Pointer(class)), 0)
		if w == 0 {
			return
		}
		var owner uint32
		_, _, _ = pWindowThreadProc.Call(w, uintptr(unsafe.Pointer(&owner)))
		if visible, _, _ := pIsWindowVisible.Call(w); visible != 0 && pids[owner] && !visit(w) {
			return
		}
	}
}

// dialogOpen reports whether a process of the game shows a standard Windows dialog.
func dialogOpen(cmd *exec.Cmd) bool {
	class, err := syscall.UTF16PtrFromString(dialogClass)
	if err != nil || cmd.Process == nil {
		return false
	}
	found := false
	eachVisibleWindow(cmd.Process.Pid, class, func(uintptr) bool {
		found = true
		return false
	})
	return found
}
