//go:build windows

package input

import (
	"fmt"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"

	"github.com/remotedesk/remotedesk/pkg/protocol"
	"golang.org/x/sys/windows"
)

var (
	user32                          = windows.NewLazySystemDLL("user32.dll")
	kernel32                        = windows.NewLazySystemDLL("kernel32.dll")
	procSendInput                   = user32.NewProc("SendInput")
	procGetSystemMetrics            = user32.NewProc("GetSystemMetrics")
	procEnumDisplayMonitors         = user32.NewProc("EnumDisplayMonitors")
	procGetMonitorInfoW             = user32.NewProc("GetMonitorInfoW")
	procSetProcessDpiAwarenessCtx   = user32.NewProc("SetProcessDpiAwarenessContext")
	procOpenClipboard               = user32.NewProc("OpenClipboard")
	procCloseClipboard              = user32.NewProc("CloseClipboard")
	procEmptyClipboard              = user32.NewProc("EmptyClipboard")
	procGetClipboardData            = user32.NewProc("GetClipboardData")
	procSetClipboardData            = user32.NewProc("SetClipboardData")
	procGlobalAlloc                 = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                  = kernel32.NewProc("GlobalLock")
	procGlobalUnlock                = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                  = kernel32.NewProc("GlobalFree")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove        = 0x0001
	mouseEventLeftDown    = 0x0002
	mouseEventLeftUp      = 0x0004
	mouseEventRightDown   = 0x0008
	mouseEventRightUp     = 0x0010
	mouseEventMiddleDown  = 0x0020
	mouseEventMiddleUp    = 0x0040
	mouseEventXDown       = 0x0080
	mouseEventXUp         = 0x0100
	mouseEventWheel       = 0x0800
	mouseEventHWheel      = 0x01000
	mouseEventVirtualDesk = 0x4000
	mouseEventAbsolute    = 0x8000

	keyEventExtendedKey = 0x0001
	keyEventKeyUp       = 0x0002
	keyEventUnicode     = 0x0004
	keyEventScanCode    = 0x0008

	smXVirtualScreen  = 76
	smYVirtualScreen  = 77
	smCXVirtualScreen = 78
	smCYVirtualScreen = 79
	smCXScreen        = 0
	smCYScreen        = 1

	monitorInfoFPrimary = 0x00000001
	cfUnicodeText       = 13
	gmemMoveable        = 0x0002
	wheelDelta          = 120
)

type rect struct {
	Left, Top, Right, Bottom int32
}

type monitorInfoExW struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
	Device  [32]uint16
}

// Win32 INPUT struct (40 bytes on amd64: uint32 Type + 4 bytes padding + 32-byte union).
type mouseInput struct {
	Dx          int32
	Dy          int32
	MouseData   uint32
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
}

type keybdInput struct {
	WVk         uint16
	WScan       uint16
	DwFlags     uint32
	Time        uint32
	DwExtraInfo uintptr
	_           [8]byte // pad union to match mouseInput size on 64-bit Windows
}

type inputMouseUnion struct {
	Type uint32
	_    uint32
	Mi   mouseInput
}

type inputKeybdUnion struct {
	Type uint32
	_    uint32
	Ki   keybdInput
}

// WindowsInjector implements Injector using native Win32 SendInput & Clipboard APIs.
type WindowsInjector struct{}

// NewPlatformInjector initializes per-monitor DPI awareness and returns a WindowsInjector.
func NewPlatformInjector() Injector {
	// DPI_AWARENESS_CONTEXT_PER_MONITOR_AWARE_V2 = (DPI_AWARENESS_CONTEXT)-4
	const dpiPerMonitorV2 = ^uintptr(3)
	if err := procSetProcessDpiAwarenessCtx.Find(); err == nil {
		_, _, _ = procSetProcessDpiAwarenessCtx.Call(dpiPerMonitorV2)
	}
	return &WindowsInjector{}
}

func getSystemMetric(index int32) int {
	r, _, _ := procGetSystemMetrics.Call(uintptr(index))
	return int(int32(r))
}

func (w *WindowsInjector) Monitors() []protocol.MonitorInfo {
	var monitors []protocol.MonitorInfo
	cb := syscall.NewCallback(func(hMon uintptr, hdc uintptr, lprc uintptr, lParam uintptr) uintptr {
		var mi monitorInfoExW
		mi.Size = uint32(unsafe.Sizeof(mi))
		ret, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ret != 0 {
			name := windows.UTF16ToString(mi.Device[:])
			if name == "" {
				name = fmt.Sprintf("Display %d", len(monitors)+1)
			}
			monitors = append(monitors, protocol.MonitorInfo{
				Index:   len(monitors),
				Name:    name,
				Width:   int(mi.Monitor.Right - mi.Monitor.Left),
				Height:  int(mi.Monitor.Bottom - mi.Monitor.Top),
				OffsetX: int(mi.Monitor.Left),
				OffsetY: int(mi.Monitor.Top),
				Primary: (mi.Flags & monitorInfoFPrimary) != 0,
			})
		}
		return 1
	})
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, cb, 0)

	if len(monitors) == 0 {
		monitors = append(monitors, protocol.MonitorInfo{
			Index:   0,
			Name:    "Primary Display",
			Width:   max(getSystemMetric(smCXScreen), 1920),
			Height:  max(getSystemMetric(smCYScreen), 1080),
			Primary: true,
		})
	}
	return monitors
}

func (w *WindowsInjector) resolveMonitor(monitorIdx int) protocol.MonitorInfo {
	mons := w.Monitors()
	if monitorIdx >= 0 && monitorIdx < len(mons) {
		return mons[monitorIdx]
	}
	for _, m := range mons {
		if m.Primary {
			return m
		}
	}
	return mons[0]
}

func (w *WindowsInjector) MoveMouse(monitorIdx int, normX, normY float64) error {
	mon := w.resolveMonitor(monitorIdx)
	vx := getSystemMetric(smXVirtualScreen)
	vy := getSystemMetric(smYVirtualScreen)
	vw := getSystemMetric(smCXVirtualScreen)
	vh := getSystemMetric(smCYVirtualScreen)

	ax, ay := NormalizedToVirtualDesktop(mon, normX, normY, vx, vy, vw, vh)
	in := inputMouseUnion{
		Type: inputMouse,
		Mi: mouseInput{
			Dx:      ax,
			Dy:      ay,
			DwFlags: mouseEventMove | mouseEventAbsolute | mouseEventVirtualDesk,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

func (w *WindowsInjector) MouseButton(monitorIdx int, normX, normY float64, button string, down bool) error {
	if normX >= 0 && normY >= 0 {
		_ = w.MoveMouse(monitorIdx, normX, normY)
	}
	var flags uint32
	var mouseData uint32
	switch button {
	case "left":
		if down {
			flags = mouseEventLeftDown
		} else {
			flags = mouseEventLeftUp
		}
	case "right":
		if down {
			flags = mouseEventRightDown
		} else {
			flags = mouseEventRightUp
		}
	case "middle":
		if down {
			flags = mouseEventMiddleDown
		} else {
			flags = mouseEventMiddleUp
		}
	case "back":
		mouseData = 1
		if down {
			flags = mouseEventXDown
		} else {
			flags = mouseEventXUp
		}
	case "forward":
		mouseData = 2
		if down {
			flags = mouseEventXDown
		} else {
			flags = mouseEventXUp
		}
	default:
		return nil
	}
	in := inputMouseUnion{
		Type: inputMouse,
		Mi: mouseInput{
			MouseData: mouseData,
			DwFlags:   flags,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

func (w *WindowsInjector) MouseWheel(deltaX, deltaY float64) error {
	if deltaY != 0 {
		// Browser positive deltaY means scrolling down; Win32 negative means scrolling down.
		amount := int32(-deltaY)
		if amount == 0 {
			if deltaY > 0 {
				amount = -wheelDelta
			} else {
				amount = wheelDelta
			}
		}
		in := inputMouseUnion{
			Type: inputMouse,
			Mi: mouseInput{
				MouseData: uint32(amount),
				DwFlags:   mouseEventWheel,
			},
		}
		_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	if deltaX != 0 {
		amount := int32(deltaX)
		in := inputMouseUnion{
			Type: inputMouse,
			Mi: mouseInput{
				MouseData: uint32(amount),
				DwFlags:   mouseEventHWheel,
			},
		}
		_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	}
	return nil
}

func (w *WindowsInjector) KeyEvent(code string, down bool) error {
	km, ok := LookupKeyCode(code)
	if !ok {
		return nil
	}
	flags := uint32(keyEventScanCode)
	if km.Extended {
		flags |= keyEventExtendedKey
	}
	if !down {
		flags |= keyEventKeyUp
	}
	in := inputKeybdUnion{
		Type: inputKeyboard,
		Ki: keybdInput{
			WVk:     0,
			WScan:   km.ScanCode,
			DwFlags: flags,
		},
	}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&in)), unsafe.Sizeof(in))
	return nil
}

// TextInput injects arbitrary UTF-8 strings (including Traditional Chinese / emoji)
// directly via Win32 KEYEVENTF_UNICODE using UTF-16 code units.
func (w *WindowsInjector) TextInput(text string) error {
	if text == "" {
		return nil
	}
	units := utf16.Encode([]rune(text))
	inputs := make([]inputKeybdUnion, 0, len(units)*2)
	for _, u := range units {
		inputs = append(inputs,
			inputKeybdUnion{
				Type: inputKeyboard,
				Ki: keybdInput{
					WScan:   u,
					DwFlags: keyEventUnicode,
				},
			},
			inputKeybdUnion{
				Type: inputKeyboard,
				Ki: keybdInput{
					WScan:   u,
					DwFlags: keyEventUnicode | keyEventKeyUp,
				},
			},
		)
	}
	if len(inputs) > 0 {
		_, _, _ = procSendInput.Call(
			uintptr(len(inputs)),
			uintptr(unsafe.Pointer(&inputs[0])),
			unsafe.Sizeof(inputs[0]),
		)
	}
	return nil
}

func (w *WindowsInjector) Shortcut(name string) error {
	seq := ShortcutSequence(name)
	if len(seq) == 0 {
		return nil
	}
	for _, k := range seq {
		_ = w.KeyEvent(k, true)
		time.Sleep(15 * time.Millisecond)
	}
	for i := len(seq) - 1; i >= 0; i-- {
		_ = w.KeyEvent(seq[i], false)
		time.Sleep(10 * time.Millisecond)
	}
	return nil
}

func (w *WindowsInjector) GetClipboard() (string, error) {
	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		return "", err
	}
	defer procCloseClipboard.Call()

	h, _, _ := procGetClipboardData.Call(cfUnicodeText)
	if h == 0 {
		return "", nil
	}
	ptr, _, _ := procGlobalLock.Call(h)
	if ptr == 0 {
		return "", nil
	}
	defer procGlobalUnlock.Call(h)

	return windows.UTF16PtrToString((*uint16)(unsafe.Pointer(ptr))), nil
}

func (w *WindowsInjector) SetClipboard(text string) error {
	u16, err := windows.UTF16FromString(text)
	if err != nil {
		return err
	}
	sizeBytes := uintptr(len(u16) * 2)
	hMem, _, err := procGlobalAlloc.Call(gmemMoveable, sizeBytes)
	if hMem == 0 {
		return err
	}
	ptr, _, err := procGlobalLock.Call(hMem)
	if ptr == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return err
	}
	dst := unsafe.Slice((*uint16)(unsafe.Pointer(ptr)), len(u16))
	copy(dst, u16)
	_, _, _ = procGlobalUnlock.Call(hMem)

	r, _, err := procOpenClipboard.Call(0)
	if r == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return err
	}
	defer procCloseClipboard.Call()

	_, _, _ = procEmptyClipboard.Call()
	res, _, err := procSetClipboardData.Call(cfUnicodeText, hMem)
	if res == 0 {
		_, _, _ = procGlobalFree.Call(hMem)
		return err
	}
	return nil
}
