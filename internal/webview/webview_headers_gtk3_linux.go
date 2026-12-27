//go:build !android && cgo && (loong64 || (guigo_gtk3 && (amd64 || arm64)))

package webview

import (
	"net/http"
	"strings"

	"github.com/xiaoqidun/guigo"
)

// GTK 3 没有 GTK 4 宿主的资源拦截规则，保留旧桌面端的同源策略。
func setGTK3Headers(header http.Header, documentResource bool) {
	if documentResource {
		header.Set("Content-Security-Policy", "sandbox; default-src 'none'")
		return
	}
	header.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' blob: data:; font-src 'self' blob: data:; media-src 'self' blob: data:; connect-src 'self' blob: data:; worker-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
}

func configureGTK3Resources(options *guigo.WindowOptions) {
	// GTK 3 通过回环 HTTP 访问资源，页面和文档都要带上内容安全策略。
	options.FastResourceHandler = nil
	handler := options.ResourceHandler
	options.ResourceHandler = func(r *http.Request) (*guigo.Resource, error) {
		res, err := handler(r)
		document := strings.HasPrefix(r.URL.Path, "/__native/")
		if res != nil && (document || strings.HasPrefix(res.ContentType, "text/html")) {
			if res.Header == nil {
				res.Header = make(http.Header)
			}
			setGTK3Headers(res.Header, document)
		}
		return res, err
	}
}
