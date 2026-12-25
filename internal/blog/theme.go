package blog

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

type Theme struct{ ID, Name, URL, Revision string }

var repoLink = regexp.MustCompile("^https://github[.]com/([A-Za-z0-9][A-Za-z0-9-]*/[A-Za-z0-9_][A-Za-z0-9._-]*)(?:/tree/([A-Za-z0-9_][A-Za-z0-9._-]*))?/?$")

func themeSource(link string) (string, string, error) {
	m := repoLink.FindStringSubmatch(strings.TrimSpace(link))
	if m == nil {
		return "", "", errors.New("请粘贴公开 GitHub 仓库地址，可带 /tree/版本号")
	}
	repo := strings.TrimSuffix(m[1], ".git")
	ref := m[2]
	if ref == "" {
		ref = "HEAD"
	}
	return repo, "https://codeload.github.com/" + repo + "/zip/" + ref, nil
}
func Themes(data string) []Theme {
	items := []Theme{}
	files, _ := filepath.Glob(filepath.Join(data, "themes", "*.json"))
	for _, file := range files {
		b, e := os.ReadFile(file)
		var t Theme
		if e == nil && json.Unmarshal(b, &t) == nil && filepath.Base(file) == t.ID+".json" {
			items = append(items, t)
		}
	}
	return items
}
func Install(ctx context.Context, data, link string) (Theme, error) {
	repo, endpoint, e := themeSource(link)
	if e != nil {
		return Theme{}, e
	}
	req, e := http.NewRequestWithContext(ctx, "GET", endpoint, nil)
	if e != nil {
		return Theme{}, e
	}
	client := http.Client{Timeout: 90 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, e := client.Do(req)
	if e != nil {
		return Theme{}, e
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return Theme{}, fmt.Errorf("主题下载失败 %s，请确认仓库或版本对外公开", resp.Status)
	}
	const limit = 40 << 20
	b, e := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if e != nil {
		return Theme{}, e
	}
	if len(b) > limit {
		return Theme{}, errors.New("主题压缩包超过 40 MiB")
	}
	return storeTheme(data, repo, link, b)
}
func storeTheme(data, repo, link string, b []byte) (Theme, error) {
	ar, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return Theme{}, e
	}
	id := ID(string(b))
	tmp, e := os.MkdirTemp("", "sbbs-theme-")
	if e != nil {
		return Theme{}, e
	}
	defer os.RemoveAll(tmp)
	if e = extractTheme(b, tmp); e != nil {
		return Theme{}, e
	}
	t := Theme{id, repo, link, ar.Comment}
	meta, _ := json.Marshal(t)
	base := filepath.Join(data, "themes", id)
	if e = Atomic(base+".zip", b); e != nil {
		return Theme{}, e
	}
	return t, Atomic(base+".json", meta)
}

// Install only theme assets. Do not import the author's site, configuration, modules or build scripts.
func extractTheme(b []byte, dest string) error {
	ar, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if e != nil {
		return e
	}
	if len(ar.File) > 12000 {
		return errors.New("主题文件过多")
	}
	var total uint64
	hasLayout := false
	for _, f := range ar.File {
		if f.FileInfo().IsDir() {
			continue
		}
		_, rel, found := strings.Cut(f.Name, "/")
		if !found || !fs.ValidPath(rel) || !filepath.IsLocal(rel) || strings.ContainsAny(rel, ":\\") || !f.Mode().IsRegular() {
			return errors.New("主题包含不安全路径或链接")
		}
		parts := strings.Split(rel, "/")
		if rel != "config/_default/params.toml" && (len(parts) < 2 || !slices.Contains([]string{"layouts", "assets", "static", "i18n", "data"}, parts[0])) {
			continue
		}
		for _, part := range parts {
			if strings.HasPrefix(part, ".") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
				return fmt.Errorf("主题包含隐藏或异常路径 %s", rel)
			}
		}
		if f.UncompressedSize64 > 128<<20-total {
			return errors.New("主题解压后超过 128 MiB")
		}
		total += f.UncompressedSize64
		if parts[0] == "layouts" && strings.HasSuffix(rel, ".html") {
			hasLayout = true
		}
		file := filepath.Join(dest, rel)
		if e = os.MkdirAll(filepath.Dir(file), 0700); e != nil {
			return e
		}
		src, err := f.Open()
		if err != nil {
			return err
		}
		content, err := io.ReadAll(io.LimitReader(src, int64(f.UncompressedSize64)+1))
		src.Close()
		if err != nil {
			return err
		}
		if err = os.WriteFile(file, content, 0600); err != nil {
			return err
		}
	}
	if !hasLayout {
		return errors.New("仓库根目录没有 Hugo layouts 模板")
	}
	return nil
}

var themeKey = regexp.MustCompile("^[0-9a-f]{24}$")

func (h Hugo) configure(root string, p Project, base string) error {
	cfg := map[string]any{"title": p.Title, "baseURL": base, "locale": "zh-CN", "security": map[string]any{"allowContent": []string{"^text/html$"}}, "disableKinds": []string{"taxonomy", "term", "section", "RSS", "sitemap"}, "params": map[string]bool{"night": p.Theme == "夜航"}}
	if p.Theme == "松间" || p.Theme == "夜航" {
		for _, name := range []string{"baseof.html", "home.html", "page.html"} {
			b, e := templates.ReadFile("templates/" + name)
			if e != nil {
				return e
			}
			if e = os.WriteFile(filepath.Join(root, "layouts", name), b, 0600); e != nil {
				return e
			}
		}
	} else {
		if !themeKey.MatchString(p.Theme) {
			return errors.New("请选择已安装的主题")
		}
		b, e := os.ReadFile(filepath.Join(h.Data, "themes", p.Theme+".zip"))
		if e != nil {
			return e
		}
		if ID(string(b)) != p.Theme {
			return errors.New("主题缓存已损坏，请重新安装")
		}
		if e = extractTheme(b, filepath.Join(root, "themes", "external")); e != nil {
			return e
		}
		cfg["theme"] = "external"
		cfg["disableKinds"] = []string{"RSS", "sitemap"}
		cfg["security"] = map[string]any{"allowContent": []string{"^text/html$"},
			"exec":  map[string]any{"allow": []string{"none"}, "osEnv": []string{"none"}},
			"funcs": map[string]any{"getenv": []string{"none"}},
			"http":  map[string]any{"urls": []string{"none"}, "methods": []string{"none"}},
		}
	}
	b, e := json.Marshal(cfg)
	if e != nil {
		return e
	}
	return os.WriteFile(filepath.Join(root, "hugo.json"), b, 0600)
}
