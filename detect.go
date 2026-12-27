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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type JavaInfo struct {
	Path    string   `json:"path"`
	Major   int      `json:"major"`
	Version string   `json:"version"`
	Low     bool     `json:"low"`
	Need    int      `json:"need"`
	Tried   []string `json:"tried"`
}

func javaMajor(path string) (int, string) {
	c := exec.Command(path, "-version")
	hideWindow(c)
	out, err := c.CombinedOutput()
	if err != nil && len(out) == 0 {
		return 0, ""
	}
	text := string(out)
	ver := ""
	if m := regexp.MustCompile(`version "([^"]+)"`).FindStringSubmatch(text); len(m) > 1 {
		ver = m[1]
	}
	first := ver
	if i := strings.IndexAny(first, ".-+"); i > 0 {
		first = first[:i]
	}
	major, _ := strconv.Atoi(first)
	if major == 1 {
		parts := strings.Split(ver, ".")
		if len(parts) > 1 {
			major, _ = strconv.Atoi(parts[1])
		}
	}
	head := strings.SplitN(strings.TrimSpace(text), "\n", 2)[0]
	return major, head
}

// findJava 找到满足 need 的最高版本；找不到就返回最高但标 Low。
func findJava(need int) JavaInfo {
	info := JavaInfo{Need: need}
	var cands []string
	seen := map[string]bool{}
	add := func(p string) {
		if p == "" {
			return
		}
		p = filepath.Clean(p)
		key := strings.ToLower(p)
		if seen[key] {
			return
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() {
			return
		}
		seen[key] = true
		cands = append(cands, p)
	}
	if jh := os.Getenv("JAVA_HOME"); jh != "" {
		add(filepath.Join(jh, "bin", "java.exe"))
		add(filepath.Join(jh, "bin", "java"))
	}
	for _, p := range javaFromRegistry() {
		add(p)
	}
	add(lookupPATHJava())
	for _, p := range javaDirs() {
		add(p)
	}

	bestPath, bestMajor, bestVer := "", 0, ""
	for _, c := range cands {
		m, v := javaMajor(c)
		if m == 0 {
			continue
		}
		info.Tried = append(info.Tried, c+" ("+itoa(m)+")")
		if m >= need {
			info.Path, info.Major, info.Version = c, m, v
			info.Low = false
			return info
		}
		if m > bestMajor {
			bestPath, bestMajor, bestVer = c, m, v
		}
	}
	if bestPath != "" {
		info.Path, info.Major, info.Version, info.Low = bestPath, bestMajor, bestVer, true
	}
	return info
}

func lookupPATHJava() string {
	name := "where"
	args := []string{"java"}
	if !isWindows() {
		name = "sh"
		args = []string{"-c", "command -v java"}
	}
	out, err := exec.Command(name, args...).Output()
	if err != nil {
		return ""
	}
	line := strings.TrimSpace(strings.SplitN(string(out), "\n", 2)[0])
	return line
}
