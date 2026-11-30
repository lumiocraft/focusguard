//go:build windows

// Package winfocus is the Windows side of lumio-focusguard: a foreground
// window hook, window and process lookups, and handing focus back.
package winfocus

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/lumiocraft/lumio-focusguard/internal/focus"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pSetWinEventHook   = user32.NewProc("SetWinEventHook")
	pUnhookWinEvent    = user32.NewProc("UnhookWinEvent")
	pGetMessage        = user32.NewProc("GetMessageW")
	pPeekMessage       = user32.NewProc("PeekMessageW")
	pDispatchMessage   = user32.NewProc("DispatchMessageW")
	pGetForeground     = user32.NewProc("GetForegroundWindow")
	pGetWindowText     = user32.NewProc("GetWindowTextW")
	pGetClassName      = user32.NewProc("GetClassNameW")
	pGetWindowThreadPr = user32.NewProc("GetWindowThreadProcessId")
	pGetLastInput      = user32.NewProc("GetLastInputInfo")
	pSetForeground     = user32.NewProc("SetForegroundWindow")
	pIsWindow          = user32.NewProc("IsWindow")
	pShowWindow        = user32.NewProc("ShowWindow")
	pIsIconic          = user32.NewProc("IsIconic")
	pKeybd             = user32.NewProc("keybd_event")
	pPostThreadMessage = user32.NewProc("PostThreadMessageW")
	pGetTick           = kernel32.NewProc("GetTickCount64")
	pOpenProcess       = kernel32.NewProc("OpenProcess")
	pCloseHandle       = kernel32.NewProc("CloseHandle")
	pQueryImage        = kernel32.NewProc("QueryFullProcessImageNameW")
	pThreadID          = kernel32.NewProc("GetCurrentThreadId")
)

const (
	eventForeground  = 0x0003
	outOfContext     = 0x0000
	skipOwnProcess   = 0x0002
	pmRemove         = 1
	wmQuit           = 0x0012
	processQueryLimt = 0x1000
	swRestore        = 9
)

type lastInput struct {
	Size uint32
	Time uint32
}

type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	PtX     int32
	PtY     int32
}

// IdleMs is how long ago the last keyboard or mouse input was.
func IdleMs() int {
	li := lastInput{Size: uint32(unsafe.Sizeof(lastInput{}))}
	r, _, _ := pGetLastInput.Call(uintptr(unsafe.Pointer(&li)))
	if r == 0 {
		return 0
	}
	t, _, _ := pGetTick.Call()
	d := int(uint32(t) - li.Time)
	if d < 0 {
		d = 0
	}
	return d
}

func text(f *syscall.LazyProc, h uintptr) string {
	buf := make([]uint16, 512)
	n, _, _ := f.Call(h, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:n])
}

func procName(pid uint32) string {
	h, _, _ := pOpenProcess.Call(processQueryLimt, 0, uintptr(pid))
	if h == 0 {
		return "pid" + fmt.Sprint(pid)
	}
	defer pCloseHandle.Call(h)
	buf := make([]uint16, 1024)
	n := uint32(len(buf))
	r, _, _ := pQueryImage.Call(h, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&n)))
	if r == 0 {
		return "pid" + fmt.Sprint(pid)
	}
	return filepath.Base(syscall.UTF16ToString(buf[:n]))
}

// Info describes a window handle.
func Info(h uintptr) focus.WinInfo {
	if h == 0 {
		return focus.WinInfo{}
	}
	var pid uint32
	pGetWindowThreadPr.Call(h, uintptr(unsafe.Pointer(&pid)))
	if pid == 0 {
		return focus.WinInfo{}
	}
	return focus.WinInfo{HWND: uint64(h), PID: int(pid), Proc: procName(pid), Title: text(pGetWindowText, h), Class: text(pGetClassName, h)}
}

// Sink hands focus back to a window.
type Sink struct{}

// Restore brings a window to the front again.
func (Sink) Restore(w focus.WinInfo) bool {
	h := uintptr(w.HWND)
	if r, _, _ := pIsWindow.Call(h); r == 0 {
		return false
	}
	if r, _, _ := pIsIconic.Call(h); r != 0 {
		pShowWindow.Call(h, swRestore)
	}
	// Windows only lets the program that owns the foreground change it.
	// A harmless Alt key tap lifts that limit for this one call.
	pKeybd.Call(0x12, 0, 0, 0)
	r, _, _ := pSetForeground.Call(h)
	pKeybd.Call(0x12, 0, 2, 0)
	return r != 0
}

var cb func(hwnd uintptr)

func hookProc(hook, event, hwnd, idObj, idChild, thread, ms uintptr) uintptr {
	if cb != nil {
		cb(hwnd)
	}
	return 0
}

// Watch reports every foreground change until stop is closed.
func Watch(fn func(w focus.WinInfo, idleMs int), stop <-chan struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cb = func(h uintptr) { fn(Info(h), IdleMs()) }
	hk, _, _ := pSetWinEventHook.Call(eventForeground, eventForeground, 0, syscall.NewCallback(hookProc), 0, 0, outOfContext|skipOwnProcess)
	if hk == 0 {
		fmt.Fprintln(os.Stderr, "lumio-focusguard: could not install the focus hook")
		return
	}
	defer pUnhookWinEvent.Call(hk)
	fn(Info(fg()), IdleMs()) // the window you start in
	var m msg
	for {
		select {
		case <-stop:
			return
		default:
		}
		r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
		if r == 0 {
			time.Sleep(15 * time.Millisecond)
			continue
		}
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func fg() uintptr { h, _, _ := pGetForeground.Call(); return h }

// Selftest checks the hook and the lookups on this machine.
func Selftest() int {
	fail := 0
	check := func(name string, ok bool, detail string) {
		s := "ok  "
		if !ok {
			s, fail = "FAIL", fail+1
		}
		fmt.Printf("%s %s %s\n", s, name, detail)
	}
	t0, _, _ := pGetTick.Call()
	check("tick count", t0 > 0, "")
	idle := IdleMs()
	check("idle time", idle >= 0, fmt.Sprintf("(%d ms)", idle))
	self := Info(0)
	check("empty handle is invalid", !self.Valid(), "")
	check("own process name", strings.EqualFold(procName(uint32(os.Getpid())), filepath.Base(os.Args[0])), procName(uint32(os.Getpid())))
	got := make(chan struct{}, 8)
	stop := make(chan struct{})
	ready := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		cb = func(uintptr) {
			select {
			case got <- struct{}{}:
			default:
			}
		}
		hk, _, _ := pSetWinEventHook.Call(eventForeground, eventForeground, 0, syscall.NewCallback(hookProc), 0, 0, outOfContext)
		if hk == 0 {
			close(ready)
			return
		}
		defer pUnhookWinEvent.Call(hk)
		got <- struct{}{} // marker: hook installed
		close(ready)
		var m msg
		for {
			select {
			case <-stop:
				return
			default:
			}
			if r, _, _ := pPeekMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove); r == 0 {
				time.Sleep(15 * time.Millisecond)
				continue
			}
			pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
		}
	}()
	<-ready
	select {
	case <-got:
		check("SetWinEventHook installs", true, "")
	default:
		check("SetWinEventHook installs", false, "")
	}
	time.Sleep(300 * time.Millisecond)
	close(stop)
	h := fg()
	if h != 0 {
		w := Info(h)
		fmt.Printf("info foreground window: %s %q class %s\n", w.Proc, w.Title, w.Class)
	} else {
		fmt.Println("info no foreground window on this session (normal on a build server)")
	}
	if fail > 0 {
		return 1
	}
	fmt.Println("selftest passed")
	return 0
}
