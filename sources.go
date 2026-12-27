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
	"crypto/sha1"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	mojangManifest = "https://piston-meta.mojang.com/mc/game/version_manifest_v2.json"
	fabricLoaderAPI = "https://meta.fabricmc.net/v2/versions/loader"
	fabricInstAPI   = "https://meta.fabricmc.net/v2/versions/installer"
	userAgent       = "HamRadioServerSetup/1.0"
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

type VersionEntry struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	URL  string `json:"url"`
}

type Manifest struct {
	Latest struct {
		Release  string `json:"release"`
		Snapshot string `json:"snapshot"`
	} `json:"latest"`
	Versions []VersionEntry `json:"versions"`
}

type VersionDetail struct {
	ID string `json:"id"`
	JavaVersion struct {
		MajorVersion int `json:"majorVersion"`
	} `json:"javaVersion"`
	Downloads struct {
		Server *struct {
			URL  string `json:"url"`
			SHA1 string `json:"sha1"`
			Size int64  `json:"size"`
		} `json:"server"`
	} `json:"downloads"`
}

type fabricLoader struct {
	Loader struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
	} `json:"loader"`
	Intermediary struct {
		Version string `json:"version"`
	} `json:"intermediary"`
}

type fabricInstaller struct {
	Version string `json:"version"`
	URL     string `json:"url"`
	Stable  bool   `json:"stable"`
}

func getJSON(u string, v any) error {
	var lastErr error
	for i := 0; i < 3; i++ {
		req, err := http.NewRequest("GET", u, nil)
		if err != nil {
			return err
		}
		req.Header.Set("User-Agent", userAgent)
		resp, err := httpClient.Do(req)
		if err != nil {
			lastErr = err
			time.Sleep(time.Duration(i+1) * 700 * time.Millisecond)
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		resp.Body.Close()
		if err != nil {
			lastErr = err
			continue
		}
		if resp.StatusCode != 200 {
			lastErr = fmt.Errorf("%s 返回 %d", host(u), resp.StatusCode)
			time.Sleep(time.Duration(i+1) * 700 * time.Millisecond)
			continue
		}
		if err := json.Unmarshal(body, v); err != nil {
			lastErr = fmt.Errorf("%s 返回内容无法解析：%v", host(u), err)
			continue
		}
		return nil
	}
	return lastErr
}

func host(u string) string {
	if p, err := url.Parse(u); err == nil {
		return p.Host
	}
	return u
}

func fetchManifest() (Manifest, error) {
	var m Manifest
	err := getJSON(mojangManifest, &m)
	return m, err
}

func fetchVersionDetail(u string) (VersionDetail, error) {
	var v VersionDetail
	err := getJSON(u, &v)
	return v, err
}

func fetchFabricLoaders(mc string) ([]fabricLoader, error) {
	var out []fabricLoader
	err := getJSON(fabricLoaderAPI+"/"+url.PathEscape(mc), &out)
	return out, err
}

func fetchFabricInstaller() (fabricInstaller, error) {
	var list []fabricInstaller
	if err := getJSON(fabricInstAPI, &list); err != nil {
		return fabricInstaller{}, err
	}
	for _, it := range list {
		if it.Stable {
			return it, nil
		}
	}
	if len(list) == 0 {
		return fabricInstaller{}, errors.New("Fabric 没有可用的安装器版本")
	}
	return list[0], nil
}

// download 带重试、进度和 SHA1 校验；先写 .part 再改名。
func download(u, dst, sha1hex string, prog func(done, total int64)) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0755); err != nil {
		return err
	}
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		lastErr = downloadOnce(u, dst, sha1hex, prog)
		if lastErr == nil {
			return nil
		}
		os.Remove(dst + ".part")
		time.Sleep(time.Duration(attempt+1) * 800 * time.Millisecond)
	}
	return lastErr
}

func downloadOnce(u, dst, sha1hex string, prog func(done, total int64)) error {
	req, err := http.NewRequest("GET", u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return fmt.Errorf("%s 返回 %d", host(u), resp.StatusCode)
	}
	tmp := dst + ".part"
	f, err := os.Create(tmp)
	if err != nil {
		return fmt.Errorf("无法写入 %s：%v", filepath.Dir(dst), err)
	}
	h := sha1.New()
	buf := make([]byte, 256*1024)
	var done int64
	total := resp.ContentLength
	tick := time.Now()
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				f.Close()
				os.Remove(tmp)
				return fmt.Errorf("写入失败：%v", werr)
			}
			h.Write(buf[:n])
			done += int64(n)
			if prog != nil && time.Since(tick) > 120*time.Millisecond {
				prog(done, total)
				tick = time.Now()
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			f.Close()
			os.Remove(tmp)
			return fmt.Errorf("下载中断：%v", err)
		}
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	if prog != nil {
		prog(done, total)
	}
	if sha1hex != "" {
		got := fmt.Sprintf("%x", h.Sum(nil))
		if !strings.EqualFold(got, sha1hex) {
			os.Remove(tmp)
			return fmt.Errorf("SHA1 校验失败（期望 %s，实际 %s），文件可能被改动或下载不完整", sha1hex[:8], got[:8])
		}
	}
	return os.Rename(tmp, dst)
}
