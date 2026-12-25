package blog

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const home = "# 新的一天\n\n[下一篇](随笔/日记.md)\n\n![图](a%20b.png)\n\n{{< fake >}}\n\n<script>alert(1)</script>"

func ok(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func check(t *testing.T, v bool, msg string) {
	t.Helper()
	if !v {
		t.Fatal(msg)
	}
}
func put(t *testing.T, file, s string) {
	t.Helper()
	ok(t, os.MkdirAll(filepath.Dir(file), 0700))
	ok(t, os.WriteFile(file, []byte(s), 0600))
}
func setup(t *testing.T) (Project, Hugo) {
	root := t.TempDir()
	src := filepath.Join(root, "中文 目录")
	p := Project{Source: src, Title: "书架", Theme: "松间", Repository: "alice/MyBlog", Selected: []string{"首页.md", "随笔/日记.md"}}
	for path, s := range map[string]string{"首页.md": home, "随笔/日记.md": "---\ntitle: 夜色\n---\n[返回](../首页.md)", "a b.png": "IMAGE", "草稿.md": "---\ndraft: true\n---\nSECRET", "私人.md": "---\nprivate: true\n---\nSECRET", ".hidden/a.md": "SECRET", "private.png": "SECRET"} {
		put(t, filepath.Join(src, path), s)
	}
	bin, err := exec.LookPath("hugo")
	ok(t, err)
	return p, Hugo{filepath.Join(root, "data"), bin}
}
func TestCompatibility(t *testing.T) {
	p, h := setup(t)
	p.Selected = append(p.Selected, "草稿.md", "missing.md")
	ok(t, p.Save(h.Data))
	restored, e := Load(h.Data)
	ok(t, e)
	w, e := restored.Scan(h.Data)
	ok(t, e)
	check(t, len(w.Notes) == 4 && slices.Equal(w.Project.Selected, p.Selected[:2]), "hidden/draft scan")
	check(t, ID("abc") == "ba7816bf8f01cfea414140de", "address format")
	p.Repository = "alice/Alice.github.io"
	url, e := p.URL()
	ok(t, e)
	check(t, url == "https://alice.github.io/", url)
	for _, s := range []string{"alice/blog.git", "-o/inject", "alice/blog/extra", "https://github.com/a/b"} {
		p.Repository = s
		_, e = p.URL()
		check(t, e != nil, s)
	}
}
func TestSafeEdit(t *testing.T) {
	p, _ := setup(t)
	file := filepath.Join(p.Source, "首页.md")
	put(t, file, "\ufeffhello\r\nworld")
	d, e := p.Read("首页.md")
	ok(t, e)
	d.Text = "next\nline"
	_, e = p.Edit("首页.md", d)
	ok(t, e)
	b, e := os.ReadFile(file)
	ok(t, e)
	check(t, string(b) == "\ufeffnext\r\nline", "BOM/CRLF")
	_, e = p.Edit("首页.md", d)
	check(t, e != nil, "stale edit")
}
func TestBuildPreview(t *testing.T) {
	p, h := setup(t)
	site, e := h.Build(t.Context(), p, nil)
	ok(t, e)
	for file := range site.manifest {
		b, e := os.ReadFile(filepath.Join(site.Dir, file))
		ok(t, e)
		check(t, !bytes.Contains(b, []byte("SECRET")), file)
	}
	var preview Preview
	defer preview.Stop()
	url, e := preview.Start(site, false)
	ok(t, e)
	read := func(path string) string {
		resp, e := http.Get(url + path)
		ok(t, e)
		defer resp.Body.Close()
		check(t, resp.StatusCode == 200, resp.Status)
		b, e := io.ReadAll(resp.Body)
		ok(t, e)
		return string(b)
	}
	index := read("")
	check(t, strings.Contains(index, "新的一天") && strings.Contains(index, "夜色") && strings.Contains(index, "/MyBlog/"+Post("首页.md")), index)
	post := read(Post("首页.md"))
	image := "media/" + ID("IMAGE") + ".png"
	check(t, strings.Contains(post, "/MyBlog/"+image) && read(image) == "IMAGE", post)
	check(t, strings.Contains(post, "/MyBlog/"+Post("随笔/日记.md")) && !strings.Contains(post, "<script>"), post)
	d, e := p.Read("首页.md")
	ok(t, e)
	check(t, d.Text == home, "source changed")
	p.Theme = "夜航"
	draft, e := h.Build(t.Context(), p, &Draft{"草稿.md", "---\ndraft: true\n---\n# 未保存"})
	ok(t, e)
	url, e = preview.Start(draft, true)
	ok(t, e)
	check(t, strings.Contains(read(""), "未保存") && strings.Contains(read(""), `class="night"`), "edit preview")
	preview.Stop()
	_, e = os.Stat(draft.Dir)
	check(t, os.IsNotExist(e), "leftover draft")
	p.Selected = []string{"首页.md"}
	_, e = h.Build(t.Context(), p, nil)
	check(t, e != nil && strings.Contains(e.Error(), "未勾选"), "link to unpublished note")
	last, e := Output(h.Data)
	ok(t, e)
	check(t, last == site.Dir, "last good build")
}
func TestGuards(t *testing.T) {
	p, h := setup(t)
	for _, name := range []string{"草稿.md", "私人.md", ".hidden/a.md", "../forbidden.md", "a b.png", ""} {
		p.Selected = []string{name}
		if name == "" {
			p.Selected = nil
		}
		_, e := h.Build(t.Context(), p, nil)
		check(t, e != nil, "unexpected success "+name)
	}
	p.Selected = nil
	put(t, filepath.Join(p.Source, "..", "escape.png"), "private")
	for _, s := range []string{"../escape.png", "%2e%2e/escape.png", "C:/windows/a.png", "missing.png", ".hidden/a.md"} {
		_, e := h.Build(t.Context(), p, &Draft{"首页.md", "![bad](" + s + ")"})
		check(t, e != nil, s)
	}
	if os.Symlink(filepath.Join(p.Source, "private.png"), filepath.Join(p.Source, "link.png")) == nil {
		_, e := p.Resolve("link.png")
		check(t, e != nil, "symlink")
	}
}
func TestPages(t *testing.T) {
	p, h := setup(t)
	ctx := t.Context()
	dir := t.TempDir()
	remote := filepath.Join(dir, "remote.git")
	_, e := run(ctx, dir, "git", "init", "--bare", remote)
	ok(t, e)
	site, e := h.Build(ctx, p, nil)
	ok(t, e)
	g := Pages{h.Data}
	before, e := g.push(ctx, remote, site)
	ok(t, e)
	again, e := g.push(ctx, remote, site)
	ok(t, e)
	check(t, again == before, "duplicate commit")
	_, e = (Pages{dir}).push(ctx, remote, site)
	check(t, e != nil && strings.Contains(e.Error(), "停止发布"), "remote takeover")
	put(t, filepath.Join(site.Dir, "index.html"), "tamper")
	_, e = g.push(ctx, remote, site)
	check(t, e != nil && strings.Contains(e.Error(), "修改"), "tampered")
	put(t, filepath.Join(p.Source, "首页.md"), "new")
	p.Selected = []string{"首页.md"}
	next, e := h.Build(ctx, p, nil)
	ok(t, e)
	put(t, filepath.Join(next.Dir, "extra.md"), "secret")
	after, e := g.push(ctx, remote, next)
	ok(t, e)
	parent, e := run(ctx, remote, "git", "rev-parse", "gh-pages^")
	ok(t, e)
	check(t, parent == before && before != after, "not fast forward")
	tree, e := run(ctx, remote, "git", "ls-tree", "-r", "--name-only", "gh-pages")
	ok(t, e)
	check(t, strings.Contains(tree, ".nojekyll") && !strings.Contains(tree, "media/") && !strings.Contains(tree, ".md") && !strings.Contains(tree, Post("随笔/日记.md")), tree)
}
