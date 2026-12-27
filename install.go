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
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Event struct {
	Type  string `json:"type"` // stage | log | progress | done | error
	Text  string `json:"text,omitempty"`
	Stage string `json:"stage,omitempty"`
	Pct   int    `json:"pct,omitempty"`
}

type Setup struct {
	mu     sync.Mutex
	busy   bool
	events []Event
	subs   map[chan Event]struct{}
	result map[string]string
}

func newSetup() *Setup {
	return &Setup{subs: map[chan Event]struct{}{}}
}

func (s *Setup) emit(e Event) {
	s.mu.Lock()
	s.events = append(s.events, e)
	if len(s.events) > 4000 {
		s.events = s.events[len(s.events)-4000:]
	}
	subs := make([]chan Event, 0, len(s.subs))
	for c := range s.subs {
		subs = append(subs, c)
	}
	s.mu.Unlock()
	for _, c := range subs {
		select {
		case c <- e:
		default:
		}
	}
}

func (s *Setup) snapshot() []Event {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Event, len(s.events))
	copy(out, s.events)
	return out
}

func (s *Setup) subscribe() chan Event {
	c := make(chan Event, 512)
	s.mu.Lock()
	s.subs[c] = struct{}{}
	s.mu.Unlock()
	return c
}

func (s *Setup) unsubscribe(c chan Event) {
	s.mu.Lock()
	delete(s.subs, c)
	s.mu.Unlock()
	close(c)
}

func (s *Setup) isBusy() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.busy
}

type Options struct {
	Dir           string `json:"dir"`
	MC            string `json:"mc"`
	Loader        string `json:"loader"` // vanilla | fabric
	LoaderVersion string `json:"loaderVersion"`
	MinMB         int    `json:"minMb"`
	MaxMB         int    `json:"maxMb"`
	Port          int    `json:"port"`
	Motd          string `json:"motd"`
	MaxPlayers    int    `json:"maxPlayers"`
	OnlineMode    bool   `json:"onlineMode"`
	Force         bool   `json:"force"`
	CopyPanel     bool   `json:"copyPanel"`
	HamRadio      bool   `json:"hamRadio"`
	FabricAPI     string `json:"fabricApi"`
}

func (o Options) validate() error {
	if strings.TrimSpace(o.Dir) == "" {
		return errors.New("请先选择安装目录")
	}
	if o.MC == "" {
		return errors.New("请先选择 Minecraft 版本")
	}
	switch o.Loader {
	case "vanilla", "fabric":
	default:
		return errors.New("加载器只能是 vanilla 或 fabric")
	}
	if o.Loader != "vanilla" && o.LoaderVersion == "" {
		return fmt.Errorf("%s 需要选一个 loader 版本", o.Loader)
	}
	if o.MaxMB < 1024 {
		o.MaxMB = 2048
	}
	if o.MinMB < 512 {
		o.MinMB = 1024
	}
	if o.MinMB > o.MaxMB {
		o.MinMB = o.MaxMB
	}
	if o.Port <= 0 || o.Port > 65535 {
		return errors.New("端口要在 1 到 65535 之间")
	}
	if o.MaxPlayers <= 0 {
		o.MaxPlayers = 20
	}
	if (o.HamRadio || o.FabricAPI != "") && o.Loader != "fabric" {
		return errors.New("HamRadio 和 Fabric API 都是 Fabric 模组，加载器要选 Fabric")
	}
	return nil
}

// Install 是整套流程，跑在一个 goroutine 里。
func (s *Setup) Install(opt Options) error {
	s.mu.Lock()
	if s.busy {
		s.mu.Unlock()
		return errors.New("已经有一次安装在跑")
	}
	s.busy = true
	s.events = nil
	s.result = nil
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		s.busy = false
		s.mu.Unlock()
	}()

	if err := opt.validate(); err != nil {
		s.emit(Event{Type: "error", Text: err.Error()})
		return err
	}
	dir, err := filepath.Abs(opt.Dir)
	if err != nil {
		s.emit(Event{Type: "error", Text: "目录路径不合法"})
		return err
	}
	opt.Dir = dir

	// 1. 目录检查
	s.emit(Event{Type: "stage", Stage: "检查安装目录", Pct: 3})
	if err := s.checkDir(opt); err != nil {
		s.emit(Event{Type: "error", Text: err.Error()})
		return err
	}
	if err := os.MkdirAll(dir, 0755); err != nil {
		e := fmt.Sprintf("创建目录失败：%v", err)
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}
	if free, total := diskSpace(dir); total > 0 && free < 2<<30 {
		s.emit(Event{Type: "log", Text: fmt.Sprintf("提示：磁盘只剩 %.1f GB，装服务端加存档建议留 3 GB 以上", float64(free)/(1<<30))})
	}

	if portOpen(opt.Port) {
		s.emit(Event{Type: "log", Text: fmt.Sprintf("提示：端口 %d 现在有人占着。装完开始跑之前请确认旧进程已经关掉", opt.Port)})
	}

	// 2. 版本详情与 Java
	s.emit(Event{Type: "stage", Stage: "读取版本信息", Pct: 6})
	man, err := fetchManifest()
	if err != nil {
		e := "连不上 Mojang 版本清单：" + err.Error()
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}
	var entry *VersionEntry
	for i := range man.Versions {
		if man.Versions[i].ID == opt.MC {
			entry = &man.Versions[i]
			break
		}
	}
	if entry == nil {
		e := fmt.Sprintf("版本清单里没有 %s，请刷新列表后重选", opt.MC)
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}
	detail, err := fetchVersionDetail(entry.URL)
	if err != nil {
		e := "读不到该版本的详细清单：" + err.Error()
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}
	needJava := detail.JavaVersion.MajorVersion
	if needJava == 0 {
		needJava = 17
	}
	s.emit(Event{Type: "log", Text: fmt.Sprintf("%s 需要 Java %d", opt.MC, needJava)})

	java := findJava(needJava)
	if java.Path == "" {
		e := fmt.Sprintf("没有找到 Java %d。请先安装 Java %d 再回来（装完点「重新检测」）", needJava, needJava)
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}
	s.emit(Event{Type: "log", Text: "使用 Java：" + java.Path})
	if java.Low {
		e := fmt.Sprintf("找到的 Java 是 %d，%s 需要 %d", java.Major, opt.MC, needJava)
		s.emit(Event{Type: "error", Text: e})
		return errors.New(e)
	}

	// 3. 下载 / 安装
	switch opt.Loader {
	case "vanilla":
		if err := s.installVanilla(opt, detail); err != nil {
			s.emit(Event{Type: "error", Text: err.Error()})
			return err
		}
	case "fabric":
		if err := s.installFabric(opt, java); err != nil {
			s.emit(Event{Type: "error", Text: err.Error()})
			return err
		}
	}

	// 3.5 Mod
	if opt.HamRadio || opt.FabricAPI != "" {
		if err := s.installMods(opt); err != nil {
			s.emit(Event{Type: "error", Text: err.Error()})
			return err
		}
	}

	// 4. 配置文件
	s.emit(Event{Type: "stage", Stage: "写入配置文件", Pct: 88})
	if err := writeServerFiles(opt, java); err != nil {
		s.emit(Event{Type: "error", Text: err.Error()})
		return err
	}

	// 5. 可选：把面板放进目录
	panelCopied := ""
	if opt.CopyPanel {
		if p := findPanelExe(); p != "" {
			dst := filepath.Join(opt.Dir, filepath.Base(p))
			if err := copyFile(p, dst); err == nil {
				panelCopied = filepath.Base(p)
				s.emit(Event{Type: "log", Text: "已把 " + panelCopied + " 放进目录，双击它就能管服务器"})
			} else {
				s.emit(Event{Type: "log", Text: "面板复制失败：" + err.Error()})
			}
		}
	}

	s.emit(Event{Type: "stage", Stage: "完成", Pct: 100})
	res := map[string]string{
		"dir":     opt.Dir,
		"entry":   entryPoint(opt),
		"script":  "start.bat",
		"panel":   panelCopied,
		"mc":      opt.MC,
		"loader":  opt.Loader,
		"java":    java.Path,
		"version": opt.LoaderVersion,
	}
	s.mu.Lock()
	s.result = res
	s.mu.Unlock()
	s.emit(Event{Type: "done"})
	return nil
}

func entryPoint(opt Options) string {
	if opt.Loader == "vanilla" {
		return "server.jar"
	}
	return "fabric-server-launch.jar"
}

func (s *Setup) checkDir(opt Options) error {
	ents, err := os.ReadDir(opt.Dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("读不到目录：%v", err)
	}
	if len(ents) == 0 {
		return nil
	}
	for _, e := range ents {
		n := strings.ToLower(e.Name())
		if n == "server.jar" || n == "fabric-server-launch.jar" {
			if !opt.Force {
				return errors.New("这个目录里已经有一个服务端了。想重新装请勾选「覆盖已有服务端」，或换一个空目录")
			}
			return nil
		}
	}
	if !opt.Force {
		return fmt.Errorf("目录里已有 %d 个文件。为了不弄乱你的东西，换一个空目录，或勾选「覆盖已有服务端」", len(ents))
	}
	return nil
}

func (s *Setup) installVanilla(opt Options, detail VersionDetail) error {
	if detail.Downloads.Server == nil || detail.Downloads.Server.URL == "" {
		return fmt.Errorf("%s 没有提供服务端下载（可能是快照或客户端限定版本）", opt.MC)
	}
	s.emit(Event{Type: "stage", Stage: "下载服务端 server.jar", Pct: 12})
	dst := filepath.Join(opt.Dir, "server.jar")
	err := download(detail.Downloads.Server.URL, dst, detail.Downloads.Server.SHA1, func(done, total int64) {
		s.emit(Event{Type: "progress", Pct: 12 + int(float64(done)/float64(maxInt64(total, 1))*40), Text: mbText(done, total)})
	})
	if err != nil {
		return fmt.Errorf("下载服务端失败：%v", err)
	}
	s.emit(Event{Type: "log", Text: "server.jar 已下载并校验通过"})
	return nil
}

func (s *Setup) installFabric(opt Options, java JavaInfo) error {
	s.emit(Event{Type: "stage", Stage: "下载 Fabric 安装器", Pct: 12})
	inst, err := fetchFabricInstaller()
	if err != nil {
		return fmt.Errorf("取 Fabric 安装器版本失败：%v", err)
	}
	instPath := filepath.Join(opt.Dir, "fabric-installer.jar")
	if err := download(inst.URL, instPath, "", func(done, total int64) {
		s.emit(Event{Type: "progress", Pct: 12 + int(float64(done)/float64(maxInt64(total, 1))*8), Text: mbText(done, total)})
	}); err != nil {
		return fmt.Errorf("下载 Fabric 安装器失败：%v", err)
	}

	s.emit(Event{Type: "stage", Stage: "Fabric 安装器下载依赖", Pct: 22})
	args := []string{"-jar", instPath, "server", "-dir", opt.Dir, "-mcversion", opt.MC, "-loader", opt.LoaderVersion, "-downloadMinecraft"}
	if err := s.runJava(java.Path, args, opt.Dir, 24, 80); err != nil {
		return fmt.Errorf("Fabric 安装器执行失败：%v", err)
	}
	launch := filepath.Join(opt.Dir, "fabric-server-launch.jar")
	if st, err := os.Stat(launch); err != nil || st.Size() == 0 {
		return errors.New("Fabric 安装器跑完了但没生成 fabric-server-launch.jar，可能是 loader 版本和这个游戏版本不兼容")
	}
	s.emit(Event{Type: "log", Text: "fabric-server-launch.jar 已生成"})
	return nil
}

// runJava 跑子进程并把输出逐行转成事件，pctFrom→pctTo 之间推进度。
func (s *Setup) runJava(java string, args []string, dir string, pctFrom, pctTo int) error {
	cmd := exec.Command(java, args...)
	cmd.Dir = dir
	cmd.Env = cleanEnv()
	hideWindow(cmd)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	var wg sync.WaitGroup
	var tailMu sync.Mutex
	var tail []string
	read := func(r interface{ Read([]byte) (int, error) }) {
		defer wg.Done()
		sc := bufio.NewScanner(r)
		sc.Buffer(make([]byte, 0, 64*1024), 512*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			s.emit(Event{Type: "log", Text: line})
			tailMu.Lock()
			tail = append(tail, line)
			if len(tail) > 12 {
				tail = tail[len(tail)-12:]
			}
			tailMu.Unlock()
		}
	}
	wg.Add(2)
	go read(stdout)
	go read(stderr)
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	// 进度条慢慢往前爬，别一动不动
	ticker := time.NewTicker(1200 * time.Millisecond)
	defer ticker.Stop()
	pct := pctFrom
	for {
		select {
		case err := <-done:
			wg.Wait()
			s.emit(Event{Type: "progress", Pct: pctTo, Text: "完成"})
			if err != nil {
				tailMu.Lock()
				lines := append([]string(nil), tail...)
				tailMu.Unlock()
				// 堆栈里的 "at xxx" 没用，留下真正的异常行
				var plain []string
				for _, l := range lines {
					if !strings.HasPrefix(strings.TrimSpace(l), "at ") {
						plain = append(plain, l)
					}
				}
				if len(plain) > 0 {
					lines = plain
				}
				if len(lines) > 2 {
					lines = lines[len(lines)-2:]
				}
				last := strings.Join(lines, " / ")
				hint := failHint(last)
				switch {
				case hint != "" && last != "":
					return fmt.Errorf("%v。%s（安装器输出：%s）", err, hint, last)
				case hint != "":
					return fmt.Errorf("%v。%s", err, hint)
				case last != "":
					return fmt.Errorf("%v（安装器最后输出：%s）", err, last)
				default:
					return err
				}
			}
			return nil
		case <-ticker.C:
			if pct < pctTo-2 {
				pct++
				s.emit(Event{Type: "progress", Pct: pct, Text: "安装器运行中"})
			}
		}
	}
}

// failHint 把安装器输出里常见的失败原因翻成一句人话。
func failHint(text string) string {
	switch {
	case strings.Contains(text, "PKIX") || strings.Contains(text, "certificate_unknown"):
		return "Java 校验下载源的证书没通过，先看系统时间对不对，再排查杀毒软件或公司网络的中间人证书"
	case strings.Contains(text, "UnknownHost") || strings.Contains(text, "Name or service not known"):
		return "Java 解析不了下载源域名，检查网络/DNS"
	case strings.Contains(text, "Connection refused") || strings.Contains(text, "timed out"):
		return "Java 连不上下载源，检查网络或稍后重试"
	case strings.Contains(text, "403"):
		return "下载源返回 403，可能被限流或需要换镜像"
	case strings.Contains(text, "does not exist") || strings.Contains(text, "not found"):
		return "指定的 loader 版本可能不存在，换一个版本再试"
	case strings.Contains(text, "incompatible"):
		return "这个 loader 版本和该游戏版本不兼容，换个 loader 版本"
	}
	return ""
}

// cleanEnv 去掉值为空的代理变量：不少 Java 程序会因为 http_proxy 空值直接崩。
func cleanEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		i := strings.Index(kv, "=")
		if i <= 0 {
			continue
		}
		key, val := kv[:i], kv[i+1:]
		lower := strings.ToLower(key)
		if strings.HasSuffix(lower, "_proxy") && strings.TrimSpace(val) == "" {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func maxInt64(a, b int64) int64 {
	if a <= 0 {
		return b
	}
	return a
}

func mbText(done, total int64) string {
	if total > 0 {
		return fmt.Sprintf("%.1f / %.1f MB", float64(done)/1048576, float64(total)/1048576)
	}
	return fmt.Sprintf("%.1f MB", float64(done)/1048576)
}

func writeServerFiles(opt Options, java JavaInfo) error {
	dir := opt.Dir

	// eula
	if _, err := os.Stat(filepath.Join(dir, "eula.txt")); err == nil {
		_ = os.Rename(filepath.Join(dir, "eula.txt"), filepath.Join(dir, "eula.txt.bak"))
	}
	eula := "# 由 HamRadioServerSetup 生成。设成 true 表示你同意 https://aka.ms/MinecraftEULA\neula=true\n"
	if err := os.WriteFile(filepath.Join(dir, "eula.txt"), []byte(eula), 0644); err != nil {
		return fmt.Errorf("写 eula.txt 失败：%v", err)
	}

	// server.properties：已有的先备份，再写一份完整的
	propsPath := filepath.Join(dir, "server.properties")
	if _, err := os.Stat(propsPath); err == nil {
		_ = os.Rename(propsPath, propsPath+".bak")
	}
	props := buildProps(opt)
	if err := os.WriteFile(propsPath, []byte(props), 0644); err != nil {
		return fmt.Errorf("写 server.properties 失败：%v", err)
	}

	// start.bat（面板直接用它，不能有 pause，否则托管时永远不退出）
	bat := buildStartBat(opt, java)
	if err := os.WriteFile(filepath.Join(dir, "start.bat"), []byte(bat), 0644); err != nil {
		return fmt.Errorf("写 start.bat 失败：%v", err)
	}

	// 双击我.bat（给人用，给面板看的名字里不能带 start/run/启动）
	human := "@echo off\r\nchcp 65001 >nul\r\ntitle 双击启动服务端\r\ncall \"%~dp0start.bat\"\r\necho.\r\necho 服务端已退出，按任意键关闭窗口。\r\npause >nul\r\n"
	if err := os.WriteFile(filepath.Join(dir, "双击我.bat"), []byte(human), 0644); err != nil {
		return fmt.Errorf("写 双击我.bat 失败：%v", err)
	}

	// 安装记录
	rec := fmt.Sprintf(`安装时间：%s
Minecraft：%s
加载器：%s %s
Java：%s
入口：%s
启动脚本：start.bat
端口：%d
内存：%dM - %dM

双击「双击我.bat」直接开服；把 HamRadioPanel.exe 放在本目录双击，可以在浏览器里管理。
`, time.Now().Format("2006-01-02 15:04:05"), opt.MC, opt.Loader, opt.LoaderVersion, java.Path, entryPoint(opt), opt.Port, opt.MinMB, opt.MaxMB)
	os.WriteFile(filepath.Join(dir, "安装记录.txt"), []byte(rec), 0644)

	os.MkdirAll(filepath.Join(dir, "mods"), 0755)
	return nil
}

func buildProps(opt Options) string {
	online := "false"
	if opt.OnlineMode {
		online = "true"
	}
	motd := opt.Motd
	if motd == "" {
		motd = "Minecraft 服务器"
	}
	motd = strings.ReplaceAll(motd, "\n", " ")
	return fmt.Sprintf(`#Minecraft server properties
#由 HamRadioServerSetup 生成
server-port=%d
motd=%s
max-players=%d
online-mode=%s
gamemode=survival
difficulty=normal
pvp=true
level-name=world
view-distance=10
simulation-distance=10
spawn-protection=16
white-list=false
enforce-whitelist=false
enable-command-block=false
allow-flight=false
allow-nether=true
enable-rcon=false
`, opt.Port, motd, opt.MaxPlayers, online)
}

func buildStartBat(opt Options, java JavaInfo) string {
	entry := entryPoint(opt)
	var b strings.Builder
	b.WriteString("@echo off\r\n")
	b.WriteString("chcp 65001 >nul\r\n")
	b.WriteString("title Minecraft 服务端\r\n")
	b.WriteString("cd /d \"%~dp0\"\r\n")
	fmt.Fprintf(&b, "set JAVA=\"%s\"\r\n", java.Path)
	fmt.Fprintf(&b, "\"%%JAVA%%\" -Xms%dM -Xmx%dM -jar %s nogui\r\n", opt.MinMB, opt.MaxMB, entry)
	b.WriteString("echo.\r\n")
	b.WriteString("echo 服务端已退出（退出码 %ERRORLEVEL%）。\r\n")
	return b.String()
}

func findPanelExe() string {
	self, err := os.Executable()
	if err != nil {
		return ""
	}
	dir := filepath.Dir(self)
	for _, name := range []string{"HamRadioPanel.exe", "HamRadioPanel"} {
		p := filepath.Join(dir, name)
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			if strings.EqualFold(filepath.Base(self), name) {
				continue
			}
			return p
		}
	}
	return ""
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".tmp"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	out.Close()
	return os.Rename(tmp, dst)
}

func itoa(n int) string { return strconv.Itoa(n) }
