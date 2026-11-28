// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func newTestHandler(t *testing.T) http.Handler {
	t.Helper()
	return newSite(t, Config{}).handler
}

func TestStaticFiles(t *testing.T) {
	h := newTestHandler(t)
	for _, tc := range []struct {
		path        string
		contentType string
		contains    string
	}{
		{"/healthz", "text/plain", "ok"},
		{"/shintolin.css", "text/css", "parchmentbg"},
		{"/faq.html", "text/html", "Shintolin"},
		{"/images/favicon.ico", "image/", ""},
		{"/images/parchmentbg.jpg", "image/jpeg", ""},
		{"/images/p_grass.jpg", "image/jpeg", ""},
	} {
		t.Run(tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			if got := rec.Header().Get("Content-Type"); !strings.HasPrefix(got, tc.contentType) {
				t.Errorf("Content-Type = %q, want prefix %q", got, tc.contentType)
			}
			if rec.Body.Len() == 0 {
				t.Error("empty body")
			}
			if tc.contains != "" && !strings.Contains(rec.Body.String(), tc.contains) {
				t.Errorf("body does not contain %q", tc.contains)
			}
		})
	}
}

// Every image the stylesheet names must be served.
func TestStylesheetImagesExist(t *testing.T) {
	h := newTestHandler(t)
	css, err := static.ReadFile("static/shintolin.css")
	if err != nil {
		t.Fatal(err)
	}
	found := 0
	for _, part := range strings.Split(string(css), "url('")[1:] {
		name, _, ok := strings.Cut(part, "'")
		if !ok {
			t.Fatalf("unterminated url( in stylesheet near %q", part[:min(len(part), 40)])
		}
		found++
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/"+name, nil))
		if rec.Code != http.StatusOK {
			t.Errorf("GET /%s: status = %d, want 200", name, rec.Code)
		}
	}
	if found == 0 {
		t.Error("no url() references found in the stylesheet; the test is not checking anything")
	}
}

func TestNotServed(t *testing.T) {
	h := newTestHandler(t)
	for _, tc := range []struct {
		method string
		path   string
		want   int
	}{
		{http.MethodGet, "/templates/index.html", http.StatusNotFound},
		{http.MethodGet, "/news.html", http.StatusNotFound},
		{http.MethodGet, "/images/", http.StatusNotFound},
		{http.MethodGet, "/images", http.StatusNotFound},
		{http.MethodGet, "/images/missing.jpg", http.StatusNotFound},
		{http.MethodGet, "/static/shintolin.css", http.StatusNotFound},
		{http.MethodGet, "/web.go", http.StatusNotFound},
		{http.MethodPost, "/shintolin.css", http.StatusMethodNotAllowed},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
			if rec.Code != tc.want {
				t.Errorf("status = %d, want %d", rec.Code, tc.want)
			}
		})
	}
}
