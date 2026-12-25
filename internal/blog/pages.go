package blog

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Publisher interface {
	Publish(context.Context, Project, Site) (string, error)
}
type Pages struct{ Data string }
type Record struct {
	Time, Repository, Result, Commit string
	LatestOnly                       bool
	Articles, Files                  int
}

func (g Pages) Records() []Record {
	var records []Record
	if b, e := os.ReadFile(filepath.Join(g.Data, "history.json")); e == nil {
		_ = json.Unmarshal(b, &records)
	}
	return records
}
func (g Pages) record(r Record) error {
	list := append([]Record{r}, g.Records()...)
	if len(list) > 100 {
		list = list[:100]
	}
	data, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return Atomic(filepath.Join(g.Data, "history.json"), data)
}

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
	remote := "https://github.com/" + p.Repository + ".git"
	previous, _ := os.ReadFile(filepath.Join(g.Data, "receipts", ID(strings.ToLower(remote))))
	hash, err := g.pushMode(ctx, remote, s, p.LatestOnly)
	result := "已推送"
	if err != nil {
		result = "失败"
	} else if hash == string(previous) {
		result = "无变化"
	}
	logErr := g.record(Record{time.Now().Format("2006-01-02 15:04"), p.Repository, result, hash, p.LatestOnly, len(p.Selected), s.Files})
	if err == nil && logErr != nil {
		return hash, fmt.Errorf("已同步，但写入日志失败：%w", logErr)
	}
	return hash, err
}
func (g Pages) push(ctx context.Context, remote string, s Site) (string, error) {
	return g.pushMode(ctx, remote, s, false)
}
func (g Pages) pushMode(ctx context.Context, remote string, s Site, latest bool) (string, error) {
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
		if !latest {
			if _, err = git("update-ref", branch, head); err != nil {
				return "", err
			}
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
		b, e := git("rev-parse", "FETCH_HEAD^{tree}")
		if e != nil {
			return "", e
		}
		if a == b {
			// A shallow fetch hides parent links from rev-list, so inspect the raw commit.
			commit, e := git("cat-file", "commit", "FETCH_HEAD")
			if e != nil {
				return "", e
			}
			header, _, _ := strings.Cut(commit, "\n\n")
			if !latest || !strings.Contains(header, "\nparent ") {
				return head, nil
			}
		}
	}
	if _, err = git("-c", "user.name=SBBS", "-c", "user.email=sbbs@users.noreply.github.com", "commit", "-q", "-m", "Publish static site"); err != nil {
		return "", err
	}
	hash, err := git("rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	args := []string{"push"}
	if latest {
		// HEAD is an orphan. Require an exact remote match, including first publication.
		args = append(args, "--force-with-lease="+branch+":"+head)
	}
	if _, err = git(append(args, remote, "HEAD:"+branch)...); err != nil {
		return "", err
	}
	if err = Atomic(receipt, []byte(hash)); err != nil {
		return "", fmt.Errorf("已推送 %s，但无法保存本机记录：%w", hash, err)
	}
	return hash, nil
}
