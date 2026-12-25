package blog

import (
	"bytes"
	"errors"
	"fmt"

	"path"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
	"go.yaml.in/yaml/v3"
)

var md = goldmark.New(goldmark.WithExtensions(extension.GFM), goldmark.WithParserOptions(parser.WithAutoHeadingID(), parser.WithInlineParsers(util.Prioritized(imageParser{}, 50))))

type article struct {
	title, root string
	draft       bool
	doc         ast.Node
	body        []byte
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
			case "typora-root-url":
				a.root, _ = v.(string)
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
	convertImageBlocks(a.doc, a.body)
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
	p                   Project
	prefix, media, root string
	selected            map[string]bool
}

func links(a article, visit func(*[]byte, bool) error) error {
	return ast.Walk(a.doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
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
		return ast.WalkContinue, visit(dst, image)
	})
}
func (r renderer) html(name string, a article) (string, error) {
	r.root = a.root
	err := links(a, func(dst *[]byte, image bool) error {
		link, e := r.resolve(name, string(*dst), image, &Asset{})
		if e != nil {
			return fmt.Errorf("%s: %w", string(*dst), e)
		}
		*dst = []byte(link)
		return nil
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
