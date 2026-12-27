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

// 开服工具的窗口层：原来网页上那些下拉框，全部换成原生控件。
// 加载器用单选按钮，Quilt / Forge / NeoForge 直接置灰——HamRadio 只有 Fabric 构件。
// HamRadio 与 Fabric API 的版本由 GitHub / Modrinth 现查，读 jar 里的 depends 判兼容，
// 不适配就把勾选框灰掉并在条目里写「（不可用：原因）」。

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	setupClass  = "HamRadioSetupWin32"
	setupTitle  = "HamRadio 服务器开服工具 2.0.0"
	setupWidth  = 800
	setupHeight = 720

	setupTimerID = 1
)

const (
	idDir       = 2001
	idBrowse    = 2002
	idCbMC      = 2003
	idCbLoadVer = 2004
	idCbHam     = 2005
	idCbApi     = 2006
	idChkHam    = 2007
	idChkApi    = 2008
	idMinMB     = 2009
	idMaxMB     = 2010
	idPort      = 2011
	idChkForce  = 2012
	idChkPanel  = 2013
	idInstall   = 2014
	idRefresh   = 2015
	idRadFab    = 2016
	idRadQuilt  = 2017
	idRadForge  = 2018
	idRadNeo    = 2019
	idLog       = 2020
	idProgress  = 2021
	idStatus    = 2022
	idChkVanil  = 2023
)

type sui struct {
	setup *Setup
	hwnd  syscall.Handle
	font  syscall.Handle

	hDir, hCbMC, hCbLoadVer, hCbHam, hCbApi syscall.Handle
	hChkHam, hChkApi, hChkForce, hChkPanel     syscall.Handle
	hMin, hMax, hPort                          syscall.Handle
	hInstall, hRefresh, hLog, hProgress, hStatus syscall.Handle
	hRads                                      [4]syscall.Handle

	evMu sync.Mutex
	evs  []Event

	busy     bool
	seenRev  int
	installed bool
}

// 联网结果
type fetched struct {
	mu     sync.Mutex
	rev    int
	mcs    []string
	loaders []string
	api    []mrVersion
	ham    *ModMeta
	hamErr string
	java   JavaInfo
	note   string
	generating bool
}

var (
	gSui *sui
	fd   = &fetched{}
)

func (u *sui) label(text string, x, y, w, h int) syscall.Handle {
	h2 := child(u.hwnd, "STATIC", text, 0, x, y, w, h, 0)
	setFont(h2, u.font)
	return h2
}

func (u *sui) btn(id int, text string, x, y, w, h int) syscall.Handle {
	h2 := child(u.hwnd, "BUTTON", text, wsTabStop|bsPushButton, x, y, w, h, id)
	setFont(h2, u.font)
	return h2
}

func (u *sui) edit(id int, text string, x, y, w, h int) syscall.Handle {
	h2 := child(u.hwnd, "EDIT", text, wsTabStop|wsBorder|esLeft|esAutoVScroll, x, y, w, h, id)
	setFont(h2, u.font)
	return h2
}

func (u *sui) combo(id int, x, y, w, dropH int) syscall.Handle {
	h2 := child(u.hwnd, "COMBOBOX", "", wsTabStop|cbsDropDownList|wsVScroll, x, y, w, dropH, id)
	setFont(h2, u.font)
	return h2
}

func (u *sui) check(id int, text string, x, y, w, h int) syscall.Handle {
	h2 := child(u.hwnd, "BUTTON", text, wsTabStop|0x0003 /*BS_AUTOCHECKBOX*/, x, y, w, h, id)
	setFont(h2, u.font)
	return h2
}

func (u *sui) radio(id int, text string, x, y, w, h int, first bool) syscall.Handle {
	st := uint32(wsTabStop | 0x0009) // BS_AUTORADIOBUTTON
	if first {
		st = wsTabStop | 0x0009 | 0x0004 // WS_GROUP
	}
	h2 := child(u.hwnd, "BUTTON", text, st, x, y, w, h, id)
	setFont(h2, u.font)
	return h2
}

const (
	bmGetCheck    = 0x00F0
	bmSetCheck    = 0x00F1
	pbmSetPos     = 0x0402
	pbmSetRange32 = 0x0406
)

func checkOn(h syscall.Handle) bool {
	r, _, _ := pSendMessage.Call(uintptr(h), bmGetCheck, 0, 0)
	return int32(r) == 1
}

func setCheck(h syscall.Handle, on bool) {
	v := uintptr(0)
	if on {
		v = 1
	}
	pSendMessage.Call(uintptr(h), bmSetCheck, v, 0)
}

func (u *sui) build() {
	u.font = guiFont()

	u.label("安装目录", 16, 20, 90, 24)
	u.hDir = u.edit(idDir, "", 110, 16, 500, 26)
	u.btn(idBrowse, "浏览…", 620, 16, 90, 26)
	u.btn(idRefresh, "重新检测", 716, 16, 66, 26)

	u.label("Minecraft 版本", 16, 60, 100, 24)
	u.hCbMC = u.combo(idCbMC, 110, 56, 120, 240)
	u.label("加载器", 250, 60, 50, 24)
	u.hRads[0] = u.radio(idRadFab, "Fabric", 300, 56, 70, 24, true)
	u.hRads[1] = u.radio(idRadQuilt, "Quilt（不可用）", 370, 56, 120, 24, false)
	u.hRads[2] = u.radio(idRadForge, "Forge（不可用）", 496, 56, 120, 24, false)
	u.hRads[3] = u.radio(idRadNeo, "NeoForge（不可用）", 620, 56, 130, 24, false)

	u.label("加载器版本", 16, 100, 100, 24)
	u.hCbLoadVer = u.combo(idCbLoadVer, 110, 96, 200, 240)
	u.hStatus = u.label("—", 330, 100, 460, 44)

	u.label("HamRadio", 16, 140, 100, 24)
	u.hCbHam = u.combo(idCbHam, 110, 136, 420, 200)
	u.hChkHam = u.check(idChkHam, "安装 HamRadio", 540, 136, 160, 24)

	u.label("Fabric API", 16, 176, 100, 24)
	u.hCbApi = u.combo(idCbApi, 110, 172, 420, 200)
	u.hChkApi = u.check(idChkApi, "安装 Fabric API", 540, 172, 160, 24)

	u.label("内存下限 MB", 16, 212, 90, 24)
	u.hMin = u.edit(idMinMB, "1024", 110, 208, 70, 26)
	u.label("上限 MB", 190, 212, 70, 24)
	u.hMax = u.edit(idMaxMB, "2048", 260, 208, 80, 26)
	u.label("端口", 356, 212, 40, 24)
	u.hPort = u.edit(idPort, "25570", 400, 208, 80, 26)

	u.hChkForce = u.check(idChkForce, "目录非空也继续（覆盖写入）", 110, 246, 260, 24)
	u.hChkPanel = u.check(idChkPanel, "同时把面板 exe 复制进目录", 380, 246, 290, 24)

	u.hInstall = u.btn(idInstall, "开始安装", 110, 280, 140, 32)
	u.hProgress = child(u.hwnd, "msctls_progress32", "", 0, 266, 286, 380, 22, idProgress)
	setFont(u.hProgress, u.font)
	pSendMessage.Call(uintptr(u.hProgress), pbmSetRange32, 0, uintptr(100<<16))

	u.hLog = child(u.hwnd, "EDIT", "", wsTabStop|wsBorder|esLeft|esMultiline|wsVScroll|esAutoVScroll|esReadOnly, 16, 330, setupWidth-48, setupHeight-400, idLog)
	setFont(u.hLog, u.font)

	u.label("下载源：GitHub（HamRadio）、Modrinth（Fabric API）、meta.fabricmc.net（加载器）", 16, setupHeight-58, 700, 24)

	// 初始值
	setText(u.hDir, "")
	comboAdd(u.hCbHam, "读取中…")
	comboAdd(u.hCbApi, "读取中…")
	comboAdd(u.hCbLoadVer, "读取中…")
	comboAdd(u.hCbMC, "读取中…")
	setCheck(u.hChkHam, true)
	setCheck(u.hChkApi, true)
	setCheck(u.hChkPanel, true)
	setCheck(u.hRads[0], true)
	enable(u.hInstall, true)
	enable(u.hRads[1], false)
	enable(u.hRads[2], false)
	enable(u.hRads[3], false)

	u.startFetch("")
}

// startFetch 一次拿齐版本清单、加载器、HamRadio、Fabric API 与 Java。
func (u *sui) startFetch(mc string) {
	fd.mu.Lock()
	if fd.generating {
		fd.mu.Unlock()
		return
	}
	fd.generating = true
	fd.mu.Unlock()

	setText(u.hStatus, "正在联网读取版本清单…")
	go func() {
		mcs := []string{}
		if man, err := fetchManifest(); err == nil {
			for _, v := range man.Versions {
				if v.Type == "release" {
					mcs = append(mcs, v.ID)
				}
			}
		}
		if mc == "" {
			mc = ""
			for _, v := range mcs {
				if v == "26.2" {
					mc = "26.2"
					break
				}
			}
			if mc == "" && len(mcs) > 0 {
				mc = mcs[0]
			}
		}
		loaders := []string{}
		if ls, err := fetchFabricLoaders(mc); err == nil {
			for _, l := range ls {
				loaders = append(loaders, l.Loader.Version)
			}
		}
		api, apiErr := fetchFabricAPI(mc)
		ham, hamErr := fetchHamRadio()
		java := findJava(17)

		fd.mu.Lock()
		fd.mcs = mcs
		fd.loaders = loaders
		fd.api = api
		fd.ham = ham
		if hamErr != nil {
			fd.hamErr = hamErr.Error()
		} else {
			fd.hamErr = ""
		}
		if apiErr != nil {
			fd.note = "Fabric API 列表读取失败：" + apiErr.Error()
		} else {
			fd.note = ""
		}
		fd.java = java
		fd.generating = false
		fd.rev++
		fd.mu.Unlock()
	}()
}

func (u *sui) applyFetch() {
	fd.mu.Lock()
	mcs, loaders, api, ham, hamErr, java, note := fd.mcs, fd.loaders, fd.api, fd.ham, fd.hamErr, fd.java, fd.note
	fd.mu.Unlock()

	// MC 列表
	curMC := comboText(u.hCbMC)
	comboReset(u.hCbMC)
	idx := 0
	for i, v := range mcs {
		comboAdd(u.hCbMC, v)
		if curMC != "" && v == curMC {
			idx = i
		}
		if curMC == "" && v == "26.2" {
			idx = i
		}
	}
	if len(mcs) > 0 {
		comboSet(u.hCbMC, idx)
	}

	// 加载器版本（默认第一个，也就是最新）
	comboReset(u.hCbLoadVer)
	for _, v := range loaders {
		comboAdd(u.hCbLoadVer, v)
	}
	if len(loaders) > 0 {
		comboSet(u.hCbLoadVer, 0)
	}

	// Fabric API
	comboReset(u.hCbApi)
	for _, v := range api {
		comboAdd(u.hCbApi, v.Version)
	}
	if len(api) > 0 {
		comboSet(u.hCbApi, 0)
		enable(u.hChkApi, true)
		setCheck(u.hChkApi, true)
	} else {
		setCheck(u.hChkApi, false)
		enable(u.hChkApi, false)
	}

	// HamRadio
	comboReset(u.hCbHam)
	mcNow := comboText(u.hCbMC)
	loaderVer := comboText(u.hCbLoadVer)
	if ham == nil {
		comboAdd(u.hCbHam, "（读取失败）")
		enable(u.hChkHam, false)
		if hamErr != "" {
			setText(u.hStatus, "HamRadio 读取失败："+hamErr)
		}
	} else {
		reasons, _ := compatOf(ham, mcNow, "fabric", loaderVer, java.Major, api)
		label := fmt.Sprintf("%s（%s）", ham.Version, ham.Tag)
		if len(reasons) > 0 {
			label = fmt.Sprintf("%s（不可用：%s）", ham.Version, strings.Join(reasons, "；"))
			setCheck(u.hChkHam, false)
			enable(u.hChkHam, false)
		} else {
			enable(u.hChkHam, true)
			setCheck(u.hChkHam, true)
		}
		comboAdd(u.hCbHam, label)
		comboSet(u.hCbHam, 0)
	}

	jtxt := "未找到 Java"
	if java.Path != "" {
		jtxt = fmt.Sprintf("Java %d　%s", java.Major, java.Path)
	}
	if note != "" {
		jtxt += "　｜　" + note
	}
	setText(u.hStatus, jtxt)
}

// comboText 读当前选中项的文字。
func comboText(h syscall.Handle) string {
	i := comboCur(h)
	if i < 0 {
		return ""
	}
	n, _, _ := pSendMessage.Call(uintptr(h), 0x0149 /*CB_GETLBTEXTLEN*/, uintptr(i), 0)
	if int32(n) < 0 {
		return ""
	}
	buf := make([]uint16, int(n)+2)
	pSendMessage.Call(uintptr(h), 0x0148 /*CB_GETLBTEXT*/, uintptr(i), uintptr(unsafe.Pointer(&buf[0])))
	return syscall.UTF16ToString(buf)
}

func (u *sui) collect() (Options, error) {
	dir := strings.TrimSpace(getText(u.hDir))
	if dir == "" {
		return Options{}, fmt.Errorf("请先选择安装目录")
	}
	mc := comboText(u.hCbMC)
	if mc == "" || mc == "读取中…" {
		return Options{}, fmt.Errorf("还没读到版本清单，点「重新检测」重试")
	}
	loaderVer := comboText(u.hCbLoadVer)
	minMB, err1 := strconv.Atoi(strings.TrimSpace(getText(u.hMin)))
	maxMB, err2 := strconv.Atoi(strings.TrimSpace(getText(u.hMax)))
	port, err3 := strconv.Atoi(strings.TrimSpace(getText(u.hPort)))
	if err1 != nil || err2 != nil || err3 != nil {
		return Options{}, fmt.Errorf("内存和端口要填数字")
	}
	opt := Options{
		Dir:           dir,
		MC:            mc,
		Loader:        "fabric",
		LoaderVersion: loaderVer,
		MinMB:         minMB,
		MaxMB:         maxMB,
		Port:          port,
		Motd:          "HamRadio 服务器",
		MaxPlayers:    20,
		OnlineMode:    true,
		Force:         checkOn(u.hChkForce),
		CopyPanel:     checkOn(u.hChkPanel),
		HamRadio:      checkOn(u.hChkHam),
	}
	if api := comboText(u.hCbApi); checkOn(u.hChkApi) && api != "" && api != "没有对应版本" {
		opt.FabricAPI = api
	}
	return opt, nil
}

func (u *sui) install() {
	if u.busy {
		msgBox(u.hwnd, "请稍等", "上一次安装还在进行。", mbIconWarning)
		return
	}
	opt, err := u.collect()
	if err != nil {
		msgBox(u.hwnd, "还差一步", err.Error(), mbIconWarning)
		return
	}
	if opt.LoaderVersion == "" {
		msgBox(u.hwnd, "还差一步", "没有可选的 Fabric Loader 版本，点「重新检测」。", mbIconWarning)
		return
	}
	if opt.HamRadio {
		// 再核一次兼容性，防止用户改了 MC 版本后没重算
		fd.mu.Lock()
		ham, api, java := fd.ham, fd.api, fd.java
		fd.mu.Unlock()
		if ham != nil {
			if reasons, _ := compatOf(ham, opt.MC, "fabric", opt.LoaderVersion, java.Major, api); len(reasons) > 0 {
				msgBox(u.hwnd, "HamRadio 不适用于当前组合",
					strings.Join(reasons, "\n")+"\n\n可以先取消勾选 HamRadio，只装服务端。", mbIconWarning)
				return
			}
		}
	}
	if !checkOn(u.hChkForce) && dirNotEmpty(opt.Dir) {
		if !ask(u.hwnd, "目录不是空的", "这个目录里已经有文件。继续会在其上覆盖安装，确定吗？") {
			return
		}
		opt.Force = true
	}

	u.busy = true
	enable(u.hInstall, false)
	setText(u.hStatus, "安装中，请勿关闭窗口…")
	pSendMessage.Call(uintptr(u.hProgress), pbmSetPos, 0, 0)
	appendLine(u.hLog, "=== 开始安装："+opt.Dir+" ===\r\n")

	go func() {
		err := u.setup.Install(opt)
		u.evMu.Lock()
		if err != nil {
			u.evs = append(u.evs, Event{Type: "error", Text: err.Error()})
		}
		u.evMu.Unlock()
	}()
}

func dirNotEmpty(dir string) bool {
	es, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range es {
		if e.Name() == "." || e.Name() == ".." {
			continue
		}
		return true
	}
	return false
}

// drainEvents 由定时器在 UI 线程里调用。
func (u *sui) drainEvents() {
	u.evMu.Lock()
	evs := u.evs
	u.evs = nil
	u.evMu.Unlock()

	for _, e := range evs {
		switch e.Type {
		case "stage":
			appendLine(u.hLog, fmt.Sprintf("[%d%%] %s\r\n", e.Pct, e.Stage))
			pSendMessage.Call(uintptr(u.hProgress), pbmSetPos, uintptr(e.Pct), 0)
			setText(u.hStatus, e.Stage)
		case "log":
			appendLine(u.hLog, e.Text+"\r\n")
		case "progress":
			pSendMessage.Call(uintptr(u.hProgress), pbmSetPos, uintptr(e.Pct), 0)
			if e.Text != "" {
				setText(u.hStatus, e.Text)
			}
		case "error":
			appendLine(u.hLog, "错误："+e.Text+"\r\n")
			u.finish(false, e.Text)
		case "done":
			appendLine(u.hLog, "=== 安装完成 ===\r\n")
			u.finish(true, "安装完成，双击目录里的 start.bat 开服")
		}
	}
	scrollBottom(u.hLog)
}

func (u *sui) finish(ok bool, msg string) {
	u.busy = false
	enable(u.hInstall, true)
	setText(u.hStatus, msg)
	if ok {
		u.installed = true
		pSendMessage.Call(uintptr(u.hProgress), pbmSetPos, 100, 0)
		if ask(u.hwnd, "装好了", msg+"\n\n现在打开安装目录吗？") {
			openPath(getText(u.hDir))
		}
	}
}

func wndProcSetup(hwnd syscall.Handle, msg uint32, wParam, lParam uintptr) uintptr {
	u := gSui
	switch msg {
	case wmClose:
		if u != nil && u.busy {
			if !ask(hwnd, "正在安装", "安装还没结束，现在关掉会中断。确定关闭？") {
				return 0
			}
		}
		pDestroyWindow.Call(uintptr(hwnd))
		return 0
	case wmDestroy:
		quit()
		return 0
	case wmCommand:
		if u == nil {
			break
		}
		id := int(uint16(wParam & 0xFFFF))
		code := int(uint16((wParam >> 16) & 0xFFFF))
		switch id {
		case idBrowse:
			if d := browseDir(u.hwnd, "选择服务端安装目录"); d != "" {
				setText(u.hDir, d)
			}
			return 0
		case idInstall:
			if code == 0 {
				u.install()
			}
			return 0
		case idRefresh:
			if code == 0 && !u.busy {
				appendLine(u.hLog, "重新读取版本列表…\r\n")
				u.startFetch(comboText(u.hCbMC))
			}
			return 0
		case idCbMC, idCbLoadVer:
			if code == 1 { // CBN_SELCHANGE
				u.recompat()
			}
			return 0
		case idChkHam, idChkApi:
			return 0
		case idRadQuilt, idRadForge, idRadNeo:
			// 三个都置灰了，正常点不到；万一点到就弹一句再选回 Fabric
			if code == 0 {
				setCheck(u.hRads[0], true)
				msgBox(u.hwnd, "不支持", "HamRadio 只有 Fabric 构件，Quilt / Forge / NeoForge 装不了。", mbIconWarning)
			}
			return 0
		}
	case wmTimer:
		if u != nil {
			fd.mu.Lock()
			rev := fd.rev
			fd.mu.Unlock()
			if rev > u.seenRev {
				u.seenRev = rev
				u.applyFetch()
			}
			u.drainEvents()
		}
		return 0
	}
	r, _, _ := pDefWindowProc.Call(uintptr(hwnd), uintptr(msg), wParam, lParam)
	return r
}

// recompat 在 MC / 加载器版本变化时重算 HamRadio 是否可用。
func (u *sui) recompat() {
	fd.mu.Lock()
	ham, api, java := fd.ham, fd.api, fd.java
	fd.mu.Unlock()
	mc := comboText(u.hCbMC)
	ver := comboText(u.hCbLoadVer)

	// 换了 MC 就重新拉加载器与 API 列表
	if !u.busy {
		u.startFetch(mc)
		return
	}
	if ham == nil {
		return
	}
	reasons, _ := compatOf(ham, mc, "fabric", ver, java.Major, api)
	label := fmt.Sprintf("%s（%s）", ham.Version, ham.Tag)
	if len(reasons) > 0 {
		label = fmt.Sprintf("%s（不可用：%s）", ham.Version, strings.Join(reasons, "；"))
		setCheck(u.hChkHam, false)
		enable(u.hChkHam, false)
	} else {
		enable(u.hChkHam, true)
	}
	comboReset(u.hCbHam)
	comboAdd(u.hCbHam, label)
	comboSet(u.hCbHam, 0)
}

func runSetupUI(s *Setup) {
	initDPI()
	initCommonControls()
	u := &sui{setup: s}
	gSui = u

	// 订阅安装事件，转到 UI 线程统一处理
	go func() {
		ch := s.subscribe()
		for e := range ch {
			u.evMu.Lock()
			u.evs = append(u.evs, e)
			u.evMu.Unlock()
		}
	}()

	u.hwnd = newMainWindow(setupClass, setupTitle, setupWidth, setupHeight, 160, 80, syscall.NewCallback(wndProcSetup))
	if u.hwnd == 0 {
		msgBox(0, "启动失败", "无法创建窗口。", mbIconError)
		os.Exit(1)
	}
	u.build()
	// 默认目录：exe 同级的 server 子目录
	if exe, err := os.Executable(); err == nil {
		setText(u.hDir, filepath.Join(filepath.Dir(exe), "server"))
	}
	pSetTimer.Call(uintptr(u.hwnd), setupTimerID, 300, 0)
	show(u.hwnd)
	runLoop()
}
