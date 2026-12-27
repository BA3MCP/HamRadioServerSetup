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
	_ "embed"
	"encoding/json"
	"flag"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

const setupVer = "1.1.0"

//go:embed web/index.html
var indexHTML []byte

func main() {
	port := flag.Int("port", 8630, "面板端口")
	noBrowser := flag.Bool("nobrowser", false, "启动后不自动开浏览器")
	flag.Parse()

	self, _ := os.Executable()
	base := filepath.Dir(self)
	if f, err := os.OpenFile(filepath.Join(base, "setup.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644); err == nil {
		log.SetOutput(f)
		log.SetFlags(log.LstdFlags)
	}

	setup := newSetup()
	a := &api{setup: setup}

	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(*port))
	if err != nil {
		// 端口被占：可能已经开着一个，直接打开它
		for i := 0; i < 5; i++ {
			p := *port + i
			if u, ok := probeSelf(p); ok {
				if !*noBrowser {
					openBrowser(u)
				}
				return
			}
		}
		if !*noBrowser && probePort(*port) {
			openBrowser("http://127.0.0.1:" + strconv.Itoa(*port))
			return
		}
		log.Println("端口被占用，无法启动")
		alert("8630 前后的端口都被别的程序占了，安装器没能启动。\n\n可以用参数换个端口再开：\nHamRadioServerSetup.exe -port 8631")
		os.Exit(1)
	}

	url := "http://127.0.0.1:" + strconv.Itoa(*port)
	log.Println("HamRadioServerSetup 已启动：" + url)
	srv := &http.Server{Handler: a.routes(), ReadHeaderTimeout: 10 * time.Second}
	if !*noBrowser {
		go func() {
			time.Sleep(500 * time.Millisecond)
			openBrowser(url)
		}()
	}
	if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
		log.Println("服务退出：", err)
	}
}

func probeSelf(port int) (string, bool) {
	c := &http.Client{Timeout: 600 * time.Millisecond}
	resp, err := c.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/api/ping")
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()
	var body struct {
		App string `json:"app"`
	}
	if json.NewDecoder(resp.Body).Decode(&body) != nil || body.App != "HamRadioServerSetup" {
		return "", false
	}
	return "http://127.0.0.1:" + strconv.Itoa(port), true
}

func probePort(port int) bool {
	c, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 300*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}
