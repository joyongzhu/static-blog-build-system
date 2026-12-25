package main

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"embed"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/joyongzhu/static-blog-build-system/internal/blog"
	"github.com/wailsapp/wails/v2"
	"github.com/wailsapp/wails/v2/pkg/options"
	"github.com/wailsapp/wails/v2/pkg/options/assetserver"
	"github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/sys/windows"
)

//go:embed all:frontend/dist
var ui embed.FS

//go:embed bundle/*
var tools embed.FS

func hugoTool(data string) (string, error) {
	const digest = "cd9ed32f0438224fe2b0c7448219d110371e97e4f8f9601ae1a4a8216994e3d5"
	path := filepath.Join(data, "tools", "0.173.1", "hugo.exe")
	if b, err := os.ReadFile(path); err == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == digest {
		return path, nil
	}
	raw, err := tools.ReadFile("bundle/hugo_extended_0.173.1_windows-amd64.zip")
	if err != nil {
		return exec.LookPath("hugo")
	}
	ar, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		return "", err
	}
	f, err := ar.Open("hugo.exe")
	if err != nil {
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(f)
	if err != nil {
		return "", err
	}
	if fmt.Sprintf("%x", sha256.Sum256(b)) != digest {
		return "", errors.New("内置 Hugo 校验失败")
	}
	return path, blog.Atomic(path, b)
}

type App struct {
	ctx       context.Context
	mu        sync.Mutex
	data      string
	project   blog.Project
	preview   blog.Preview
	generator blog.Generator
	publisher blog.Publisher
	dirty     atomic.Bool
}

func (a *App) Load() (blog.Workspace, error) {
	runtime.WindowSetTitle(a.ctx, "SBBS · 静态博客工作台")
	a.mu.Lock()
	defer a.mu.Unlock()
	p, err := blog.Load(a.data)
	if err != nil {
		return blog.Workspace{}, err
	}
	a.project = p
	return p.Scan(a.data)
}
func (a *App) Choose() (blog.Workspace, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	path, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "选择 Markdown 根目录"})
	if err != nil || path == "" {
		return blog.Workspace{}, err
	}
	p := a.project
	if p.Source != path {
		p = blog.Project{Source: path, Title: filepath.Base(path), Theme: "松间", LatestOnly: true, Selected: []string{}}
	}
	w, err := p.Scan(a.data)
	if err == nil {
		a.preview.Stop()
		a.project = w.Project
		err = a.project.Save(a.data)
	}
	return w, err
}
func (a *App) Save(p blog.Project) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.save(p)
}
func (a *App) Themes() []blog.Theme   { return blog.Themes(a.data) }
func (a *App) History() []blog.Record { return (blog.Pages{Data: a.data}).Records() }
func (a *App) Install(link string) (blog.Theme, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return blog.Install(a.ctx, a.data, link)
}
func (a *App) Resources(p blog.Project) (blog.Report, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.validate(p); err != nil {
		return blog.Report{}, err
	}
	return p.Resources()
}
func (a *App) Directory(remove string) ([]string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p := a.project
	if remove == "" {
		dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "允许引用此目录及其子目录内的图片与 PDF"})
		if err != nil || dir == "" {
			return p.ResourceDirs, err
		}
		dir, err = filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, err
		}
		if filepath.Dir(dir) == dir {
			return nil, errors.New("请只授权具体的图片目录")
		}
		if !slices.Contains(p.ResourceDirs, dir) {
			p.ResourceDirs = append(slices.Clone(p.ResourceDirs), dir)
		}
	} else {
		p.ResourceDirs = slices.DeleteFunc(slices.Clone(p.ResourceDirs), func(d string) bool { return d == remove })
	}
	if err := p.Validate(a.data); err != nil {
		return nil, err
	}
	if err := p.Save(a.data); err != nil {
		return nil, err
	}
	a.project = p
	return p.ResourceDirs, nil
}
func (a *App) validate(p blog.Project) error {
	if !slices.Equal(p.ResourceDirs, a.project.ResourceDirs) {
		return errors.New("授权目录有变化，请重新扫描")
	}
	if p.Source != a.project.Source {
		return errors.New("笔记目录已变更，请重新扫描")
	}
	return p.Validate(a.data)
}
func (a *App) trial(p blog.Project) (blog.Site, error) {
	if err := a.validate(p); err != nil {
		return blog.Site{}, err
	}
	return a.generator.Build(a.ctx, p, &blog.Draft{})
}
func (a *App) Trial(p blog.Project) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	site, e := a.trial(p)
	if e != nil {
		return "", e
	}
	url, e := a.preview.Start(site, true)
	if e != nil {
		return "", e
	}
	runtime.BrowserOpenURL(a.ctx, url)
	return url, nil
}
func (a *App) save(p blog.Project) error {
	if err := a.validate(p); err != nil {
		return err
	}
	if p.Theme != a.project.Theme && p.Theme != "松间" && p.Theme != "夜航" {
		site, e := a.trial(p)
		if e != nil {
			return fmt.Errorf("主题试构建失败，保留原设置：%w", e)
		}
		os.RemoveAll(filepath.Dir(site.Dir))
	}
	if err := p.Save(a.data); err != nil {
		return err
	}
	a.project = p
	return nil
}
func (a *App) Read(name string) (blog.Document, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.project.Read(name)
}
func (a *App) Edit(name string, d blog.Document) (blog.Document, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.project.Edit(name, d)
}
func (a *App) Dirty(value bool) { a.dirty.Store(value) }
func (a *App) Stop()            { a.mu.Lock(); defer a.mu.Unlock(); a.preview.Stop() }
func (a *App) Open(name, mode string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if mode == "output" {
		path, err := blog.Output(a.data)
		if err != nil {
			return errors.New("请先构建一次网站")
		}
		return exec.Command("explorer.exe", path).Start()
	}
	file, err := a.project.NotePath(name)
	if err != nil {
		return err
	}
	if mode == "locate" {
		return exec.Command("explorer.exe", "/select,", file).Start()
	}
	target, err := windows.UTF16PtrFromString(file)
	if err != nil {
		return err
	}
	return windows.ShellExecute(0, nil, target, nil, nil, windows.SW_SHOWNORMAL)
}

type Result struct{ Message, URL string }

func (a *App) Run(p blog.Project, action, name, text string) (Result, error) {
	if !a.mu.TryLock() {
		return Result{}, errors.New("请等待上次操作完成")
	}
	defer a.mu.Unlock()
	if err := a.save(p); err != nil {
		return Result{}, err
	}
	if action == "publish" && p.Repository == "" {
		return Result{}, errors.New("请在发布设置中填写仓库")
	}
	var draft *blog.Draft
	if action == "draft" {
		draft = &blog.Draft{Name: name, Text: text}
	}
	if action == "publish" {
		report, e := p.Resources()
		if e != nil {
			return Result{}, e
		}
		if report.Problems > 0 {
			return Result{}, fmt.Errorf("发现 %d 个异常引用，请在资源管理中检查", report.Problems)
		}
	}
	site, err := a.generator.Build(a.ctx, p, draft)
	if err != nil {
		return Result{}, err
	}
	if draft == nil {
		a.preview.Stop()
	}
	switch action {
	case "preview", "draft":
		href, e := a.preview.Start(site, draft != nil)
		if e != nil {
			return Result{}, e
		}
		if draft != nil {
			href += blog.Post(name)
		}
		runtime.BrowserOpenURL(a.ctx, href)
		return Result{"已打开本地预览", href}, nil
	case "publish":
		url, _ := p.URL()
		warning := "保留完整提交历史。"
		if p.LatestOnly {
			warning = "仅保留最新版本：将重写 gh-pages 历史，旧提交将不能从该分支回退。"
		}
		if previous := a.previousCount(p); previous > len(p.Selected) {
			warning += fmt.Sprintf("\n注意：比最近一次发布减少 %d 篇文章。", previous-len(p.Selected))
		}
		ok, e := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "确认发布到 GitHub Pages", Message: warning + "\n" + fmt.Sprintf("目标 %s · gh-pages\n%s\n\n将公开 %d 篇文章，共 %d 个文件，包含所引用的附件。未勾选的旧文章将下线，确认推送？", p.Repository, url, len(p.Selected), site.Files), Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
		if e != nil {
			return Result{}, e
		}
		if ok != "Yes" {
			return Result{"已取消推送", ""}, nil
		}
		hash, e := a.publisher.Publish(a.ctx, p, site)
		if e != nil {
			return Result{}, e
		}
		if logs := a.History(); len(logs) > 0 && logs[0].Result == "无变化" {
			return Result{"内容无变化，已跳过上传", ""}, nil
		}
		return Result{"已同步 gh-pages · " + hash[:8] + "，请在 GitHub Pages 确认部署状态", ""}, nil
	default:
		return Result{fmt.Sprintf("构建成功 · %d 篇文章，%d 个文件", len(p.Selected), site.Files), ""}, nil
	}
}

func (a *App) previousCount(p blog.Project) int {
	for _, r := range a.History() {
		if strings.EqualFold(r.Repository, p.Repository) && r.Result != "失败" {
			return r.Articles
		}
	}
	return 0
}
func main() {
	data := filepath.Join(os.Getenv("LOCALAPPDATA"), "SBBS")
	exe, err := hugoTool(data)
	if err != nil {
		fatal("无法加载 Hugo：" + err.Error())
		return
	}
	app := &App{data: data, generator: blog.Hugo{Data: data, Binary: exe}, publisher: blog.Pages{Data: data}}
	assets, _ := fs.Sub(ui, "frontend/dist")
	err = wails.Run(&options.App{Title: "正在启动 SBBS…", Width: 1280, Height: 850, MinWidth: 980, MinHeight: 680,
		AssetServer: &assetserver.Options{Assets: assets}, Bind: []interface{}{app},
		SingleInstanceLock: &options.SingleInstanceLock{UniqueId: "sbbs-097e1a17-310e-4510-8e75-662061d17ccb"},
		OnStartup:          func(ctx context.Context) { app.ctx = ctx },
		OnBeforeClose: func(ctx context.Context) bool {
			if !app.mu.TryLock() {
				return true
			}
			app.mu.Unlock()
			if !app.dirty.Load() {
				return false
			}
			choice, _ := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "未保存的修改", Message: "放弃编辑内容并退出？", Buttons: []string{"Yes", "No"}, DefaultButton: "No"})
			return !strings.EqualFold(choice, "yes")
		},
		OnShutdown: func(context.Context) { app.Stop() },
	})
	if err != nil {
		fatal(err.Error())
	}
}
func fatal(msg string) {
	body, _ := windows.UTF16PtrFromString(msg)
	title, _ := windows.UTF16PtrFromString("SBBS")
	windows.MessageBox(0, body, title, windows.MB_ICONERROR)
}
