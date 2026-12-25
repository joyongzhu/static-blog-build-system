package blog

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/text"
	"golang.org/x/net/html"
)

// Extend the Markdown inline parser so fenced code and inline examples stay literal.
type imageParser struct{}

func (imageParser) Trigger() []byte { return []byte{'!', '<'} }
func (imageParser) Parse(parent ast.Node, rd text.Reader, pc parser.Context) ast.Node {
	line, _ := rd.PeekLine()
	var src, alt string
	length := 0
	switch {
	case bytes.HasPrefix(line, []byte("![[")):
		end := bytes.Index(line, []byte("]]"))
		if end < 4 {
			return nil
		}
		src, alt, _ = strings.Cut(string(line[3:end]), "|")
		src = "wiki:" + strings.TrimSpace(src)
		length = end + 2
	case bytes.HasPrefix(line, []byte("![")):
		// Windows drive paths copied from Explorer can include unescaped spaces.
		open := bytes.Index(line, []byte("]("))
		if open < 2 || len(line) < open+6 {
			return nil
		}
		tail := line[open+2:]
		if tail[1] != ':' || (tail[2] != '/' && tail[2] != '\\') {
			return nil
		}
		end := bytes.IndexByte(tail, ')')
		if end < 0 || bytes.ContainsAny(tail[:end], "(\"") {
			return nil
		}
		src, alt = string(tail[:end]), string(line[2:open])
		length = open + 3 + end
	case len(line) > 4 && strings.EqualFold(string(line[:4]), "<img"):
		tok := html.NewTokenizer(bytes.NewReader(line))
		kind := tok.Next()
		if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
			return nil
		}
		length = len(tok.Raw())
		tag := tok.Token()
		if tag.Data != "img" {
			return nil
		}
		for _, attr := range tag.Attr {
			switch attr.Key {
			case "src":
				src = attr.Val
			case "alt":
				alt = attr.Val
			}
		}
	default:
		return nil
	}
	if src == "" {
		return nil
	}
	rd.Advance(length)
	l := ast.NewLink()
	l.Destination = []byte(src)
	l.AppendChild(l, ast.NewString([]byte(alt)))
	return ast.NewImage(l)
}

type Asset struct {
	Article, Reference, File, Hash, Issue string
	Bytes                                 int
	Remote, Duplicate                     bool
}
type Report struct {
	Items                               []Asset
	Unique, Bytes, Problems, Duplicates int
}

func (p Project) Resources() (Report, error) {
	report := Report{Items: []Asset{}}
	seen := map[string]bool{}
	selected := map[string]bool{}
	for _, name := range p.Selected {
		selected[name] = true
	}
	r := renderer{p: p, selected: selected}
	for _, name := range p.Selected {
		d, e := p.Read(name)
		if e != nil {
			return report, e
		}
		a, e := parse(name, d.Text)
		if e != nil {
			return report, e
		}
		if a.draft {
			return report, fmt.Errorf("请取消勾选草稿 %s", name)
		}
		r.root = a.root
		e = links(a, func(dst *[]byte, img bool) error {
			ref := string(*dst)
			if strings.HasPrefix(ref, "#") {
				return nil
			}
			if !img && (strings.HasPrefix(ref, "http:") || strings.HasPrefix(ref, "https:") || strings.HasPrefix(ref, "mailto:")) {
				return nil
			}
			asset := Asset{Article: name, Reference: ref}
			_, err := r.resolve(name, ref, img, &asset)
			if err != nil {
				asset.Issue = err.Error()
				report.Problems++
			} else if asset.Hash != "" {
				if seen[asset.Hash] {
					report.Duplicates++
					asset.Duplicate = true
				} else {
					report.Unique++
					report.Bytes += asset.Bytes
					seen[asset.Hash] = true
				}
			} else if !asset.Remote {
				return nil
			}
			report.Items = append(report.Items, asset)
			return nil
		})
		if e != nil {
			return report, e
		}
	}
	return report, nil
}

func (p Project) wikiFile(base string) (string, error) {
	var match string
	for _, dir := range append([]string{p.Source}, p.ResourceDirs...) {
		err := filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			if blocked(info) {
				if d.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if !d.IsDir() && strings.EqualFold(d.Name(), base) {
				if match != "" && match != file {
					return errors.New("存在同名附件，请写明相对路径")
				}
				match = file
			}
			return nil
		})
		if err != nil {
			return "", err
		}
	}
	if match == "" {
		return "", fmt.Errorf("找不到附件 %s", base)
	}
	return match, nil
}

func (p Project) allowed(file string) (string, error) {
	for _, root := range append([]string{p.Source}, p.ResourceDirs...) {
		rel, e := filepath.Rel(root, file)
		if e != nil || !filepath.IsLocal(rel) {
			continue
		}
		return (Project{Source: root}).Resolve(filepath.ToSlash(rel))
	}
	return "", fmt.Errorf("未授权资源路径 %s，请添加对应的资源目录", file)
}
func (r renderer) resolve(name, dest string, img bool, item *Asset) (string, error) {
	if strings.HasPrefix(dest, "#") {
		return dest, nil
	}
	wiki := strings.HasPrefix(dest, "wiki:")
	raw := strings.ReplaceAll(strings.TrimPrefix(dest, "wiki:"), `\`, "/")
	if strings.HasPrefix(raw, "//") {
		return "", errors.New("不支持网络共享路径")
	}
	local, fragment, _ := strings.Cut(raw, "#")
	if !filepath.IsAbs(filepath.FromSlash(local)) {
		u, e := url.Parse(raw)
		if e != nil {
			return "", e
		}
		switch u.Scheme {
		case "http", "https", "mailto":
			item.Remote = true
			return dest, nil
		case "file":
			if u.Host != "" {
				return "", errors.New("不支持远程 file 地址")
			}
			local = u.Path
		case "":
			local = u.Path
		default:
			return "", fmt.Errorf("不支持的链接 %s", dest)
		}
	} else {
		var e error
		local, e = url.PathUnescape(local)
		if e != nil {
			return "", e
		}
	}
	if local == "" {
		return "", errors.New("资源路径为空")
	}
	if len(local) > 3 && local[0] == '/' && local[2] == ':' {
		local = local[1:]
	}
	file := filepath.FromSlash(local)
	base := filepath.Join(r.p.Source, filepath.Dir(name))
	if wiki && !strings.Contains(local, "/") {
		var e error
		file, e = r.p.wikiFile(local)
		if e != nil {
			return "", e
		}
	} else if img && r.root != "" && (strings.HasPrefix(local, "/") || !filepath.IsAbs(file)) {
		root := filepath.FromSlash(strings.ReplaceAll(r.root, `\`, "/"))
		if !filepath.IsAbs(root) {
			root = filepath.Join(base, root)
		}
		file = filepath.Join(root, strings.TrimLeft(file, `/\`))
	} else if !filepath.IsAbs(file) {
		if wiki {
			base = r.p.Source
		}
		file = filepath.Join(base, file)
	}
	file, e := r.p.allowed(file)
	if e != nil {
		return "", e
	}
	ext := strings.ToLower(filepath.Ext(file))
	if ext == ".md" {
		rel, e := filepath.Rel(r.p.Source, file)
		rel = filepath.ToSlash(rel)
		if e != nil || img || !r.selected[rel] {
			return "", fmt.Errorf("链接指向未勾选的文章：%s", rel)
		}
		href := r.prefix + Post(rel)
		if fragment != "" {
			href += "#" + fragment
		}
		return href, nil
	}
	switch ext {
	case ".jpg":
		ext = ".jpeg"
	case ".jpeg", ".png", ".webp", ".gif", ".avif", ".pdf":
	default:
		return "", fmt.Errorf("不支持的附件：%s", path.Base(local))
	}
	content, e := os.ReadFile(file)
	if e != nil {
		return "", e
	}
	if r.p.Optimize && (ext == ".jpeg" || ext == ".png") {
		content, e = optimizeImage(content, ext)
		if e != nil {
			return "", e
		}
	}
	item.File = file
	item.Hash = ID(string(content))
	item.Bytes = len(content)
	key := item.Hash + ext
	if r.media != "" {
		out := filepath.Join(r.media, key)
		if _, err := os.Stat(out); os.IsNotExist(err) {
			if e = os.WriteFile(out, content, 0600); e != nil {
				return "", e
			}
		}
	}
	return r.prefix + "media/" + key, nil
}
func optimizeImage(b []byte, ext string) ([]byte, error) {
	config, _, e := image.DecodeConfig(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	if int64(config.Width)*int64(config.Height) > 40000000 {
		return nil, errors.New("图片超过 4000 万像素，请关闭优化后重试")
	}
	im, _, e := image.Decode(bytes.NewReader(b))
	if e != nil {
		return nil, e
	}
	var buf bytes.Buffer
	if ext == ".jpeg" {
		e = jpeg.Encode(&buf, im, &jpeg.Options{Quality: 85})
	} else {
		enc := png.Encoder{CompressionLevel: png.BestCompression}
		e = enc.Encode(&buf, im)
	}
	return buf.Bytes(), e
}

// A standalone <img> is parsed as an HTML block rather than an inline node.
func convertImageBlocks(doc ast.Node, body []byte) {
	var blocks []*ast.HTMLBlock
	ast.Walk(doc, func(n ast.Node, enter bool) (ast.WalkStatus, error) {
		if b, ok := n.(*ast.HTMLBlock); enter && ok && b.HTMLBlockType == ast.HTMLBlockType7 {
			blocks = append(blocks, b)
		}
		return ast.WalkContinue, nil
	})
	for _, block := range blocks {
		tok := html.NewTokenizer(bytes.NewReader(block.Lines().Value(body)))
		paragraph := ast.NewParagraph()
		for {
			kind := tok.Next()
			if kind == html.ErrorToken {
				break
			}
			if kind != html.StartTagToken && kind != html.SelfClosingTagToken {
				continue
			}
			tag := tok.Token()
			if tag.Data != "img" {
				continue
			}
			link := ast.NewLink()
			for _, attr := range tag.Attr {
				switch attr.Key {
				case "src":
					link.Destination = []byte(attr.Val)
				case "alt":
					link.AppendChild(link, ast.NewString([]byte(attr.Val)))
				}
			}
			if len(link.Destination) > 0 {
				paragraph.AppendChild(paragraph, ast.NewImage(link))
			}
		}
		if paragraph.HasChildren() {
			block.Parent().ReplaceChild(block.Parent(), block, paragraph)
		}
	}
}
