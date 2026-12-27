// Copyright 2026 BA3MCP
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package main

// 原生 Win32 控件层：只用 user32/gdi32/shell32/ole32/comctl32，不引入第三方库。
// 目标是让面板和服务端工具都成为真正的 Windows 窗口，不再经过浏览器。

import (
	"syscall"
	"unsafe"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernDLL  = syscall.NewLazyDLL("kernel32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")

	pRegisterClassEx  = user32.NewProc("RegisterClassExW")
	pCreateWindowEx   = user32.NewProc("CreateWindowExW")
	pDefWindowProc    = user32.NewProc("DefWindowProcW")
	pDestroyWindow    = user32.NewProc("DestroyWindow")
	pShowWindow       = user32.NewProc("ShowWindow")
	pUpdateWindow     = user32.NewProc("UpdateWindow")
	pGetMessage       = user32.NewProc("GetMessageW")
	pTranslateMessage = user32.NewProc("TranslateMessage")
	pDispatchMessage  = user32.NewProc("DispatchMessageW")
	pPostQuitMessage  = user32.NewProc("PostQuitMessage")
	pSendMessage      = user32.NewProc("SendMessageW")
	pSetWindowText    = user32.NewProc("SetWindowTextW")
	pGetWindowText    = user32.NewProc("GetWindowTextW")
	pGetWindowTextLen = user32.NewProc("GetWindowTextLengthW")
	pEnableWindow     = user32.NewProc("EnableWindow")
	pSetTimer         = user32.NewProc("SetTimer")
	pMessageBox       = user32.NewProc("MessageBoxW")
	pSetProcessDPIAwr = user32.NewProc("SetProcessDPIAware")
	pLoadCursor       = user32.NewProc("LoadCursorW")
	pLoadIcon         = user32.NewProc("LoadIconW")
	pSetForeground    = user32.NewProc("SetForegroundWindow")
	pFindWindow       = user32.NewProc("FindWindowW")
	pGetSysColorBrush = user32.NewProc("GetSysColorBrush")
	pGetStockObject   = gdi32.NewProc("GetStockObject")
	pCreateFont       = gdi32.NewProc("CreateFontW")
	pCreateMutex      = kernDLL.NewProc("CreateMutexW")
	pShellExecute     = shell32.NewProc("ShellExecuteW")
	pSHBrowseFolder   = shell32.NewProc("SHBrowseForFolderW")
	pSHGetPathFromIDL = shell32.NewProc("SHGetPathFromIDListW")
	pCoTaskMemFree    = ole32.NewProc("CoTaskMemFree")
	pInitCommonCtrls  = comctl32.NewProc("InitCommonControlsEx")
	pGetDlgItem       = user32.NewProc("GetDlgItem")
	pSetWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
)

const (
	wmPaint         = 0x000F
	wmLButtonDown   = 0x0201
	wmDrawItem      = 0x002B
	wsOverlappedWindow = 0x00CF0000
	wsChild            = 0x40000000
	wsVisible          = 0x10000000
	wsTabStop          = 0x00010000
	wsBorder           = 0x00800000
	wsVScroll          = 0x00200000
	wsCaption          = 0x00C00000
	wsSysMenu          = 0x00080000
	esLeft             = 0x0000
	esMultiline        = 0x0004
	esAutoVScroll      = 0x0040
	esReadOnly         = 0x0800
	bsPushButton       = 0x0000
	bsDefPushButton    = 0x0001
	cbsDropDownList    = 0x0003
	lbsNotify          = 0x0001
	lbsSort            = 0x0002
	lbsNoIntegral      = 0x0100
	swShow             = 5
	swHide             = 0
	swShowNormal       = 1

	wmCommand  = 0x0111
	wmTimer    = 0x0113
	wmDestroy  = 0x0002
	wmNotify   = 0x004E
	wmSetFont  = 0x0030
	wmGetText  = 0x000D
	wmClose    = 0x0010
	emSetSel   = 0x00B1
	emReplace  = 0x00C2
	emScroll   = 0x00B6
	emGetLineC = 0x00BA
	emLineLen  = 0x00C1
	emGetLine  = 0x00C4
	cbAddStr   = 0x0143
	cbReset   = 0x014B
	cbSetCur  = 0x014E
	cbGetCur  = 0x0147
	lbAddStr  = 0x0180
	lbReset   = 0x0184
	lbGetCur  = 0x0188
	lbSetCur  = 0x0186
	lbGetCount = 0x018B
	lbSetTop  = 0x0197
	sbVert    = 1
	sbBot     = 7

	tcnSelChange = 0xFFFFFDD9 // -551
	nmhCodeOff   = 0 // NMHDR: hwnd(8) idFrom(8 on 64bit) code(4)

	mbIconError   = 0x00000010
	mbIconInfo    = 0x00000040
	mbIconWarning = 0x00000030
	mbYesNo       = 0x00000004
	mbOk          = 0x00000000
	idYes         = 6
	idOK          = 1

	iccListClasses  = 0x00000001
	iccTabClasses   = 0x00000002
	iccStdClasses   = 0x0000FFFF
	csVRedraw       = 0x0001
	csHRedraw       = 0x0002
	csDblClks       = 0x0008
	colorBtnFace    = 15
	defaultGUIFont  = 17
	swpNoZOrder     = 0x0004
	idcArrow        = 32512
)

type wndClassEx struct {
	size       uint32
	style      uint32
	wndProc    uintptr
	clsExtra   int32
	wndExtra   int32
	instance   syscall.Handle
	icon       uintptr
	cursor     uintptr
	background uintptr
	menuName   *uint16
	className  *uint16
	iconSm     uintptr
}

type winMsg struct {
	hwnd     syscall.Handle
	message  uint32
	_        uint32
	wParam   uintptr
	lParam   uintptr
	time     uint32
	ptX      int32
	ptY      int32
	lPrivate uint32
}

type nmhdr struct {
	hwndFrom syscall.Handle
	idFrom   uintptr
	code     uint32
}

type initCommonControlsEx struct {
	size uint32
	icc  uint32
}

type browseInfo struct {
	owner        syscall.Handle
	pidlRoot     uintptr
	displayName  *uint16
	title        *uint16
	flags        uint32
	callback     uintptr
	lpData       uintptr
	image        int32
}

func initCommonControls() {
	var icc initCommonControlsEx
	icc.size = uint32(unsafe.Sizeof(icc))
	icc.icc = iccStdClasses | iccTabClasses | iccListClasses
	pInitCommonCtrls.Call(uintptr(unsafe.Pointer(&icc)))
}

func initDPI() {
	pSetProcessDPIAwr.Call()
}

func utf16(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		p, _ = syscall.UTF16PtrFromString("")
	}
	return p
}

// newMainWindow 建立主窗口并返回句柄。
func newMainWindow(className, title string, w, h, x, y int, proc uintptr) syscall.Handle {
	hInst, _, _ := kernDLL.NewProc("GetModuleHandleW").Call(0)
	cur, _, _ := pLoadCursor.Call(0, uintptr(idcArrow))
	icon, _, _ := pLoadIcon.Call(hInst, 1)
	var wc wndClassEx
	wc.size = uint32(unsafe.Sizeof(wc))
	wc.style = csVRedraw | csHRedraw | csDblClks
	wc.wndProc = proc
	wc.instance = syscall.Handle(hInst)
	wc.icon = icon
	wc.cursor = cur
	wc.background = colorBtnFace + 1
	wc.className = utf16(className)
	pRegisterClassEx.Call(uintptr(unsafe.Pointer(&wc)))
	hwnd, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(wc.className)), uintptr(unsafe.Pointer(utf16(title))),
		wsOverlappedWindow|wsCaption|wsSysMenu,
		uintptr(x), uintptr(y), uintptr(w), uintptr(h), 0, 0, uintptr(hInst), 0)
	return syscall.Handle(hwnd)
}

func show(hwnd syscall.Handle) {
	pShowWindow.Call(uintptr(hwnd), swShowNormal)
	pUpdateWindow.Call(uintptr(hwnd))
}

func runLoop() {
	var m winMsg
	for {
		r, _, _ := pGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		pDispatchMessage.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func quit() {
	pPostQuitMessage.Call(0)
}

// child 建一个子控件。
func child(parent syscall.Handle, class, text string, style uint32, x, y, w, h int, id int) syscall.Handle {
	hInst, _, _ := kernDLL.NewProc("GetModuleHandleW").Call(0)
	hw, _, _ := pCreateWindowEx.Call(0, uintptr(unsafe.Pointer(utf16(class))), uintptr(unsafe.Pointer(utf16(text))),
		uintptr(wsChild|wsVisible|style), uintptr(x), uintptr(y), uintptr(w), uintptr(h),
		uintptr(parent), uintptr(id), uintptr(hInst), 0)
	return syscall.Handle(hw)
}

func setFont(h syscall.Handle, font syscall.Handle) {
	pSendMessage.Call(uintptr(h), wmSetFont, uintptr(font), 1)
}

func guiFont() syscall.Handle {
	h := int32(-16) // 负值表示字符高度，16px 约等于 9pt
	f, _, _ := pCreateFont.Call(uintptr(h), 0, 0, 0, 400, 0, 0, 0, 0x86, 0, 0, 0, 0, uintptr(unsafe.Pointer(utf16("Microsoft YaHei UI"))))
	return syscall.Handle(f)
}

func stockFont() syscall.Handle {
	f, _, _ := pGetStockObject.Call(defaultGUIFont)
	return syscall.Handle(f)
}

func setText(h syscall.Handle, s string) {
	pSetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(utf16(s))))
}

func getText(h syscall.Handle) string {
	n, _, _ := pGetWindowTextLen.Call(uintptr(h))
	if int(n) == 0 {
		return ""
	}
	buf := make([]uint16, int(n)+2)
	pGetWindowText.Call(uintptr(h), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf)
}

func enable(h syscall.Handle, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pEnableWindow.Call(uintptr(h), v)
}

func msgBox(owner syscall.Handle, title, text string, kind uint32) int {
	r, _, _ := pMessageBox.Call(uintptr(owner), uintptr(unsafe.Pointer(utf16(text))),
		uintptr(unsafe.Pointer(utf16(title))), uintptr(kind|mbOk))
	return int(r)
}

func ask(owner syscall.Handle, title, text string) bool {
	r, _, _ := pMessageBox.Call(uintptr(owner), uintptr(unsafe.Pointer(utf16(text))),
		uintptr(unsafe.Pointer(utf16(title))), mbYesNo|mbIconWarning)
	return int(r) == idYes
}

func openPath(path string) {
	pShellExecute.Call(0, uintptr(unsafe.Pointer(utf16("open"))), uintptr(unsafe.Pointer(utf16(path))), 0, 0, swShow)
}

// browseDir 用系统自带的目录选择框（SHBrowseForFolder），不弹 PowerShell。
func browseDir(owner syscall.Handle, title string) string {
	ole32.NewProc("CoInitializeEx").Call(0, 2)
	var bi browseInfo
	bi.owner = owner
	bi.title = utf16(title)
	bi.flags = 0x0001 | 0x0040 // 只选目录 + 允许新建
	pidl, _, _ := pSHBrowseFolder.Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer pCoTaskMemFree.Call(pidl)
	buf := make([]uint16, 1024)
	ok, _, _ := pSHGetPathFromIDL.Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf)
}

// 单实例：第二个进程激活已有窗口后退出。
func singleInstance(name, class, title string) bool {
	h, _, _ := pCreateMutex.Call(0, 0, uintptr(unsafe.Pointer(utf16("Global\\"+name))))
	if h == 0 {
		return true
	}
	if e, _, _ := kernDLL.NewProc("GetLastError").Call(); e == 183 { // ERROR_ALREADY_EXISTS
		old, _, _ := pFindWindow.Call(uintptr(unsafe.Pointer(utf16(class))), 0)
		if old != 0 {
			pShowWindow.Call(old, swShow)
			pSetForeground.Call(old)
		}
		return false
	}
	return true
}

func appendLine(h syscall.Handle, text string) {
	pSendMessage.Call(uintptr(h), emSetSel, ^uintptr(0), ^uintptr(0))
	pSendMessage.Call(uintptr(h), emReplace, 1, uintptr(unsafe.Pointer(utf16(text))))
}

func scrollBottom(h syscall.Handle) {
	pSendMessage.Call(uintptr(h), emScroll, sbVert, sbBot)
}

func listReset(h syscall.Handle) {
	pSendMessage.Call(uintptr(h), lbReset, 0, 0)
}

func listAdd(h syscall.Handle, s string) {
	pSendMessage.Call(uintptr(h), lbAddStr, 0, uintptr(unsafe.Pointer(utf16(s))))
}

func listCur(h syscall.Handle) int {
	r, _, _ := pSendMessage.Call(uintptr(h), lbGetCur, 0, 0)
	return int(int32(r))
}

func listSel(h syscall.Handle, i int) {
	pSendMessage.Call(uintptr(h), lbSetCur, uintptr(i), 0)
}

func comboReset(h syscall.Handle) {
	pSendMessage.Call(uintptr(h), cbReset, 0, 0)
}

func comboAdd(h syscall.Handle, s string) {
	pSendMessage.Call(uintptr(h), cbAddStr, 0, uintptr(unsafe.Pointer(utf16(s))))
}

func comboCur(h syscall.Handle) int {
	r, _, _ := pSendMessage.Call(uintptr(h), cbGetCur, 0, 0)
	return int(int32(r))
}

func comboSet(h syscall.Handle, i int) {
	pSendMessage.Call(uintptr(h), cbSetCur, uintptr(i), 0)
}

// setID 给子控件改 GWLP_ID，列表控件靠它把 LBN_SELCHANGE 送回来。
func setID(h syscall.Handle, id int) {
	pSetWindowLongPtr.Call(uintptr(h), ^uintptr(11), uintptr(id)) // GWLP_ID = -12
}

func notifyCode(lParam uintptr) uint32 {
	n := (*nmhdr)(unsafe.Pointer(lParam))
	return n.code
}
