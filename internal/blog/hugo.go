package blog

import (
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

//go:embed templates/*.html
var templates embed.FS

type Site struct {
	manifest    map[string]string
	Dir, Prefix string
	Files       int
}
type Draft struct{ Name, Text string }
type Generator interface {
	Build(context.Context, Project, *Draft) (Site, error)
}
type Hugo struct{ Data, Binary string }

func run(ctx context.Context, dir, bin string, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	quiet(cmd)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	var out, stderr strings.Builder
	cmd.Stdout = &out
	cmd.Stderr = &stderr
	if e := cmd.Run(); e != nil {
		return "", fmt.Errorf("%s: %w\n%s%s", filepath.Base(bin), e, stderr.String(), out.String())
	}
	return strings.TrimSpace(out.String()), nil
}
func Output(data string) (string, error) {
	b, err := os.ReadFile(filepath.Join(data, "last.txt"))
	if err != nil {
		return "", err
	}
	out := string(b)
	if !filepath.IsAbs(out) || filepath.Base(out) != "public" || filepath.Dir(filepath.Dir(out)) != filepath.Join(data, "builds") {
		return "", errors.New("找不到已构建的站点")
	}
	_, err = os.Stat(filepath.Join(out, "index.html"))
	return out, err
}
func (h Hugo) Build(ctx context.Context, p Project, draft *Draft) (Site, error) {
	var site Site
	if err := p.Validate(h.Data); err != nil {
		return site, err
	}
	base, e := p.URL()
	if e != nil {
		return site, e
	}
	u, _ := url.Parse(base)
	site.Prefix = u.Path
	pages := map[string]bool{}
	for _, name := range p.Selected {
		pages[name] = true
	}
	if draft != nil {
		pages[draft.Name] = true
	}
	if len(pages) == 0 {
		return site, errors.New("请先勾选要构建的文章")
	}
	if strings.TrimSpace(p.Title) == "" {
		return site, errors.New("请填写网站标题")
	}
	work := filepath.Join(h.Data, "builds")
	if e = os.MkdirAll(work, 0700); e != nil {
		return site, e
	}
	root, e := os.MkdirTemp(work, "site-")
	if e != nil {
		return site, e
	}
	success := false
	defer func() {
		if !success {
			os.RemoveAll(root)
		}
	}()
	site.Dir = filepath.Join(root, "public")
	r := renderer{p, site.Prefix, filepath.Join(root, "static", "media"), pages}
	layouts := filepath.Join(root, "layouts")
	posts := filepath.Join(root, "content", "posts")
	for _, dir := range []string{r.media, layouts, posts} {
		if e = os.MkdirAll(dir, 0700); e != nil {
			return site, e
		}
	}
	for _, name := range []string{"baseof.html", "home.html", "page.html"} {
		b, err := templates.ReadFile("templates/" + name)
		if err != nil {
			return site, err
		}
		if e = os.WriteFile(filepath.Join(layouts, name), b, 0600); e != nil {
			return site, e
		}
	}
	conf, _ := json.Marshal(map[string]any{"title": p.Title, "baseURL": base, "languageCode": "zh-CN", "disableKinds": []string{"taxonomy", "term", "section", "RSS", "sitemap"}, "params": map[string]bool{"night": p.Theme == "夜航"}})
	if e = os.WriteFile(filepath.Join(root, "hugo.json"), conf, 0600); e != nil {
		return site, e
	}
	for name := range pages {
		doc, err := p.Read(name)
		if err != nil {
			return site, err
		}
		editing := draft != nil && name == draft.Name
		if editing {
			doc.Text = draft.Text
		}
		a, err := parse(name, doc.Text)
		if err != nil {
			return site, fmt.Errorf("%s：%w", name, err)
		}
		if a.draft && !editing {
			return site, fmt.Errorf("%s 是草稿或私密文章，请取消勾选", name)
		}
		content, err := r.html(name, a)
		if err != nil {
			return site, fmt.Errorf("%s：%w", name, err)
		}
		meta, _ := json.Marshal(map[string]string{"title": a.title})
		if err = os.WriteFile(filepath.Join(posts, ID(name)+".html"), []byte(string(meta)+"\n"+content), 0600); err != nil {
			return site, err
		}
	}
	if _, err := run(ctx, root, h.Binary, "--config", "hugo.json", "--noBuildLock"); err != nil {
		return site, err
	}
	for name := range pages {
		if _, err := os.Stat(filepath.Join(site.Dir, Post(name), "index.html")); err != nil {
			return site, err
		}
	}
	if _, e = os.Stat(filepath.Join(site.Dir, "index.html")); e != nil {
		return site, e
	}
	if e = os.WriteFile(filepath.Join(site.Dir, ".nojekyll"), nil, 0600); e != nil {
		return site, e
	}
	files, e := snapshot(site.Dir)
	if e != nil {
		return site, e
	}
	site.Files = len(files)
	site.manifest = files
	if draft == nil {
		if e = Atomic(filepath.Join(h.Data, "last.txt"), []byte(site.Dir)); e != nil {
			return site, e
		}
	}
	success = true
	return site, nil
}
