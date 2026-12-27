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
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const (
	hamRadioAPI    = "https://api.github.com/repos/BA3MCP/HamRadio/releases/latest"
	modrinthAPI    = "https://api.modrinth.com/v2/project/fabric-api/version"
	xTeamRebornDep = "team_reborn_energy"
)

type ghAsset struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	URL  string `json:"browser_download_url"`
}

type ghRelease struct {
	Tag         string    `json:"tag_name"`
	Name        string    `json:"name"`
	PublishedAt string    `json:"published_at"`
	Assets      []ghAsset `json:"assets"`
}

// ModDeps 是 fabric.mod.json 里 declare 出来的依赖，只留用得上的几个。
type ModDeps struct {
	Minecraft    string
	FabricLoader string
	Java         string
	FabricAPI    string
	Extra        []string // 其它依赖，形如 "team_reborn_energy >=5.0.0"
}

// ModMeta 描述一个能直接塞进 mods 的 jar。
type ModMeta struct {
	ID        string
	Version   string
	File      string
	Size      int64
	URL       string
	Tag       string
	Published string
	Deps      ModDeps
	Path      string   // 本地缓存路径
	Bundled   []string // jar 内 META-INF/jars 里自带的 modid，这些依赖不用外放
}

type mrFile struct {
	URL      string `json:"url"`
	Filename string `json:"filename"`
	Size     int64  `json:"size"`
}

type mrVersion struct {
	Version      string   `json:"version_number"`
	GameVersions []string `json:"game_versions"`
	Loaders      []string `json:"loaders"`
	Files        []mrFile `json:"files"`
}

// cacheRoot 放下载好的模组 jar，和 exe 同级。
func cacheRoot() string {
	self, err := os.Executable()
	if err != nil {
		return filepath.Join(os.TempDir(), "hamradio-setup-cache")
	}
	return filepath.Join(filepath.Dir(self), "mods-cache")
}

// metaCache 是 GitHub 发布信息的本地缓存，顺带存 ETag 省配额。
type metaCache struct {
	ETag     string  `json:"etag"`
	Fetched  string  `json:"fetched"`
	Version  string  `json:"version"`
	ID       string  `json:"id"`
	File     string  `json:"file"`
	Size     int64   `json:"size"`
	URL      string  `json:"url"`
	Tag      string  `json:"tag"`
	Publish  string  `json:"published"`
	Minecraft string `json:"minecraft"`
	Loader   string  `json:"loader"`
	Java     string  `json:"java"`
	FabricAPI string `json:"fabricApi"`
	Extra    []string `json:"extra"`
	Bundled  []string `json:"bundled"`
}

func cacheFile() string { return filepath.Join(cacheRoot(), "hamradio-meta.json") }

func readMetaCache() *metaCache {
	body, err := os.ReadFile(cacheFile())
	if err != nil {
		return nil
	}
	var c metaCache
	if json.Unmarshal(body, &c) != nil {
		return nil
	}
	return &c
}

func writeMetaCache(c *metaCache) {
	os.MkdirAll(cacheRoot(), 0755)
	if body, err := json.MarshalIndent(c, "", "  "); err == nil {
		os.WriteFile(cacheFile(), body, 0644)
	}
}

func (c *metaCache) fresh(d time.Duration) bool {
	t, err := time.Parse(time.RFC3339, c.Fetched)
	if err != nil {
		return false
	}
	return time.Since(t) < d
}

func (c *metaCache) toMeta() *ModMeta {
	path := filepath.Join(cacheRoot(), c.File)
	m := &ModMeta{ID: c.ID, Version: c.Version, File: c.File, Size: c.Size, URL: c.URL, Tag: c.Tag, Published: c.Publish, Path: path}
	m.Deps.Minecraft = c.Minecraft
	m.Deps.FabricLoader = c.Loader
	m.Deps.Java = c.Java
	m.Deps.FabricAPI = c.FabricAPI
	m.Deps.Extra = c.Extra
	m.Bundled = c.Bundled
	if st, err := os.Stat(path); err != nil || st.Size() != c.Size {
		m.Path = ""
	}
	return m
}

// fetchHamRadio 取 GitHub 上最新的 HamRadio 发布，顺手读 jar 里的 fabric.mod.json 拿适配声明。
// 有本地缓存走缓存，配额用尽时退到缓存。
func fetchHamRadio() (*ModMeta, error) {
	cached := readMetaCache()
	if cached != nil && cached.fresh(30*time.Minute) && cached.toMeta().Path != "" {
		return cached.toMeta(), nil
	}

	var rel ghRelease
	err := fetchReleaseJSON(&rel, cached)
	if err != nil {
		if cached != nil {
			if m := cached.toMeta(); m.Path != "" {
				return m, nil
			}
		}
		return nil, err
	}
	var asset *ghAsset
	for i := range rel.Assets {
		if strings.HasSuffix(strings.ToLower(rel.Assets[i].Name), ".jar") {
			asset = &rel.Assets[i]
			break
		}
	}
	if asset == nil {
		return nil, errors.New("最新发布里没有 jar 附件")
	}

	dir := cacheRoot()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return nil, fmt.Errorf("建缓存目录失败：%v", err)
	}
	dst := filepath.Join(dir, asset.Name)
	need := true
	if st, err := os.Stat(dst); err == nil && st.Size() == asset.Size {
		need = false
	}
	if need {
		if err := download(asset.URL, dst, "", nil); err != nil {
			return nil, fmt.Errorf("下载 HamRadio 失败：%v", err)
		}
	}

	meta, err := readFabricMod(dst)
	if err != nil {
		return nil, fmt.Errorf("HamRadio 的 jar 读不出依赖声明：%v", err)
	}
	meta.File = asset.Name
	meta.Size = asset.Size
	meta.URL = asset.URL
	meta.Tag = rel.Tag
	meta.Published = rel.PublishedAt
	meta.Path = dst
	writeMetaCache(&metaCache{
		ETag:      lastETag,
		Fetched:   time.Now().Format(time.RFC3339),
		Version:   meta.Version,
		ID:        meta.ID,
		File:      meta.File,
		Size:      meta.Size,
		URL:       meta.URL,
		Tag:       meta.Tag,
		Publish:   meta.Published,
		Minecraft: meta.Deps.Minecraft,
		Loader:    meta.Deps.FabricLoader,
		Java:      meta.Deps.Java,
		FabricAPI: meta.Deps.FabricAPI,
		Extra:     meta.Deps.Extra,
		Bundled:   meta.Bundled,
	})
	return meta, nil
}

// lastETag 记一下最近一次响应带回来的 ETag，供下次条件请求用。
var lastETag string

// fetchReleaseJSON 带 If-None-Match 请求 GitHub，304 时用缓存顶上。
func fetchReleaseJSON(v *ghRelease, cached *metaCache) error {
	req, err := http.NewRequest("GET", hamRadioAPI, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")
	if cached != nil && cached.ETag != "" {
		req.Header.Set("If-None-Match", cached.ETag)
		lastETag = cached.ETag
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("读不到 HamRadio 的最新发布：%v", err)
	}
	defer resp.Body.Close()
	lastETag = resp.Header.Get("ETag")
	switch resp.StatusCode {
	case 304:
		if cached != nil {
			// 没变化，直接把请求当作成功，调用方会用缓存里的版本信息
			v.Tag = cached.Tag
			v.PublishedAt = cached.Publish
			v.Assets = []ghAsset{{Name: cached.File, Size: cached.Size, URL: cached.URL}}
			return nil
		}
		return errors.New("GitHub 说没变化但本地没有缓存")
	case 200:
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return fmt.Errorf("读 GitHub 响应失败：%v", err)
		}
		if err := json.Unmarshal(body, v); err != nil {
			return fmt.Errorf("GitHub 返回内容无法解析：%v", err)
		}
		return nil
	case 403, 429:
		return errors.New("GitHub 接口限流了（每小时 60 次），过一会儿再刷新")
	default:
		return fmt.Errorf("GitHub 返回 %d", resp.StatusCode)
	}
}

// readFabricMod 从一个 jar 里取 fabric.mod.json 的 id、version 和 depends。
func readFabricMod(path string) (*ModMeta, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		if f.Name != "fabric.mod.json" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		body, err := io.ReadAll(io.LimitReader(rc, 1<<20))
		rc.Close()
		if err != nil {
			return nil, err
		}
		var m struct {
			ID      string            `json:"id"`
			Version string            `json:"version"`
			Depends map[string]string `json:"depends"`
		}
		if err := json.Unmarshal(body, &m); err != nil {
			return nil, err
		}
		out := &ModMeta{ID: m.ID, Version: m.Version}
		out.Bundled = nestedModIDs(zr)
		for k, v := range m.Depends {
			switch k {
			case "minecraft":
				out.Deps.Minecraft = v
			case "fabricloader":
				out.Deps.FabricLoader = v
			case "java":
				out.Deps.Java = v
			case "fabric-api", "fabric":
				out.Deps.FabricAPI = v
			default:
				if k == "fabricloader" || k == "minecraft" || k == "java" {
					continue
				}
				out.Deps.Extra = append(out.Deps.Extra, k+" "+v)
			}
		}
		return out, nil
	}
	return nil, errors.New("jar 里没有 fabric.mod.json")
}

// nestedModIDs 读 jar 里 META-INF/jars/*.jar 自带的 modid，用来判断依赖是否已经随包带上。
func nestedModIDs(zr *zip.ReadCloser) []string {
	var ids []string
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "META-INF/jars/") || !strings.HasSuffix(strings.ToLower(f.Name), ".jar") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(rc, 16<<20))
		rc.Close()
		if err != nil {
			continue
		}
		inner, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			continue
		}
		for _, in := range inner.File {
			if in.Name != "fabric.mod.json" {
				continue
			}
			ic, err := in.Open()
			if err != nil {
				continue
			}
			b, err := io.ReadAll(io.LimitReader(ic, 1<<20))
			ic.Close()
			if err != nil {
				continue
			}
			var m struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(b, &m) == nil && m.ID != "" {
				ids = append(ids, m.ID)
			}
			break
		}
	}
	return ids
}

// fetchFabricAPI 从 Modrinth 取指定游戏版本可用的 Fabric API 版本，新的在前。
func fetchFabricAPI(mc string) ([]mrVersion, error) {
	q := modrinthAPI + "?game_versions=%5B%22" + urlQueryEscape(mc) + "%22%5D&loaders=%5B%22fabric%22%5D"
	var list []mrVersion
	if err := getJSON(q, &list); err != nil {
		return nil, fmt.Errorf("读不到 Fabric API 的版本列表：%v", err)
	}
	return list, nil
}

func urlQueryEscape(s string) string {
	r := strings.NewReplacer(" ", "%20", "\"", "%22", "[", "%5B", "]", "%5D")
	return r.Replace(s)
}

// ---- 版本比较与区间判断（够用就行，只处理 fabric 常用写法） ----

func verParts(v string) []int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	fields := strings.Split(v, ".")
	out := make([]int, 0, 4)
	for _, f := range fields {
		n, _ := strconv.Atoi(strings.TrimSpace(f))
		out = append(out, n)
	}
	return out
}

func verCompare(a, b string) int {
	pa, pb := verParts(a), verParts(b)
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		var x, y int
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return 0
}

// bumpTilde 把 26.2 变成 26.3、0.161.0 变成 0.162.0。
func bumpTilde(v string) string {
	p := verParts(v)
	if len(p) >= 3 {
		return fmt.Sprintf("%d.%d.%d", p[0], p[1]+1, 0)
	}
	if len(p) == 2 {
		return fmt.Sprintf("%d.%d", p[0], p[1]+1)
	}
	if len(p) == 1 {
		return fmt.Sprintf("%d", p[0]+1)
	}
	return v
}

// satRange 判断 ver 是否满足 one 条区间表达式，支持 "*"、">=x"、"<=x"、">x"、"<x"、"~x"、"=x"、精确值，空格分隔多条。
func satRange(expr, ver string) bool {
	expr = strings.TrimSpace(expr)
	if expr == "" || expr == "*" {
		return true
	}
	for _, tok := range strings.Fields(expr) {
		op := ""
		for _, p := range []string{">=", "<=", "~", ">", "<", "="} {
			if strings.HasPrefix(tok, p) {
				op = p
				tok = strings.TrimSpace(strings.TrimPrefix(tok, p))
				break
			}
		}
		c := verCompare(ver, tok)
		ok := false
		switch op {
		case ">=":
			ok = c >= 0
		case "<=":
			ok = c <= 0
		case ">":
			ok = c > 0
		case "<":
			ok = c < 0
		case "~":
			ok = c >= 0 && verCompare(ver, bumpTilde(tok)) < 0
		default:
			ok = c == 0
		}
		if !ok {
			return false
		}
	}
	return true
}

// compatOf 按已选的 MC / loader / Java 算 HamRadio 能不能用，并挑一个满足要求的 Fabric API。
func compatOf(m *ModMeta, mc, loader, loaderVer string, javaMajor int, apiList []mrVersion) (reasons []string, api *mrVersion) {
	if m == nil {
		return nil, nil
	}
	if loader != "fabric" {
		return []string{"HamRadio 是 Fabric 模组，当前加载器不是 Fabric"}, nil
	}
	if m.Deps.Minecraft != "" && !satRange(m.Deps.Minecraft, mc) {
		reasons = append(reasons, fmt.Sprintf("只支持 Minecraft %s，当前选的是 %s", m.Deps.Minecraft, mc))
	}
	if m.Deps.FabricLoader != "" && loaderVer != "" && !satRange(m.Deps.FabricLoader, loaderVer) {
		reasons = append(reasons, fmt.Sprintf("需要 Fabric Loader %s，当前是 %s", m.Deps.FabricLoader, loaderVer))
	}
	if m.Deps.Java != "" && javaMajor > 0 && !satRange(m.Deps.Java, strconv.Itoa(javaMajor)) {
		reasons = append(reasons, fmt.Sprintf("需要 Java %s，检测到 %d", m.Deps.Java, javaMajor))
	}
	for _, v := range apiList {
		if m.Deps.FabricAPI != "" && !satRange(m.Deps.FabricAPI, v.Version) {
			continue
		}
		vv := v
		api = &vv
		break
	}
	if m.Deps.FabricAPI != "" && api == nil {
		reasons = append(reasons, fmt.Sprintf("需要 Fabric API %s，但 %s 没有对应版本", m.Deps.FabricAPI, mc))
	}
	if reasons == nil {
		reasons = []string{}
	}
	return reasons, api
}

func pickFile(v mrVersion) (mrFile, bool) {
	if len(v.Files) == 0 {
		return mrFile{}, false
	}
	return v.Files[0], true
}

// ensureModFile 确保 jar 已经在缓存里，返回本地路径。
func ensureModFile(u, name string, size int64) (string, error) {
	dir := cacheRoot()
	if err := os.MkdirAll(dir, 0755); err != nil {
		return "", err
	}
	dst := filepath.Join(dir, name)
	if st, err := os.Stat(dst); err == nil && (size <= 0 || st.Size() == size) {
		return dst, nil
	}
	if err := download(u, dst, "", nil); err != nil {
		return "", err
	}
	return dst, nil
}

// missingDeps 列出 jar 没自带、也不是 loader 提供的额外依赖。
func missingDeps(m *ModMeta) []string {
	var out []string
	for _, d := range m.Deps.Extra {
		id := strings.Fields(d)[0]
		if inList(m.Bundled, id) {
			continue
		}
		out = append(out, d)
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func inList(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func humanSize(n int64) string {
	if n >= 1<<20 {
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	}
	if n >= 1<<10 {
		return fmt.Sprintf("%.0f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d B", n)
}

func humanDate(iso string) string {
	t, err := time.Parse(time.RFC3339, iso)
	if err != nil {
		return iso
	}
	return t.Format("2006-01-02")
}

// installMods 把选中的 Mod 放进服务端 mods 目录。
func (s *Setup) installMods(opt Options) error {
	modsDir := filepath.Join(opt.Dir, "mods")
	if err := os.MkdirAll(modsDir, 0755); err != nil {
		return fmt.Errorf("建 mods 目录失败：%v", err)
	}

	if opt.HamRadio {
		s.emit(Event{Type: "stage", Stage: "下载 HamRadio", Pct: 90})
		meta, err := fetchHamRadio()
		if err != nil {
			return err
		}
		dst := filepath.Join(modsDir, meta.File)
		if err := copyFile(meta.Path, dst); err != nil {
			return fmt.Errorf("把 HamRadio 放进 mods 失败：%v", err)
		}
		s.emit(Event{Type: "log", Text: fmt.Sprintf("HamRadio %s（%s，发布于 %s）已放进 mods", meta.Version, humanSize(meta.Size), humanDate(meta.Published))})

		if len(meta.Deps.Extra) > 0 {
			var miss []string
			for _, d := range meta.Deps.Extra {
				parts := strings.Fields(d)
				id := parts[0]
				if inList(meta.Bundled, id) || modIDExists(modsDir, id) {
					continue
				}
				miss = append(miss, d)
			}
			if len(miss) > 0 {
				s.emit(Event{Type: "log", Text: "注意：HamRadio 还声明了这些依赖，它们不在本工具的分发范围内，缺了服务端会启动报错：" + strings.Join(miss, "、")})
			}
		}
	}

	if opt.FabricAPI != "" {
		s.emit(Event{Type: "stage", Stage: "下载 Fabric API", Pct: 94})
		list, err := fetchFabricAPI(opt.MC)
		if err != nil {
			return err
		}
		var hit *mrVersion
		for i := range list {
			if list[i].Version == opt.FabricAPI {
				hit = &list[i]
				break
			}
		}
		if hit == nil {
			return fmt.Errorf("Fabric API %s 不在 %s 的可用列表里，刷新一下再选", opt.FabricAPI, opt.MC)
		}
		f, ok := pickFile(*hit)
		if !ok {
			return errors.New("这个 Fabric API 版本没有可下载文件")
		}
		local, err := ensureModFile(f.URL, f.Filename, f.Size)
		if err != nil {
			return fmt.Errorf("下载 Fabric API 失败：%v", err)
		}
		if err := copyFile(local, filepath.Join(modsDir, f.Filename)); err != nil {
			return fmt.Errorf("把 Fabric API 放进 mods 失败：%v", err)
		}
		s.emit(Event{Type: "log", Text: "Fabric API " + hit.Version + " 已放进 mods（" + humanSize(f.Size) + "）"})
	}

	return nil
}

// modIDExists 看 mods 里有没有某个 modid 的 jar（读 jar 里的 fabric.mod.json）。
func modIDExists(dir, id string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := strings.ToLower(e.Name())
		if !strings.HasSuffix(name, ".jar") {
			continue
		}
		m, err := readFabricMod(filepath.Join(dir, e.Name()))
		if err != nil {
			continue
		}
		if m.ID == id {
			return true
		}
	}
	return false
}
