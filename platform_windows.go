//go:build windows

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

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	kernel32     = syscall.NewLazyDLL("kernel32.dll")
	procDiskFree = kernel32.NewProc("GetDiskFreeSpaceExW")
)

func isWindows() bool { return true }

func diskSpace(dir string) (int64, int64) {
	p, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return 0, 0
	}
	var free, total, avail int64
	r, _, _ := procDiskFree.Call(uintptr(unsafe.Pointer(p)),
		uintptr(unsafe.Pointer(&avail)),
		uintptr(unsafe.Pointer(&total)),
		uintptr(unsafe.Pointer(&free)))
	if r == 0 {
		return 0, 0
	}
	return free, total
}

// javaFromRegistry 从注册表找 JDK 安装目录下的 java.exe。
func javaFromRegistry() []string {
	var out []string
	keys := []string{
		`HKLM\SOFTWARE\JavaSoft\JDK`,
		`HKLM\SOFTWARE\JavaSoft\Java Development Kit`,
		`HKLM\SOFTWARE\Eclipse Adoptium\JDK`,
		`HKLM\SOFTWARE\Microsoft\JDK`,
	}
	for _, root := range keys {
		list := runReg(root)
		for _, ver := range list {
			home := runRegValue(root + `\` + ver, "JavaHome")
			if home != "" {
				out = append(out, filepath.Join(home, "bin", "java.exe"))
			}
		}
	}
	return out
}

func runReg(key string) []string {
	out, err := exec.Command("reg", "query", key).Output()
	if err != nil {
		return nil
	}
	var subs []string
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || !strings.HasPrefix(line, key) {
			continue
		}
		parts := strings.Fields(line)
		if len(parts) > 0 && parts[0] != key {
			subs = append(subs, strings.TrimPrefix(parts[0], key+`\`))
		}
	}
	return subs
}

func runRegValue(key, name string) string {
	c1 := exec.Command("reg", "query", key, "/v", name)
	hideWindow(c1)
	out, err := c1.Output()
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, name) {
			f := strings.Fields(line)
			if len(f) >= 3 {
				return strings.Join(f[2:], " ")
			}
		}
	}
	return ""
}

// javaDirs 扫常见安装位置和启动器自带的运行时。
func javaDirs() []string {
	var out []string
	globs := []string{
		`C:\Program Files\Java\*\bin\java.exe`,
		`C:\Program Files\Eclipse Adoptium\*\bin\java.exe`,
		`C:\Program Files\Microsoft\jdk-*\bin\java.exe`,
		`C:\Program Files\Zulu\*\bin\java.exe`,
		`C:\Program Files\BellSoft\*\bin\java.exe`,
	}
	if la := os.Getenv("LOCALAPPDATA"); la != "" {
		globs = append(globs,
			filepath.Join(la, `Programs\Eclipse Adoptium\*\bin\java.exe`),
			filepath.Join(la, `Programs\Java\*\bin\java.exe`),
			filepath.Join(la, `.minecraft\runtime\*\*\bin\java.exe`),
		)
	}
	for _, g := range globs {
		if m, err := filepath.Glob(g); err == nil {
			out = append(out, m...)
		}
	}
	return out
}

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000 | 0x00000200}
}

func openBrowser(url string) {
	exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}

func openFolder(p string) error {
	return exec.Command("explorer", p).Start()
}

func portOpen(p int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(p), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// alert 在无控制台的情况下弹一个系统消息框。
func alert(msg string) {
	user32 := syscall.NewLazyDLL("user32.dll")
	procMsgBox := user32.NewProc("MessageBoxW")
	t, _ := syscall.UTF16PtrFromString("HamRadioServerSetup")
	c, _ := syscall.UTF16PtrFromString(msg)
	procMsgBox.Call(0, uintptr(unsafe.Pointer(c)), uintptr(unsafe.Pointer(t)), 0x00000040)
}
