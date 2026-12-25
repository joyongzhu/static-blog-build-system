package blog

import (
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Preview struct {
	server   *http.Server
	draftDir string
}

func (p *Preview) Stop() {
	if p.server != nil {
		p.server.Close()
		p.server = nil
	}
	if p.draftDir != "" {
		os.RemoveAll(p.draftDir)
		p.draftDir = ""
	}
}
func (p *Preview) Start(site Site, draft bool) (string, error) {
	p.Stop()
	if draft {
		p.draftDir = filepath.Dir(site.Dir)
	}
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		p.Stop()
		return "", err
	}
	host := l.Addr().String()
	files := http.StripPrefix(strings.TrimSuffix(site.Prefix, "/"), http.FileServer(http.Dir(site.Dir)))
	p.server = &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host != host || !strings.HasPrefix(r.URL.Path, site.Prefix) {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	})}
	go p.server.Serve(l)
	return "http://" + host + site.Prefix, nil
}
