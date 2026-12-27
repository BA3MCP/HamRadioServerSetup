//go:build !windows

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
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"
)

func isWindows() bool { return false }

func diskSpace(dir string) (int64, int64) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(dir, &st); err != nil {
		return 0, 0
	}
	return int64(st.Bavail) * int64(st.Bsize), int64(st.Blocks) * int64(st.Bsize)
}

func javaFromRegistry() []string { return nil }

func javaDirs() []string {
	var out []string
	globs := []string{
		"/usr/lib/jvm/*/bin/java",
		"/opt/java/*/bin/java",
		"/Library/Java/JavaVirtualMachines/*/Contents/Home/bin/java",
	}
	if home, err := os.UserHomeDir(); err == nil {
		globs = append(globs, filepath.Join(home, ".minecraft/runtime/*/*/bin/java"))
	}
	for _, g := range globs {
		if m, err := filepath.Glob(g); err == nil {
			out = append(out, m...)
		}
	}
	return out
}

func hideWindow(cmd *exec.Cmd) {}

func openBrowser(url string) {
	exec.Command("xdg-open", url).Start()
}

func openFolder(p string) error {
	return exec.Command("xdg-open", p).Start()
}

func portOpen(p int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(p), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// alert 在没有图形界面时直接打印。
func alert(msg string) { fmt.Println(msg) }
