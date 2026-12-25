package blog

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Keep the v0.1 JSON field names, relative paths and published URL scheme.
type Project struct {
	Source, Title, Theme, Repository string
	Selected                         []string
	LatestOnly                       bool
	ResourceDirs                     []string
	Optimize                         bool
}
type Note struct {
	Path, Title, Modified, Issue string
	Draft                        bool
}
type Document struct{ Text, Revision string }
type Workspace struct {
	Project   Project
	Notes     []Note
	HasOutput bool
}

func ID(s string) string      { return fmt.Sprintf("%x", sha256.Sum256([]byte(s)))[:24] }
func Post(name string) string { return "posts/" + ID(name) + "/" }

var repoPattern = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9-]*/[a-zA-Z0-9_][a-zA-Z0-9_.-]*$")

func (p Project) URL() (string, error) {
	if p.Repository == "" {
		return "https://example.org/", nil
	}
	if !repoPattern.MatchString(p.Repository) || strings.HasSuffix(strings.ToLower(p.Repository), ".git") {
		return "", errors.New("请输入 用户名/仓库名，不含网址或 .git 后缀")
	}
	user, name, _ := strings.Cut(p.Repository, "/")
	domain := strings.ToLower(user) + ".github.io"
	prefix := "https://" + domain + "/"
	if !strings.EqualFold(name, domain) {
		prefix += name + "/"
	}
	return prefix, nil
}
func Load(data string) (Project, error) {
	p := Project{Title: "我的博客", Theme: "松间", Selected: []string{}}
	raw, err := os.ReadFile(filepath.Join(data, "project.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return p, nil
	}
	if err != nil {
		return p, err
	}
	err = json.Unmarshal(raw, &p)
	if p.Selected == nil {
		p.Selected = []string{}
	}
	return p, err
}
func Atomic(file string, b []byte) error {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".sbbs-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(b)
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(f.Name(), file)
}
func (p Project) Save(data string) error {
	if strings.TrimSpace(p.Title) == "" {
		return errors.New("请填写网站标题")
	}
	if _, err := p.URL(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return err
	}
	return Atomic(filepath.Join(data, "project.json"), b)
}
func overlap(a, b string) bool {
	within := func(x, y string) bool { rel, e := filepath.Rel(x, y); return e == nil && filepath.IsLocal(rel) }
	return within(a, b) || within(b, a)
}
func (p Project) Validate(data string) error {
	if !filepath.IsAbs(p.Source) {
		return errors.New("请先选择笔记目录")
	}
	real, err := filepath.EvalSymlinks(p.Source)
	if err != nil {
		return err
	}
	if overlap(real, data) || overlap(p.Source, data) {
		return errors.New("笔记和应用数据目录不能相互包含")
	}
	for _, root := range p.ResourceDirs {
		if !filepath.IsAbs(root) || overlap(root, data) || filepath.Dir(root) == root {
			return errors.New("授权目录不能是磁盘根目录或包含应用数据")
		}
		// Windows expands 8.3 names during EvalSymlinks. Check actual junctions
		// and symlinks instead of comparing the spelling of the paths.
		if r, e := filepath.EvalSymlinks(root); e == nil {
			if overlap(r, data) {
				return errors.New("资源目录不能包含应用数据")
			}
			for cursor := filepath.Clean(root); cursor != filepath.Dir(cursor); cursor = filepath.Dir(cursor) {
				info, err := os.Lstat(cursor)
				if err != nil || !info.IsDir() || reparse(info) {
					return errors.New("资源目录有变化，请重新授权")
				}
			}
		}
	}
	st, err := os.Stat(real)
	if err != nil {
		return err
	}
	if !st.IsDir() {
		return errors.New("请选择文件夹")
	}
	return nil
}

func blocked(info fs.FileInfo) bool {
	return strings.HasPrefix(info.Name(), ".") || info.Mode()&os.ModeSymlink != 0 || hidden(info)
}
func (p Project) Resolve(name string) (string, error) {
	if !fs.ValidPath(name) || name == "." || strings.ContainsAny(name, ":\\") || !filepath.IsLocal(name) {
		return "", fmt.Errorf("拒绝访问路径 %s", name)
	}
	full := p.Source
	for _, part := range strings.Split(name, "/") {
		full = filepath.Join(full, part)
		st, err := os.Lstat(full)
		if err != nil {
			return "", err
		}
		if blocked(st) {
			return "", fmt.Errorf("拒绝访问隐藏文件或链接 %s", name)
		}
		if full == filepath.Join(p.Source, name) && !st.Mode().IsRegular() {
			return "", fmt.Errorf("需要普通文件 %s", name)
		}
	}
	return full, nil
}
func (p Project) NotePath(name string) (string, error) {
	if !strings.EqualFold(filepath.Ext(name), ".md") {
		return "", errors.New("仅支持 Markdown 文件")
	}
	return p.Resolve(name)
}
func (p Project) Read(name string) (Document, error) {
	file, err := p.NotePath(name)
	if err != nil {
		return Document{}, err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return Document{}, err
	}
	if !utf8.Valid(b) {
		return Document{}, errors.New("请将文件转换为 UTF-8")
	}
	return Document{strings.TrimPrefix(string(b), "\ufeff"), ID(string(b))}, nil
}
func (p Project) Edit(name string, d Document) (Document, error) {
	file, err := p.NotePath(name)
	if err != nil {
		return Document{}, err
	}
	raw, err := os.ReadFile(file)
	if err != nil {
		return Document{}, err
	}
	if ID(string(raw)) != d.Revision {
		return Document{}, errors.New("文件已在外部修改，请复制当前内容后重新打开并合并")
	}
	s := strings.ReplaceAll(d.Text, "\r\n", "\n")
	if bytes.Contains(raw, []byte("\r\n")) {
		s = strings.ReplaceAll(s, "\n", "\r\n")
	}
	if bytes.HasPrefix(raw, []byte("\ufeff")) {
		s = "\ufeff" + s
	}
	if err := Atomic(file, []byte(s)); err != nil {
		return Document{}, err
	}
	return p.Read(name)
}
func (p Project) Scan(data string) (Workspace, error) {
	w := Workspace{Project: p, Notes: []Note{}}
	if p.Source == "" {
		return w, nil
	}
	if err := p.Validate(data); err != nil {
		return w, err
	}
	valid := map[string]bool{}
	err := filepath.WalkDir(p.Source, func(file string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if file == p.Source {
			return nil
		}
		info, e := d.Info()
		if e != nil {
			return e
		}
		if blocked(info) {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !info.Mode().IsRegular() || !strings.EqualFold(filepath.Ext(file), ".md") {
			return nil
		}
		rel, e := filepath.Rel(p.Source, file)
		if e != nil {
			return e
		}
		name := filepath.ToSlash(rel)
		n := Note{Path: name, Title: strings.TrimSuffix(d.Name(), filepath.Ext(file)), Modified: info.ModTime().Format("2006-01-02 15:04")}
		doc, e := p.Read(name)
		if e == nil {
			var a article
			a, e = parse(name, doc.Text)
			if e == nil {
				n.Title = a.title
				n.Draft = a.draft
			}
		}
		if e != nil {
			n.Issue = e.Error()
		}
		valid[name] = !n.Draft && n.Issue == ""
		w.Notes = append(w.Notes, n)
		return nil
	})
	if err != nil {
		return w, err
	}
	w.Project.Selected = slices.DeleteFunc(slices.Clone(p.Selected), func(name string) bool { return !valid[name] })
	if w.Project.Selected == nil {
		w.Project.Selected = []string{}
	}
	slices.SortStableFunc(w.Notes, func(a, b Note) int { return strings.Compare(b.Modified, a.Modified) })
	_, e := Output(data)
	w.HasOutput = e == nil
	return w, nil
}
