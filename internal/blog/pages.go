package blog

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

type Publisher interface {
	Publish(context.Context, Project, Site) (string, error)
}
type Pages struct{ Data string }

func snapshot(root string) (map[string]string, error) {
	files := map[string]string{}
	err := filepath.WalkDir(root, func(file string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if strings.EqualFold(d.Name(), ".git") || d.Type()&os.ModeSymlink != 0 {
			return errors.New("构建目录中存在不允许上传的文件")
		}
		if d.IsDir() {
			return nil
		}
		if !d.Type().IsRegular() {
			return errors.New("静态目录只允许普通文件")
		}
		name, e := filepath.Rel(root, file)
		if e != nil {
			return e
		}
		f, e := os.Open(file)
		if e != nil {
			return e
		}
		defer f.Close()
		hash := sha256.New()
		if _, e = io.Copy(hash, f); e != nil {
			return e
		}
		files[name] = fmt.Sprintf("%x", hash.Sum(nil))
		return nil
	})
	return files, err
}
func (g Pages) Publish(ctx context.Context, p Project, s Site) (string, error) {
	url, e := p.URL()
	if e != nil || p.Repository == "" || !strings.HasSuffix(url, s.Prefix) {
		return "", errors.New("请检查 GitHub 目标仓库并重新构建")
	}
	return g.push(ctx, "https://github.com/"+p.Repository+".git", s)
}
func (g Pages) push(ctx context.Context, remote string, s Site) (string, error) {
	const branch = "refs/heads/gh-pages"
	receipt := filepath.Join(g.Data, "receipts", ID(strings.ToLower(remote)))
	previous, err := os.ReadFile(receipt)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	dir, err := os.MkdirTemp("", "sbbs-git-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(dir)
	git := func(args ...string) (string, error) { return run(ctx, dir, "git", args...) }
	if _, err = git("init", "-q", "-b", "gh-pages"); err != nil {
		return "", err
	}
	result, err := git("ls-remote", "--refs", remote, branch)
	if err != nil {
		return "", err
	}
	head, _, _ := strings.Cut(result, "\t")
	if strings.TrimSpace(string(previous)) != head {
		return "", errors.New("gh-pages 已存在或被其他客户端修改，已停止发布。请检查远程历史")
	}
	if head != "" {
		if _, err = git("fetch", "--no-tags", "--depth=1", remote, branch); err != nil {
			return "", err
		}
		current, e := git("rev-parse", "FETCH_HEAD")
		if e != nil || current != head {
			return "", errors.New("远程分支有变化，请重新检查")
		}
		if _, err = git("update-ref", branch, head); err != nil {
			return "", err
		}
	}
	// Only copy the exact files that were built and confirmed, never additional files.
	if s.manifest == nil {
		return "", errors.New("请先构建")
	}
	for name, want := range s.manifest {
		b, e := os.ReadFile(filepath.Join(s.Dir, name))
		if e != nil {
			return "", e
		}
		if fmt.Sprintf("%x", sha256.Sum256(b)) != want {
			return "", errors.New("构建产物已修改，请重新构建")
		}
		dest := filepath.Join(dir, name)
		if e = os.MkdirAll(filepath.Dir(dest), 0700); e != nil {
			return "", e
		}
		if e = os.WriteFile(dest, b, 0600); e != nil {
			return "", e
		}
	}
	if _, err = git("add", "-f", "--", "."); err != nil {
		return "", err
	}
	if head != "" {
		a, e := git("write-tree")
		if e != nil {
			return "", e
		}
		b, e := git("rev-parse", "HEAD^{tree}")
		if e != nil {
			return "", e
		}
		if a == b {
			return head, nil
		}
	}
	if _, err = git("-c", "user.name=SBBS", "-c", "user.email=sbbs@users.noreply.github.com", "commit", "-q", "-m", "Publish static site"); err != nil {
		return "", err
	}
	hash, err := git("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	if _, err = git("push", remote, "HEAD:"+branch); err != nil {
		return "", err
	}
	if err = Atomic(receipt, []byte(hash)); err != nil {
		return "", fmt.Errorf("已推送 %s，但无法保存本机记录：%w", hash, err)
	}
	return hash, nil
}
