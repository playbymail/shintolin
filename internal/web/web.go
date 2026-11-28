// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web serves the game over HTTP: handlers, templates and static files.
package web

import (
	"embed"
	"io/fs"
	"net/http"
)

// static holds the files that the Ruby original served straight from its
// directory: shintolin.css, faq.html and images/.
//
//go:embed static
var static embed.FS

// Config holds the settings the handlers need.
type Config struct {
	// TrustProxy makes the server take the client address from the
	// X-Forwarded-For header. Nothing reads the client address yet; the
	// rate limit that does arrives with the accounts phase.
	TrustProxy bool
}

// NewHandler returns the handler for the whole site.
//
// URLs keep the names they had under the Ruby CGI scripts, so the stylesheet
// is /shintolin.css and not /static/shintolin.css.
func NewHandler(cfg Config) (http.Handler, error) {
	files, err := fs.Sub(static, "static")
	if err != nil {
		return nil, err
	}
	fileServer := http.FileServerFS(files)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", healthz)
	mux.Handle("GET /shintolin.css", fileServer)
	mux.Handle("GET /faq.html", fileServer)
	// One path segment only: /images/ itself does not match, so the file
	// server never renders a directory listing.
	mux.Handle("GET /images/{file}", fileServer)
	return mux, nil
}

// healthz reports that the server is up.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
