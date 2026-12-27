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
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type api struct {
	setup *Setup
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": msg})
}

func (a *api) routes() http.Handler {
	mux := http.NewServeMux()

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})

	mux.HandleFunc("/api/ping", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true, "app": "HamRadioServerSetup", "ver": setupVer})
	})

	mux.HandleFunc("/api/versions", func(w http.ResponseWriter, r *http.Request) {
		m, err := fetchManifest()
		if err != nil {
			fail(w, 502, "连不上 Mojang 版本清单："+err.Error())
			return
		}
		type out struct {
			ID   string `json:"id"`
			Type string `json:"type"`
			URL  string `json:"url"`
		}
		list := make([]out, 0, len(m.Versions))
		for _, v := range m.Versions {
			list = append(list, out{ID: v.ID, Type: v.Type, URL: v.URL})
		}
		writeJSON(w, map[string]any{"ok": true, "latest": m.Latest, "versions": list})
	})

	mux.HandleFunc("/api/loaders", func(w http.ResponseWriter, r *http.Request) {
		mc := r.URL.Query().Get("mc")
		if mc == "" {
			fail(w, 400, "缺少 mc 参数")
			return
		}
		res := map[string]any{"ok": true, "fabric": []any{}, "warn": ""}
		if fl, err := fetchFabricLoaders(mc); err == nil {
			items := make([]map[string]any, 0, len(fl))
			for _, f := range fl {
				items = append(items, map[string]any{"version": f.Loader.Version, "stable": f.Loader.Stable})
			}
			res["fabric"] = items
		} else {
			res["warn"] = "Fabric 元数据读取失败：" + err.Error()
		}
		writeJSON(w, res)
	})

	// /api/mods：查最新 HamRadio 与当前 MC 可用的 Fabric API，并算适配
	mux.HandleFunc("/api/mods", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		mc := q.Get("mc")
		loader := q.Get("loader")
		loaderVer := q.Get("loaderVersion")
		javaMajor := 0
		if info := findJava(0); info.Path != "" {
			javaMajor = info.Major
		}

		res := map[string]any{"ok": true}
		var apiList []mrVersion
		apiErr := ""
		if mc != "" && loader == "fabric" {
			if l, err := fetchFabricAPI(mc); err == nil {
				apiList = l
			} else {
				apiErr = err.Error()
			}
		}

		// Fabric API 列表（最新的在前）
		apiItems := make([]map[string]any, 0, 6)
		for i, v := range apiList {
			if i >= 12 {
				break
			}
			f, ok := pickFile(v)
			if !ok {
				continue
			}
			apiItems = append(apiItems, map[string]any{
				"version":  v.Version,
				"filename": f.Filename,
				"size":     f.Size,
				"sizeText": humanSize(f.Size),
			})
		}
		res["fabricApi"] = apiItems
		res["fabricApiWarn"] = apiErr

		// HamRadio 最新版
		hr, err := fetchHamRadio()
		if err != nil {
			res["hamradio"] = map[string]any{"ok": false, "error": err.Error()}
			writeJSON(w, res)
			return
		}
		reasons, api := compatOf(hr, mc, loader, loaderVer, javaMajor, apiList)
		usable := loader == "fabric" && len(reasons) == 0
		hrOut := map[string]any{
			"ok":         usable,
			"id":         hr.ID,
			"version":    hr.Version,
			"tag":        hr.Tag,
			"published":  humanDate(hr.Published),
			"size":       hr.Size,
			"sizeText":   humanSize(hr.Size),
			"mcRange":    hr.Deps.Minecraft,
			"loaderRange": hr.Deps.FabricLoader,
			"javaRange":  hr.Deps.Java,
			"apiRange":   hr.Deps.FabricAPI,
			"reasons":    reasons,
			"missing":    missingDeps(hr),
		}
		if api != nil {
			hrOut["suggestApi"] = api.Version
		}
		res["hamradio"] = hrOut
		writeJSON(w, res)
	})

	mux.HandleFunc("/api/env", func(w http.ResponseWriter, r *http.Request) {
		need := 25
		if s := r.URL.Query().Get("need"); s != "" {
			fmt.Sscanf(s, "%d", &need)
		}
		info := findJava(need)
		self, _ := os.Executable()
		writeJSON(w, map[string]any{
			"ok":        true,
			"java":      info,
			"need":      need,
			"base":      filepath.Dir(self),
			"panel":     findPanelExe(),
			"isWindows": isWindows(),
			"home":      userHome(),
		})
	})

	mux.HandleFunc("/api/browse", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if p == "" {
			p = userHome()
		}
		p = filepath.Clean(p)
		ents, err := os.ReadDir(p)
		if err != nil {
			fail(w, 400, "读不到这个目录："+err.Error())
			return
		}
		dirs := []string{}
		for _, e := range ents {
			if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
				dirs = append(dirs, e.Name())
			}
		}
		writeJSON(w, map[string]any{"ok": true, "path": p, "parent": filepath.Dir(p), "dirs": dirs})
	})

	mux.HandleFunc("/api/pickdir", func(w http.ResponseWriter, r *http.Request) {
		if !isWindows() {
			fail(w, 400, "只有 Windows 才弹目录选择框，手动填路径吧")
			return
		}
		ps := `Add-Type -AssemblyName System.Windows.Forms;` +
			`$f=New-Object System.Windows.Forms.FolderBrowserDialog;` +
			`$f.Description='选择服务端安装目录';` +
			`$f.ShowNewFolderButton=$true;` +
			`if($f.ShowDialog() -eq 'OK'){Write-Output $f.SelectedPath}`
		out, err := exec.Command("powershell", "-NoProfile", "-STA", "-Command", ps).Output()
		if err != nil {
			fail(w, 400, "打开选择框失败："+err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true, "path": strings.TrimSpace(string(out))})
	})

	mux.HandleFunc("/api/install", func(w http.ResponseWriter, r *http.Request) {
		if a.setup.isBusy() {
			fail(w, 400, "已经在安装了，等这次跑完")
			return
		}
		var opt Options
		if err := json.NewDecoder(r.Body).Decode(&opt); err != nil {
			fail(w, 400, "请求格式不对")
			return
		}
		go a.setup.Install(opt)
		writeJSON(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/events", func(w http.ResponseWriter, r *http.Request) {
		fl, ok := w.(http.Flusher)
		if !ok {
			fail(w, 500, "不支持流式输出")
			return
		}
		w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
		w.Header().Set("Cache-Control", "no-cache")
		ch := a.setup.subscribe()
		defer a.setup.unsubscribe(ch)
		for _, e := range a.setup.snapshot() {
			b, _ := json.Marshal(e)
			fmt.Fprintf(w, "data: %s\n\n", b)
		}
		fl.Flush()
		hb := time.NewTicker(20 * time.Second)
		defer hb.Stop()
		for {
			select {
			case <-r.Context().Done():
				return
			case <-hb.C:
				fmt.Fprint(w, ": ping\n\n")
				fl.Flush()
			case e, open := <-ch:
				if !open {
					return
				}
				b, _ := json.Marshal(e)
				fmt.Fprintf(w, "data: %s\n\n", b)
				fl.Flush()
			}
		}
	})

	mux.HandleFunc("/api/result", func(w http.ResponseWriter, r *http.Request) {
		a.setup.mu.Lock()
		res := a.setup.result
		busy := a.setup.busy
		a.setup.mu.Unlock()
		writeJSON(w, map[string]any{"ok": true, "busy": busy, "result": res})
	})

	mux.HandleFunc("/api/open", func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Query().Get("path")
		if p == "" {
			fail(w, 400, "缺少路径")
			return
		}
		if err := openFolder(p); err != nil {
			fail(w, 400, err.Error())
			return
		}
		writeJSON(w, map[string]any{"ok": true})
	})

	mux.HandleFunc("/api/exit", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, map[string]any{"ok": true})
		go func() {
			time.Sleep(300 * time.Millisecond)
			os.Exit(0)
		}()
	})

	return mux
}

func userHome() string {
	if h, err := os.UserHomeDir(); err == nil {
		return h
	}
	return "."
}
