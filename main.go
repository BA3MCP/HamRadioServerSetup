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

// 入口：不再监听 8630，也不再开浏览器；直接起一个原生窗口。

import (
	"log"
	"os"
	"path/filepath"
)

const setupVer = "2.0.0"

func main() {
	self, err := os.Executable()
	base := "."
	if err == nil {
		base = filepath.Dir(self)
	}

	// 装完的日志也留一份在 exe 同目录，方便回看
	if f, err := os.OpenFile(filepath.Join(base, "setup.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644); err == nil {
		log.SetOutput(f)
		log.SetFlags(log.LstdFlags)
	}

	if !singleInstance("HamRadioSetupWin32", setupClass, setupTitle) {
		return
	}

	runSetupUI(newSetup())
}
