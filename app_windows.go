package main

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const appName = "SimHub Game Switcher"

var (
	kernel           = syscall.NewLazyDLL("kernel32.dll")
	user             = syscall.NewLazyDLL("user32.dll")
	shell            = syscall.NewLazyDLL("shell32.dll")
	sessionForPID    = kernel.NewProc("ProcessIdToSessionId")
	queryPath        = kernel.NewProc("QueryFullProcessImageNameW")
	createMutex      = kernel.NewProc("CreateMutexW")
	module           = kernel.NewProc("GetModuleHandleW")
	notify           = shell.NewProc("Shell_NotifyIconW")
	wproc            = syscall.NewCallback(windowProc)
	registerClass    = user.NewProc("RegisterClassExW")
	registerMessage  = user.NewProc("RegisterWindowMessageW")
	createWindow     = user.NewProc("CreateWindowExW")
	defWindow        = user.NewProc("DefWindowProcW")
	destroyWindow    = user.NewProc("DestroyWindow")
	quitMessage      = user.NewProc("PostQuitMessage")
	getMessage       = user.NewProc("GetMessageW")
	translateMessage = user.NewProc("TranslateMessage")
	dispatchMessage  = user.NewProc("DispatchMessageW")
	messageBox       = user.NewProc("MessageBoxW")
	loadIcon         = user.NewProc("LoadIconW")
	createMenu       = user.NewProc("CreatePopupMenu")
	destroyMenu      = user.NewProc("DestroyMenu")
	appendMenu       = user.NewProc("AppendMenuW")
	getCursor        = user.NewProc("GetCursorPos")
	foreground       = user.NewProc("SetForegroundWindow")
	trackMenu        = user.NewProc("TrackPopupMenu")
	postMessage      = user.NewProc("PostMessageW")
)

type point struct{ X, Y int32 }
type message struct {
	HWND    uintptr
	ID      uint32
	W, L    uintptr
	Time    uint32
	Point   point
	Private uint32
}
type windowClass struct {
	Size, Style                        uint32
	Proc                               uintptr
	ClassExtra, WindowExtra            int32
	Instance, Icon, Cursor, Background uintptr
	Menu, Name                         *uint16
	SmallIcon                          uintptr
}
type notifyIcon struct {
	Size                uint32
	HWND                uintptr
	ID, Flags, Callback uint32
	Icon                uintptr
	Tip                 [128]uint16
	State, StateMask    uint32
	Info                [256]uint16
	Version             uint32
	InfoTitle           [64]uint16
	InfoFlags           uint32
	GUID                [16]byte
	BalloonIcon         uintptr
}

const trayMsg = 0x8001

var taskbarCreated uintptr
var iconData notifyIcon
var manual = make(chan gameID, 1)

const requestStart gameID = 255

var statusMu sync.Mutex
var current, last string

func update(now, event string) {
	statusMu.Lock()
	current = now
	if event != "" {
		last = event
	}
	statusMu.Unlock()
}
func statusText() string {
	statusMu.Lock()
	defer statusMu.Unlock()
	s := current
	if last != "" {
		s += "\n\nLast command: " + last
	}
	return s + "\n\nSimHub controls the native dashboard window and monitor."
}

func u(s string) *uint16 { p, _ := syscall.UTF16PtrFromString(s); return p }
func box(hwnd uintptr, s string, flags uintptr) {
	messageBox.Call(hwnd, uintptr(unsafe.Pointer(u(s))), uintptr(unsafe.Pointer(u(appName))), flags)
}
func addTray() bool { r, _, _ := notify.Call(0, uintptr(unsafe.Pointer(&iconData))); return r != 0 }

func windowProc(hwnd, msg, w, l uintptr) uintptr {
	switch {
	case msg == taskbarCreated && taskbarCreated != 0:
		addTray()
		return 0
	case msg == trayMsg:
		switch l {
		case 0x0205: // WM_RBUTTONUP
			m, _, _ := createMenu.Call()
			if m == 0 {
				return 0
			}
			defer destroyMenu.Call(m)
			add := func(id uintptr, label string) { appendMenu.Call(m, 0, id, uintptr(unsafe.Pointer(u(label)))) }
			add(1, "Status (v1.1)")
			add(6, "Start SimHub now")
			appendMenu.Call(m, 0x800, 0, 0)
			add(2, "Test switch: Assetto Corsa")
			add(3, "Test switch: Assetto Corsa EVO")
			add(4, "Test switch: Automobilista 2")
			appendMenu.Call(m, 0x800, 0, 0)
			add(5, "Exit")
			var p point
			getCursor.Call(uintptr(unsafe.Pointer(&p)))
			foreground.Call(hwnd)
			chosen, _, _ := trackMenu.Call(m, 0x102, uintptr(p.X), uintptr(p.Y), 0, hwnd, 0)
			postMessage.Call(hwnd, 0, 0, 0)
			switch chosen {
			case 1:
				box(hwnd, statusText(), 0x40)
			case 2, 3, 4:
				select {
				case manual <- gameID(chosen - 1):
				default:
				}
			case 6:
				select {
				case manual <- requestStart:
				default:
				}
			case 5:
				destroyWindow.Call(hwnd)
			}
		case 0x0203: // WM_LBUTTONDBLCLK
			box(hwnd, statusText(), 0x40)
		}
		return 0
	case msg == 2: // WM_DESTROY
		notify.Call(2, uintptr(unsafe.Pointer(&iconData)))
		quitMessage.Call(0)
		return 0
	}
	r, _, _ := defWindow.Call(hwnd, msg, w, l)
	return r
}

func pidSession(pid uint32) (uint32, bool) {
	var id uint32
	r, _, _ := sessionForPID.Call(uintptr(pid), uintptr(unsafe.Pointer(&id)))
	return id, r != 0
}

func scan(session, previousHub uint32) (gameSet, uint32, error) {
	snap, err := syscall.CreateToolhelp32Snapshot(2, 0)
	if err != nil {
		return 0, 0, err
	}
	defer syscall.CloseHandle(snap)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	var found gameSet
	var hub uint32
	for err = syscall.Process32First(snap, &p); err == nil; err = syscall.Process32Next(snap, &p) {
		n := syscall.UTF16ToString(p.ExeFile[:])
		g := identify(n)
		isHub := strings.EqualFold(n, "SimHubWPF.exe")
		if !isHub && g == none {
			continue
		}
		id, ok := pidSession(p.ProcessID)
		if !ok || id != session {
			continue
		}
		if isHub {
			// The existing SimHub is normally the only matching process.
			// Keep the already-tracked instance when CLI processes appear.
			if hub == 0 || p.ProcessID == previousHub {
				hub = p.ProcessID
			}
		} else {
			found |= 1 << g
		}
	}
	if err != syscall.ERROR_NO_MORE_FILES {
		return 0, 0, err
	}
	return found, hub, nil
}

func hubPath(pid uint32) (string, error) {
	h, err := syscall.OpenProcess(0x1000, false, pid)
	if err != nil {
		return "", err
	}
	defer syscall.CloseHandle(h)
	buf := make([]uint16, 32768)
	size := uint32(len(buf))
	r, _, e := queryPath.Call(uintptr(h), 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	if r == 0 {
		return "", e
	}
	name := syscall.UTF16ToString(buf[:size])
	if !strings.EqualFold(filepath.Base(name), "SimHubWPF.exe") {
		return "", errors.New("SimHub closed before the switch")
	}
	return name, nil
}

func dispatch(pid uint32, g gameID) error {
	path, err := hubPath(pid)
	if err != nil {
		return fmt.Errorf("can't read the running SimHub path: %w", err)
	}
	cmd := exec.Command(path, switchArgs(g)...)
	cmd.Dir = filepath.Dir(path)
	if err = cmd.Start(); err != nil {
		return err
	}
	exited := make(chan error, 1)
	go func() { exited <- cmd.Wait() }()
	select {
	case err = <-exited:
		return err
	case <-time.After(400 * time.Millisecond):
		return nil
	}
}

func watcher(session uint32) {
	ticker := time.NewTicker(750 * time.Millisecond)
	defer ticker.Stop()
	var s selector
	var gate startGate
	var startExit <-chan error
	var sampledHub uint32
	var failedAt time.Time
	var failedGame gameID
	for {
		var test gameID
		select {
		case <-ticker.C:
		case test = <-manual:
		case err := <-startExit:
			startExit = nil
			if gate.warming(time.Now()) {
				if err != nil {
					update("SimHub exited while starting.", "Start failed: "+err.Error())
				}
				gate.launched = time.Time{}
			}
			continue
		}
		running, hub, err := scan(session, s.hubPID)
		if err != nil {
			update("Could not read the Windows process list: "+err.Error(), "")
			continue
		}

		now := time.Now()
		if hub != sampledHub {
			sampledHub = hub
			if hub != 0 {
				rememberRunningSimHub(hub)
			}
		}
		pending := s.next(running, hub)
		startRequested := test == requestStart
		if gate.shouldStart(now, running, hub, startRequested) {
			path, err := findSimHub()
			if err == nil {
				startExit, err = launchSimHub(path)
			}
			if err != nil {
				update("Waiting for SimHub.", "Start failed: "+err.Error())
			} else {
				gate.launched = now
				update("Starting SimHub…", "Opened SimHub.")
			}
			continue
		}
		if startRequested {
			if hub != 0 {
				update("SimHub is already running.", "")
			} else {
				update("Waiting for SimHub to start.", "")
			}
			continue
		}

		base := "Ready. Waiting for a supported game."
		if hub == 0 {
			if gate.starting(now) {
				base = "Starting SimHub…"
			} else {
				base = "Waiting for SimHub. Open it or use Start SimHub now."
			}
		} else if s.desired != none {
			base = "Detected: " + games[s.desired].label + "."
		} else if running != 0 {
			base = "Multiple games detected. Leave one open to select it."
		}
		if hub != 0 && gate.warming(now) {
			message := ""
			if test != none {
				message = "Test not sent: try again when SimHub finishes starting."
			}
			update("SimHub is starting. Waiting before switching games…", message)
			continue
		}
		if test != none {
			if hub == 0 {
				update(base, "Test not sent: start SimHub first.")
				continue
			}
			if running != 0 {
				update(base, "Test not sent: close the running games first.")
				continue
			}
			if err := dispatch(hub, test); err != nil {
				update(base, "Test failed: "+err.Error())
				continue
			}
			update(base, "Test sent for "+games[test].label+". Check the game name in SimHub.")
			continue
		}
		if pending == none || (pending == failedGame && time.Since(failedAt) < 5*time.Second) {
			update(base, "")
			continue
		}
		if err := dispatch(hub, pending); err != nil {
			failedAt, failedGame = time.Now(), pending
			update(base, "Could not send "+games[pending].label+": "+err.Error())
			continue
		}
		failedGame = none
		s.sent = pending
		update(base, "Sent "+games[pending].label+". Check SimHub for confirmation.")
	}
}

func main() {
	runtime.LockOSThread()
	handle, _, err := createMutex.Call(0, 0, uintptr(unsafe.Pointer(u("Local\\SimHubGameSwitcher.90ef5b12"))))
	if handle == 0 {
		box(0, "Windows could not start the helper.", 0x10)
		return
	}
	defer syscall.CloseHandle(syscall.Handle(handle))
	if err == syscall.ERROR_ALREADY_EXISTS {
		box(0, "Already running. Look in the system tray, including under ^.", 0x40)
		return
	}
	session, ok := pidSession(uint32(syscall.Getpid()))
	if !ok {
		box(0, "Could not identify the Windows session.", 0x10)
		return
	}
	instance, _, _ := module.Call(0)
	// Resource 1 is embedded in the executable by the Windows build.
	icon, _, _ := loadIcon.Call(instance, 1)
	if icon == 0 {
		icon, _, _ = loadIcon.Call(0, 32512)
	}
	cls := windowClass{Proc: wproc, Instance: instance, Icon: icon, SmallIcon: icon, Name: u("SimHubGameSwitcherWindow")}
	cls.Size = uint32(unsafe.Sizeof(cls))
	if r, _, _ := registerClass.Call(uintptr(unsafe.Pointer(&cls))); r == 0 {
		box(0, "Could not register the tray window.", 0x10)
		return
	}
	hwnd, _, _ := createWindow.Call(0, uintptr(unsafe.Pointer(cls.Name)), uintptr(unsafe.Pointer(u(appName))), 0, 0, 0, 0, 0, 0, 0, instance, 0)
	if hwnd == 0 {
		box(0, "Could not create the tray window.", 0x10)
		return
	}
	taskbarCreated, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(u("TaskbarCreated"))))
	iconData = notifyIcon{HWND: hwnd, ID: 1, Flags: 7, Callback: trayMsg, Icon: icon}
	iconData.Size = uint32(unsafe.Sizeof(iconData))
	tip, _ := syscall.UTF16FromString(appName)
	copy(iconData.Tip[:], tip)
	for attempts := 0; !addTray(); attempts++ {
		if attempts >= 19 {
			box(0, "Could not add the tray icon. Try again after the Windows desktop is ready.", 0x10)
			return
		}
		time.Sleep(500 * time.Millisecond)
	}
	update("Starting…", "")
	go watcher(session)
	var m message
	for {
		r, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&m)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}
