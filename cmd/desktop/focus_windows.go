package main

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmSetFocus = 0x0007
	// wmGiveFocus is private to this window, in the WM_APP range.
	wmGiveFocus = 0x8000 + 0x51
)

// gwlpWndProc is GWLP_WNDPROC, -4.
const gwlpWndProc = ^uintptr(3)

var (
	user32           = windows.NewLazySystemDLL("user32.dll")
	callWindowProc   = user32.NewProc("CallWindowProcW")
	getFocus         = user32.NewProc("GetFocus")
	getWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	isIconic         = user32.NewProc("IsIconic")
	isWindowEnabled  = user32.NewProc("IsWindowEnabled")
	postMessage      = user32.NewProc("PostMessageW")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
)

// guardFocus hides WM_SETFOCUS from Wails while the window is minimized or
// disabled by a dialog. WebView2 refuses the focus then, and Wails exits on that error:
// https://github.com/wailsapp/wails/issues/6745
func guardFocus() error {
	window, err := wailsWindow()
	if err != nil {
		return err
	}
	next, _, err := getWindowLongPtr.Call(window, gwlpWndProc)
	if next == 0 {
		return err
	}
	// Windows calls the function below on the thread of the window only.
	withheld := false
	previous, _, err := setWindowLongPtr.Call(window, gwlpWndProc, windows.NewCallback(func(hwnd, message, w, l uintptr) uintptr {
		if message == wmGiveFocus {
			// The user may have left the window since the message was posted.
			if !focusable(hwnd) || !focused(hwnd) || uintptr(windows.GetForegroundWindow()) != hwnd {
				return 0
			}
			message = wmSetFocus
		}
		if message == wmSetFocus && !focusable(hwnd) {
			withheld = true
			return 0
		}
		result, _, _ := callWindowProc.Call(next, hwnd, message, w, l)
		if withheld && focusable(hwnd) && focused(hwnd) {
			posted, _, _ := postMessage.Call(hwnd, wmGiveFocus, 0, 0)
			withheld = posted == 0
		}
		return result
	}))
	if previous == 0 {
		return err
	}
	return nil
}

func focusable(window uintptr) bool {
	enabled, _, _ := isWindowEnabled.Call(window)
	minimized, _, _ := isIconic.Call(window)
	return enabled != 0 && minimized == 0
}

func focused(window uintptr) bool {
	result, _, _ := getFocus.Call()
	return result == window
}

// wailsWindow finds the main window of this process: Wails does not expose it.
func wailsWindow() (uintptr, error) {
	var found windows.HWND
	// EnumWindows also reports an error when the callback stops it.
	_ = windows.EnumWindows(windows.NewCallback(func(window windows.HWND, _ uintptr) uintptr {
		var process uint32
		_, _ = windows.GetWindowThreadProcessId(window, &process)
		var class [32]uint16
		_, _ = windows.GetClassName(window, &class[0], int32(len(class)))
		if process != windows.GetCurrentProcessId() || windows.UTF16ToString(class[:]) != "wailsWindow" {
			return 1
		}
		found = window
		return 0
	}), unsafe.Pointer(nil))
	if found == 0 {
		return 0, errors.New("main window not found")
	}
	return uintptr(found), nil
}
