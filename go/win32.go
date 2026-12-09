//go:build windows

package main

import (
	"runtime"
	"strings"
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")

	pRegisterClassExW      = user32.NewProc("RegisterClassExW")
	pCreateWindowExW       = user32.NewProc("CreateWindowExW")
	pDefWindowProcW        = user32.NewProc("DefWindowProcW")
	pShowWindow            = user32.NewProc("ShowWindow")
	pUpdateWindow          = user32.NewProc("UpdateWindow")
	pGetMessageW           = user32.NewProc("GetMessageW")
	pTranslateMessage      = user32.NewProc("TranslateMessage")
	pDispatchMessageW      = user32.NewProc("DispatchMessageW")
	pPostQuitMessage       = user32.NewProc("PostQuitMessage")
	pSendMessageW          = user32.NewProc("SendMessageW")
	pPostMessageW          = user32.NewProc("PostMessageW")
	pSetWindowTextW        = user32.NewProc("SetWindowTextW")
	pGetWindowTextW        = user32.NewProc("GetWindowTextW")
	pGetWindowTextLengthW  = user32.NewProc("GetWindowTextLengthW")
	pMessageBoxW           = user32.NewProc("MessageBoxW")
	pCreateMenu            = user32.NewProc("CreateMenu")
	pCreatePopupMenu       = user32.NewProc("CreatePopupMenu")
	pAppendMenuW           = user32.NewProc("AppendMenuW")
	pAdjustWindowRectEx    = user32.NewProc("AdjustWindowRectEx")
	pLoadCursorW           = user32.NewProc("LoadCursorW")
	pSetTimer              = user32.NewProc("SetTimer")
	pKillTimer             = user32.NewProc("KillTimer")
	pEnableWindow          = user32.NewProc("EnableWindow")
	pDestroyWindow         = user32.NewProc("DestroyWindow")
	pGetModuleHandleW      = kernel32.NewProc("GetModuleHandleW")
	pGlobalMemoryStatusEx  = kernel32.NewProc("GlobalMemoryStatusEx")
	pGetSystemTimes        = kernel32.NewProc("GetSystemTimes")
	pGetStockObject        = gdi32.NewProc("GetStockObject")
	pInitCommonControlsEx  = comctl32.NewProc("InitCommonControlsEx")
	pGetOpenFileNameW      = comdlg32.NewProc("GetOpenFileNameW")
)

const (
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsChild        = 0x40000000
	wsVisible      = 0x10000000
	wsTabStop      = 0x00010000
	wsBorder       = 0x00800000
	wsVScroll      = 0x00200000
	wsClipSiblings = 0x04000000
	wsExClientEdge = 0x00000200

	esMultiline   = 0x0004
	esAutoVScroll = 0x0040
	esReadOnly    = 0x0800
	esNumber      = 0x2000
	bsAutoCheck   = 0x0003
	bsGroupBox    = 0x0007
	cbsDropList   = 0x0003
	lbsNotify     = 0x0001
	ssSunken      = 0x1000

	wmCreate      = 0x0001
	wmDestroy     = 0x0002
	wmSetFont     = 0x0030
	wmNotify      = 0x004E
	wmCommand     = 0x0111
	wmTimer       = 0x0113
	wmBenchDone   = 0x8001 // WM_APP + 1
	bmGetCheck    = 0x00F0
	bmSetCheck    = 0x00F1
	cbAddString   = 0x0143
	cbGetCurSel   = 0x0147
	cbSetCurSel   = 0x014E
	lbAddString   = 0x0180
	lbDeleteStr   = 0x0182
	lbResetContent = 0x0184
	lbGetCurSel   = 0x0188
	emSetSel      = 0x00B1
	emScrollCaret = 0x00B7
	emReplaceSel  = 0x00C2
	tcmGetCurSel  = 0x130B
	tcmInsertItem = 0x133E
	tcifText      = 0x0001
	tcnSelChange  = -551

	mfString    = 0x0000
	mfPopup     = 0x0010
	mfSeparator = 0x0800

	swShow = 5
	swHide = 0
	mbOK   = 0x0
	mbIconInfo = 0x40
	mbIconErr  = 0x10
)

type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type point struct{ X, Y int32 }

type msgT struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
	Private uint32
}

type rectT struct{ Left, Top, Right, Bottom int32 }

type nmHdr struct {
	HwndFrom uintptr
	IdFrom   uintptr
	Code     uint32
}

type tcItem struct {
	Mask      uint32
	State     uint32
	StateMask uint32
	Text      *uint16
	TextMax   int32
	Image     int32
	Param     uintptr
}

type memStatusEx struct {
	Length                uint32
	MemoryLoad            uint32
	TotalPhys             uint64
	AvailPhys             uint64
	TotalPageFile         uint64
	AvailPageFile         uint64
	TotalVirtual          uint64
	AvailVirtual          uint64
	AvailExtendedVirtual  uint64
}

type openFileName struct {
	StructSize    uint32
	Owner         uintptr
	Instance      uintptr
	Filter        *uint16
	CustomFilter  *uint16
	MaxCustFilter uint32
	FilterIndex   uint32
	File          *uint16
	MaxFile       uint32
	FileTitle     *uint16
	MaxFileTitle  uint32
	InitialDir    *uint16
	Title         *uint16
	Flags         uint32
	FileOffset    uint16
	FileExtension uint16
	DefExt        *uint16
	CustData      uintptr
	Hook          uintptr
	TemplateName  *uint16
	PvReserved    uintptr
	DwReserved    uint32
	FlagsEx       uint32
}

func call(p *syscall.LazyProc, args ...uintptr) uintptr {
	r, _, _ := p.Call(args...)
	return r
}

func u16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

func sendMsg(h uintptr, m uint32, w, l uintptr) uintptr {
	return call(pSendMessageW, h, uintptr(m), w, l)
}

func setText(h uintptr, s string) {
	p := u16(strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\n", "\r\n"))
	call(pSetWindowTextW, h, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}

func getText(h uintptr) string {
	n := call(pGetWindowTextLengthW, h)
	buf := make([]uint16, n+1)
	call(pGetWindowTextW, h, uintptr(unsafe.Pointer(&buf[0])), n+1)
	return syscall.UTF16ToString(buf)
}

func messageBox(owner uintptr, text, title string, flags uintptr) {
	t, c := u16(text), u16(title)
	call(pMessageBoxW, owner, uintptr(unsafe.Pointer(t)), uintptr(unsafe.Pointer(c)), flags)
	runtime.KeepAlive(t)
	runtime.KeepAlive(c)
}

func addString(h uintptr, msg uint32, s string) {
	p := u16(s)
	sendMsg(h, msg, 0, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
