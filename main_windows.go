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
	const digest = "fac82aa1984465c7db1e48141b4fada5f90989d13a5ef89f22fb138357e45fb9"
	path := filepath.Join(data, "tools", "0.147.9", "hugo.exe")
	if b, err := os.ReadFile(path); err == nil && fmt.Sprintf("%x", sha256.Sum256(b)) == digest {
		return path, nil
	}
	raw, err := tools.ReadFile("bundle/hugo_extended_0.147.9_windows-amd64.zip")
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
		p = blog.Project{Source: path, Title: filepath.Base(path), Theme: "松间", Selected: []string{}}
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
func (a *App) save(p blog.Project) error {
	if p.Source != a.project.Source {
		return errors.New("笔记目录已变更，请重新扫描")
	}
	if err := p.Validate(a.data); err != nil {
		return err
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
	site, err := a.generator.Build(a.ctx, p, draft)
	if err != nil {
		return Result{}, err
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
		ok, e := runtime.MessageDialog(a.ctx, runtime.MessageDialogOptions{Type: runtime.QuestionDialog, Title: "确认发布到 GitHub Pages", Message: fmt.Sprintf("目标 %s · gh-pages\n%s\n\n将公开 %d 篇文章，共 %d 个文件，包含所引用的附件。未勾选的旧文章将下线，历史提交仍会保留。确认推送？", p.Repository, url, len(p.Selected), site.Files), Buttons: []string{"Yes", "No"}, DefaultButton: "No", CancelButton: "No"})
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
		return Result{"已同步 gh-pages · " + hash[:8] + "，请在 GitHub Pages 确认部署状态", ""}, nil
	default:
		return Result{fmt.Sprintf("构建成功 · %d 篇文章，%d 个文件", len(p.Selected), site.Files), ""}, nil
	}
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
