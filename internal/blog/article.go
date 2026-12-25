package blog

import (
	"bytes"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"go.yaml.in/yaml/v3"
)

var md = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID()))

type article struct {
	title string
	draft bool
	doc   ast.Node
	body  []byte
}

func parse(name, raw string) (article, error) {
	a := article{}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	if strings.HasPrefix(raw, "---\n") {
		lines := strings.Split(raw, "\n")
		end := 1
		for end < len(lines) && strings.TrimRight(lines[end], " \t") != "---" {
			end++
		}
		if end == len(lines) {
			return a, errors.New("YAML 头部未结束")
		}
		var fields map[string]any
		if err := yaml.Unmarshal([]byte(strings.Join(lines[1:end], "\n")), &fields); err != nil {
			return a, err
		}
		for k, v := range fields {
			switch strings.ToLower(k) {
			case "title":
				if s, ok := v.(string); ok {
					a.title = strings.TrimSpace(s)
				}
			case "private", "draft":
				if !strings.EqualFold(strings.TrimSpace(fmt.Sprint(v)), "false") {
					a.draft = true
				}
			}
		}
		raw = strings.Join(lines[end+1:], "\n")
	}
	a.body = []byte(raw)
	a.doc = md.Parser().Parse(text.NewReader(a.body))
	if first, ok := a.doc.FirstChild().(*ast.Heading); ok && first.Level == 1 {
		s := strings.TrimSpace(string(first.Text(a.body)))
		if a.title == "" {
			a.title = s
		}
		if a.title == s {
			a.doc.RemoveChild(a.doc, first)
		}
	}
	if a.title == "" {
		a.title = strings.TrimSuffix(path.Base(name), path.Ext(name))
	}
	return a, nil
}

type renderer struct {
	p             Project
	prefix, media string
	selected      map[string]bool
}

func (r renderer) rewrite(name, dest string, image bool) (string, error) {
	if strings.HasPrefix(dest, "#") {
		return dest, nil
	}
	u, err := url.Parse(dest)
	if err != nil {
		return "", err
	}
	switch u.Scheme {
	case "http", "https", "mailto":
		return dest, nil
	}
	if u.Scheme != "" || u.Host != "" || u.Path == "" || strings.HasPrefix(u.Path, "/") {
		return "", fmt.Errorf("请使用相对路径或 HTTPS 链接：%s", dest)
	}
	rel := path.Join(path.Dir(name), strings.ReplaceAll(u.Path, `\`, "/"))
	file, err := r.p.Resolve(rel)
	if err != nil {
		return "", err
	}
	ext := strings.ToLower(path.Ext(rel))
	switch ext {
	case ".md":
		if image || !r.selected[rel] {
			return "", fmt.Errorf("链接指向未勾选的文章：%s", rel)
		}
		href := r.prefix + Post(rel)
		if u.Fragment != "" {
			href += "#" + u.EscapedFragment()
		}
		return href, nil
	case ".png", ".jpeg", ".jpg", ".gif", ".webp", ".avif", ".pdf":
		asset := ID(rel) + ext
		content, e := os.ReadFile(file)
		if e != nil {
			return "", e
		}
		return r.prefix + "media/" + asset, os.WriteFile(filepath.Join(r.media, asset), content, 0600)
	default:
		return "", fmt.Errorf("不支持的附件：%s", rel)
	}
}
func (r renderer) html(name string, a article) (string, error) {
	err := ast.Walk(a.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		var dst *[]byte
		switch link := n.(type) {
		case *ast.Link:
			dst = &link.Destination
		case *ast.Image:
			dst = &link.Destination
		default:
			return ast.WalkContinue, nil
		}
		_, image := n.(*ast.Image)
		url, e := r.rewrite(name, string(*dst), image)
		if e != nil {
			return ast.WalkStop, e
		}
		*dst = []byte(url)
		return ast.WalkContinue, nil
	})
	if err != nil {
		return "", err
	}
	var out bytes.Buffer
	if err := md.Renderer().Render(&out, a.body, a.doc); err != nil {
		return "", err
	}
	// Do not interpret user text as Hugo shortcodes.
	return strings.ReplaceAll(out.String(), "{", "&#123;"), nil
}
