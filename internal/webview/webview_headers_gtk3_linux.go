//go:build !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

package webview

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"

	"github.com/xiaoqidun/guigo"
)

// GTK 3 没有 GTK 4 宿主的资源拦截规则，保留旧桌面端的同源策略。
func setGTK3Headers(header http.Header, documentResource bool, index []byte) {
	if documentResource {
		header.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		return
	}
	// 首页内联了当前窗口的主题和设置，只允许执行这段初始化脚本。
	scripts := "'self'"
	if _, tail, ok := bytes.Cut(index, []byte("<script>")); ok {
		if init, _, ok := bytes.Cut(tail, []byte("</script>")); ok && bytes.HasPrefix(init, []byte("window.__OFDGO_HOST_DARK__=")) {
			sum := sha256.Sum256(init)
			scripts += " 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
		}
	}
	header.Set("Content-Security-Policy", "default-src 'self'; script-src "+scripts+"; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; font-src 'self' blob: data:; media-src 'self' blob: data:; connect-src 'self' blob: data:; worker-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
}

func protectGTK3Resource(res *guigo.Resource, path string) {
	if res == nil || res.StatusCode == http.StatusNotModified {
		return
	}
	document := strings.HasPrefix(path, "/__native/")
	if !document && !strings.HasPrefix(res.ContentType, "text/html") {
		return
	}
	if res.Header == nil {
		res.Header = make(http.Header)
	}
	setGTK3Headers(res.Header, document, res.Bytes)
}

func configureGTK3Resources(options *guigo.WindowOptions) {
	fast := options.FastResourceHandler
	options.FastResourceHandler = func(req *guigo.FastResourceRequest) (*guigo.Resource, bool) {
		res, hit := fast(req)
		if hit {
			path, _ := extractFastURLPath(req.URL)
			protectGTK3Resource(res, path)
		}
		return res, hit
	}
	handler := options.ResourceHandler
	options.ResourceHandler = func(r *http.Request) (*guigo.Resource, error) {
		res, err := handler(r)
		protectGTK3Resource(res, r.URL.Path)
		return res, err
	}
}
