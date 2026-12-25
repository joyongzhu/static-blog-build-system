package blog

import (
	"archive/zip"
	"bytes"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLatestOnly(t *testing.T) {
	p, h := setup(t)
	ctx := t.Context()
	dir := t.TempDir()
	repo := filepath.Join(dir, "blog.git")
	_, err := run(ctx, dir, "git", "init", "--bare", repo)
	ok(t, err)
	g := Pages{h.Data}
	publish := func(s Site, single bool, want string) string {
		hash, e := g.pushMode(ctx, repo, s, single)
		ok(t, e)
		count, e := run(ctx, repo, "git", "rev-list", "--count", "gh-pages")
		ok(t, e)
		check(t, count == want, "count "+count)
		return hash
	}
	s, e := h.Build(ctx, p, nil)
	ok(t, e)
	publish(s, false, "1")
	p.Title = "updated"
	next, e := h.Build(ctx, p, nil)
	ok(t, e)
	_, e = os.Stat(s.Dir)
	check(t, os.IsNotExist(e), "previous snapshot")
	publish(next, false, "2")
	root := publish(next, true, "1")
	check(t, publish(next, true, "1") == root, "duplicate")
	p.Title = "new"
	s, e = h.Build(ctx, p, nil)
	ok(t, e)
	publish(s, true, "1")
	_, e = (Pages{dir}).pushMode(ctx, repo, s, true)
	check(t, e != nil, "takeover")
	p.Title = "last"
	s, e = h.Build(ctx, p, nil)
	ok(t, e)
	publish(s, false, "2")
}
func TestThemeArchive(t *testing.T) {
	p, h := setup(t)
	_, url, e := themeSource("https://github.com/adityatelange/hugo-PaperMod/tree/v8.0")
	ok(t, e)
	check(t, strings.HasSuffix(url, "/zip/v8.0"), url)
	for _, link := range []string{"file:///bad", "https://github.com/x/y/tree/..", "https://example.org/any/x"} {
		_, _, e := themeSource(link)
		check(t, e != nil, link)
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	for name, html := range map[string]string{"layouts/home.html": "<h1>Theme</h1>", "layouts/page.html": "<article>{{ .Content }}</article>", "static/picture.txt": "ok", "config.toml": "not valid"} {
		w, e := z.Create("theme/" + name)
		ok(t, e)
		_, e = w.Write([]byte(html))
		ok(t, e)
	}
	ok(t, z.Close())
	item, e := storeTheme(h.Data, "test/theme", "", buf.Bytes())
	ok(t, e)
	p.Theme = item.ID
	s, e := h.Build(t.Context(), p, nil)
	ok(t, e)
	b, e := os.ReadFile(filepath.Join(s.Dir, "index.html"))
	ok(t, e)
	check(t, strings.Contains(string(b), "Theme"), string(b))
}
func TestOfficialTheme(t *testing.T) {
	file := os.Getenv("SBBS_THEME_TEST")
	if file == "" {
		t.Skip("set SBBS_THEME_TEST to a downloaded theme archive")
	}
	p, h := setup(t)
	var item Theme
	var e error
	if strings.HasPrefix(file, "https://") {
		item, e = Install(t.Context(), h.Data, file)
	} else {
		b, err := os.ReadFile(file)
		ok(t, err)
		item, e = storeTheme(h.Data, "test/example", "", b)
	}
	ok(t, e)
	p.Theme = item.ID
	s, e := h.Build(t.Context(), p, nil)
	ok(t, e)
	page, e := os.ReadFile(filepath.Join(s.Dir, Post("首页.md"), "index.html"))
	ok(t, e)
	check(t, strings.Contains(string(page), "下一篇"), "theme missing article")
}

func TestMediaReport(t *testing.T) {
	p, h := setup(t)
	p.Selected = []string{"首页.md"}
	external := filepath.Join(filepath.Dir(p.Source), "图库")
	asset := filepath.Join(external, "logo.png")
	put(t, asset, "IMAGE")
	content := "![图](a%20b.png)\n\n![[a b.png|200]]\n\n<img src=\"a b.png\" alt=\"图\" onload=\"invalid()\">\n\n![外部](<" + asset + ">)\n\n![外链](https://example.com/remote.jpg)\n\n`![[fake.png]]`"
	put(t, filepath.Join(p.Source, "首页.md"), content)
	report, e := p.Resources()
	ok(t, e)
	if report.Problems != 1 || len(report.Items) != 5 {
		t.Fatalf("resources %#v", report)
	}
	p.ResourceDirs = []string{external}
	report, e = p.Resources()
	ok(t, e)
	if report.Problems != 0 || report.Unique != 1 || report.Duplicates != 3 {
		t.Fatalf("dedup %#v", report)
	}
	s, e := h.Build(t.Context(), p, nil)
	ok(t, e)
	b, e := os.ReadFile(filepath.Join(s.Dir, Post("首页.md"), "index.html"))
	ok(t, e)
	check(t, strings.Count(string(b), "/media/") == 4 && !strings.Contains(string(b), "onload"), "invalid media references")
	put(t, filepath.Join(p.Source, "首页.md"), "---\ntypora-root-url: ../图库\n---\n![](/logo.png)")
	r, e := p.Resources()
	ok(t, e)
	check(t, r.Unique == 1, "typora")
}

func TestMetadataAndHistory(t *testing.T) {
	p, h := setup(t)
	g := Pages{h.Data}
	for i := 1; i <= 101; i++ {
		ok(t, g.record(Record{Articles: i}))
	}
	records := g.Records()
	check(t, len(records) == 100 && records[99].Articles == 2, "history retention")
	b, e := os.ReadFile(filepath.Join(p.Source, "首页.md"))
	ok(t, e)
	for _, ext := range []string{".png", ".jpeg"} {
		var content bytes.Buffer
		im := image.NewRGBA(image.Rect(0, 0, 8, 8))
		if ext == ".png" {
			ok(t, png.Encode(&content, im))
		} else {
			ok(t, jpeg.Encode(&content, im, nil))
		}
		content.WriteString("private metadata")
		cleaned, e := optimizeImage(content.Bytes(), ext)
		ok(t, e)
		check(t, !bytes.Contains(cleaned, []byte("private metadata")), "metadata preserved")
	}
	check(t, string(b) == home, "source changed")
}
func TestWindowsSyntax(t *testing.T) {
	a, e := parse("a.md", `![图](D:\Photo Album\picture.png)`)
	ok(t, e)
	got := ""
	ok(t, links(a, func(dst *[]byte, img bool) error {
		if img {
			got = string(*dst)
		}
		return nil
	}))
	check(t, got == `D:\Photo Album\picture.png`, "Windows image not recognized")
}

func TestExternalSymlink(t *testing.T) {
	p, h := setup(t)
	target := filepath.Join(filepath.Dir(p.Source), "photos")
	put(t, filepath.Join(target, "folder", "photo.png"), "image")
	alias := filepath.Join(filepath.Dir(target), "alias")
	if e := os.Symlink(target, alias); e != nil {
		t.Skip("system cannot create symlinks")
	}
	p.ResourceDirs = []string{filepath.Join(alias, "folder")}
	check(t, p.Validate(h.Data) != nil, "linked parent was accepted")
}
