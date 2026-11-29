// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

// Package web serves the game over HTTP: handlers, templates and static files.
package web

import (
	"bytes"
	"embed"
	"html/template"
	"io/fs"
	"log/slog"
	"net/http"
	"time"

	"github.com/playbymail/shintolin/internal/cerrs"
	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

const (
	// ErrNoStore is returned by NewHandler when Config has no Store.
	ErrNoStore = cerrs.Error("web: no store")
	// ErrNoData is returned by NewHandler when Config has no Data.
	ErrNoData = cerrs.Error("web: no static data")
)

// static holds the files that the Ruby original served straight from its
// directory: shintolin.css, faq.html and images/.
//
//go:embed static
var static embed.FS

// templates holds the pages. news.html is the list of updates from the end
// of index.cgi; it is included as it stands and is not a template.
//
//go:embed templates
var templates embed.FS

// maxFormBytes limits the body of a posted form.
const maxFormBytes = 64 << 10

// Links are the addresses of services outside the game. A link that is
// empty is left off the pages. The originals pointed at services of 2010.
type Links struct {
	Forum  string
	Wiki   string
	Source string
	Donate string
}

// Config holds what the handlers need.
type Config struct {
	// Store is the database. Required.
	Store *store.Store
	// Data is the static game data. Required.
	Data *data.Data
	// Now is the clock; time.Now if nil.
	Now func() time.Time
	// Rand is the random source; unpredictably seeded if nil.
	Rand *game.Rand
	// TrustProxy makes the server take the client's address and scheme
	// from the X-Forwarded-For and X-Forwarded-Proto headers. Set it only
	// behind a reverse proxy that sets them, or any client can lie.
	TrustProxy bool
	// MaxOnline is how many players may be online at once: logged in with
	// a session that has not expired. A login that would pass it is
	// refused, except for an administrator, a donor, or a player who is
	// online already. 0 is no limit.
	MaxOnline int
	Links     Links
	// Logger records errors the client is not shown; slog.Default if nil.
	Logger *slog.Logger
}

// server is the state the handlers share.
type server struct {
	cfg    Config
	tmpl   *template.Template
	news   template.HTML
	logins *loginLimiter
}

// NewHandler returns the handler for the whole site.
//
// URLs keep the names they had under the Ruby CGI scripts, so the stylesheet
// is /shintolin.css and not /static/shintolin.css.
func NewHandler(cfg Config) (http.Handler, error) {
	if cfg.Store == nil {
		return nil, ErrNoStore
	}
	if cfg.Data == nil {
		return nil, ErrNoData
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Rand == nil {
		cfg.Rand = game.NewRandomRand()
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}

	pages := []string{"index", "game", "chat", "skills", "map", "settle", "profile",
		"settlement", "rankings", "world", "edit-map", "terrain", "markov"}
	for i, name := range pages {
		pages[i] = "templates/" + name + ".html"
	}
	tmpl, err := template.ParseFS(templates, pages...)
	if err != nil {
		return nil, err
	}
	news, err := templates.ReadFile("templates/news.html")
	if err != nil {
		return nil, err
	}
	s := &server{cfg: cfg, tmpl: tmpl, news: template.HTML(news), logins: newLoginLimiter()}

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

	mux.HandleFunc("GET /{$}", s.index)
	mux.HandleFunc("GET /index.cgi", s.index)
	mux.HandleFunc("POST /signup.cgi", s.signup)
	mux.HandleFunc("GET /game.cgi", s.game)
	mux.HandleFunc("POST /game.cgi", s.game)
	mux.HandleFunc("GET /chat.cgi", s.chat)
	mux.HandleFunc("POST /chat.cgi", s.chat)
	mux.HandleFunc("GET /skills.cgi", s.skills)
	mux.HandleFunc("POST /skills.cgi", s.skills)
	mux.HandleFunc("GET /map.cgi", s.bigMap)
	mux.HandleFunc("GET /settle.cgi", s.settle)
	mux.HandleFunc("GET /profile.cgi", s.profile)
	mux.HandleFunc("POST /profile.cgi", s.profile)
	mux.HandleFunc("GET /settlement.cgi", s.settlement)
	mux.HandleFunc("POST /settlement.cgi", s.settlement)
	mux.HandleFunc("GET /rankings.cgi", s.rankingsHandler)
	mux.HandleFunc("GET /world.cgi", s.world)
	mux.HandleFunc("GET /edit-map.cgi", s.editMap)
	mux.HandleFunc("POST /edit-map.cgi", s.editMap)
	mux.HandleFunc("GET /terrain.cgi", s.terrains)
	mux.HandleFunc("GET /markov.cgi", s.markov)
	// Refuse a POST that a page of another site made the browser send.
	// This is the check that guards against cross-site request forgery
	// (PORTING.md section 5.5); the forms carried a per-session token as
	// well until cutover. It relies on GET changing nothing a player did,
	// which the method patterns above keep true: every action, edit and
	// logout is a POST.
	return http.NewCrossOriginProtection().Handler(redirectPHP(mux)), nil
}

// healthz reports that the server is up.
func healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

// render writes a page. The template runs into a buffer first, so a failure
// part-way through gives the client an error and not half a page.
func (s *server) render(w http.ResponseWriter, r *http.Request, name string, page any) {
	s.renderStatus(w, r, http.StatusOK, name, page)
}

// renderStatus is render with a status other than 200: a page that says
// what was asked for is not there.
func (s *server) renderStatus(w http.ResponseWriter, r *http.Request, status int, name string, page any) {
	var buf bytes.Buffer
	if err := s.tmpl.ExecuteTemplate(&buf, name, page); err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(buf.Bytes())
}

// fail logs an error the client can do nothing about and answers 500.
func (s *server) fail(w http.ResponseWriter, r *http.Request, err error) {
	s.cfg.Logger.ErrorContext(r.Context(), "request failed",
		"method", r.Method, "path", r.URL.Path, "err", err)
	http.Error(w, "Internal Server Error", http.StatusInternalServerError)
}

// parseForm reads a posted form of limited size. It answers the request and
// returns false if the form cannot be read.
func parseForm(w http.ResponseWriter, r *http.Request) bool {
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return false
	}
	return true
}
