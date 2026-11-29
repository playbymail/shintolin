// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package web

import (
	"crypto/md5"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/playbymail/shintolin/internal/data"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// site is a handler over a new database, with a clock the test moves.
type site struct {
	t       *testing.T
	handler http.Handler
	store   *store.Store
	now     time.Time
}

// newSite builds a site. cfg supplies the settings under test; the store,
// the data, the clock and the random source are filled in.
func newSite(t *testing.T, cfg Config) *site {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	d, err := data.Load()
	if err != nil {
		t.Fatal(err)
	}
	s := &site{t: t, store: st, now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
	cfg.Store, cfg.Data = st, d
	cfg.Now = func() time.Time { return s.now }
	cfg.Rand = game.NewRand(1, 2)
	cfg.Logger = slog.New(slog.NewTextHandler(io.Discard, nil))
	if s.handler, err = NewHandler(cfg); err != nil {
		t.Fatalf("NewHandler: %v", err)
	}
	return s
}

// request describes one request; the zero value of each field is left out.
type request struct {
	method, path string
	form         url.Values
	cookie       *http.Cookie
	remoteAddr   string
	header       http.Header
}

func (s *site) do(req request) *httptest.ResponseRecorder {
	s.t.Helper()
	var body io.Reader
	if req.form != nil {
		body = strings.NewReader(req.form.Encode())
	}
	r := httptest.NewRequest(req.method, req.path, body)
	if req.form != nil {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	for name, values := range req.header {
		r.Header[name] = values
	}
	if req.cookie != nil {
		r.AddCookie(req.cookie)
	}
	if req.remoteAddr != "" {
		r.RemoteAddr = req.remoteAddr
	}
	rec := httptest.NewRecorder()
	s.handler.ServeHTTP(rec, r)
	return rec
}

func (s *site) get(path string, cookie *http.Cookie) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.do(request{method: http.MethodGet, path: path, cookie: cookie})
}

func (s *site) post(path string, form url.Values, cookie *http.Cookie) *httptest.ResponseRecorder {
	s.t.Helper()
	return s.do(request{method: http.MethodPost, path: path, form: form, cookie: cookie})
}

// wantRedirect checks that rec is a 303 to the given location.
func wantRedirect(t *testing.T, rec *httptest.ResponseRecorder, location string) {
	t.Helper()
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != location {
		t.Fatalf("status %d to %q; want 303 to %q", rec.Code, rec.Header().Get("Location"), location)
	}
}

// sessionCookieOf returns the session cookie a response set, or nil.
func sessionCookieOf(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == sessionCookie {
			return c
		}
	}
	return nil
}

func signupForm(name, password string) url.Values {
	return url.Values{
		"username": {name}, "email": {"p@example.com"},
		"password_1": {password}, "password_2": {password}, "settlement": {"0"},
	}
}

// signUp creates an account through the form.
func (s *site) signUp(name, password string) {
	s.t.Helper()
	rec := s.post("/signup.cgi", signupForm(name, password), nil)
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusSeeOther || !strings.Contains(loc, "msg=account_made") {
		s.t.Fatalf("signup: status %d to %q", rec.Code, loc)
	}
}

// logIn logs in through the form and returns the session cookie.
func (s *site) logIn(name, password string) *http.Cookie {
	s.t.Helper()
	rec := s.post("/game.cgi", url.Values{"username": {name}, "password": {password}}, nil)
	wantRedirect(s.t, rec, "/game.cgi")
	c := sessionCookieOf(rec)
	if c == nil || c.Value == "" {
		s.t.Fatal("login set no session cookie")
	}
	return c
}

func (s *site) user(name string) *store.User {
	s.t.Helper()
	var u *store.User
	err := s.store.View(s.t.Context(), func(tx *store.Tx) (err error) {
		u, err = tx.UserByName(name)
		return err
	})
	if err != nil {
		s.t.Fatalf("user %s: %v", name, err)
	}
	return u
}

func (s *site) update(fn func(tx *store.Tx) error) {
	s.t.Helper()
	if err := s.store.Update(s.t.Context(), fn); err != nil {
		s.t.Fatal(err)
	}
}

func TestNewHandlerNeedsStoreAndData(t *testing.T) {
	if _, err := NewHandler(Config{}); !errors.Is(err, ErrNoStore) {
		t.Errorf("err = %v, want ErrNoStore", err)
	}
	s := newSite(t, Config{})
	if _, err := NewHandler(Config{Store: s.store}); !errors.Is(err, ErrNoData) {
		t.Errorf("err = %v, want ErrNoData", err)
	}
}

func TestIndex(t *testing.T) {
	s := newSite(t, Config{})
	s.update(func(tx *store.Tx) error {
		open, err := tx.CreateSettlement("Dunmoor", 0, 0, s.now)
		if err != nil {
			return err
		}
		st, _ := tx.SettlementByID(open)
		st.AllowNewUsers, st.Motto = true, "Onward & <up>"
		if err := tx.UpdateSettlement(st); err != nil {
			return err
		}
		if _, err := tx.CreateSettlement("Closedville", 9, 9, s.now); err != nil {
			return err
		}
		for x := range 4 {
			if err := tx.SetTile(store.Tile{X: x, RegionID: 1, HP: 3, Terrain: 1}); err != nil {
				return err
			}
		}
		return nil
	})
	s.signUp("Ug", "secret")

	for _, path := range []string{"/", "/index.cgi"} {
		rec := s.get(path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s: status %d", path, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{
			"<title>Shintolin - Home</title>",
			"<b>Active Users: 1</b>", "<b>Settlements: 2</b>", "<b>Map: 4 squares</b>",
			`<form method='POST' action='game.cgi'>`, `<form method='POST' action='signup.cgi'>`,
			`<option value="1">Dunmoor, Onward &amp; &lt;up&gt;</option>`,
			"<div class='news'>", "<h4>16th March 2009</h4>",
		} {
			if !strings.Contains(body, want) {
				t.Errorf("GET %s: body lacks %q", path, want)
			}
		}
		// A closed settlement is not offered, and with no links set none
		// of the outside services is linked.
		for _, not := range []string{"Closedville", ">Forum<", ">Help/Wiki<", ">Donate<", "paypal", "Incorrect username"} {
			if strings.Contains(body, not) {
				t.Errorf("GET %s: body has %q", path, not)
			}
		}
	}

	if rec := s.get("/nosuchpage", nil); rec.Code != http.StatusNotFound {
		t.Errorf("GET /nosuchpage: status %d, want 404", rec.Code)
	}
}

func TestIndexMessages(t *testing.T) {
	s := newSite(t, Config{})
	for msg, want := range map[string]string{
		"bad_pw":         "<b>Incorrect username or password</b>",
		"too_long":       "<b>Username or password too long</b>",
		"too_short":      "<b>Username or password too short</b>",
		"name_taken":     "<b>Username is already taken</b>",
		"pw_not_match":   "<b>Passwords do not match</b>",
		"bad_name":       "<b>Username contains characters that cannot be used</b>",
		"bad_email":      "<b>E-mail address too long</b>",
		"too_many_tries": "<b>Too many failed sign-ins; try again in a few minutes</b>",
	} {
		body := s.get("/index.cgi?msg="+msg, nil).Body.String()
		if !strings.Contains(body, want) {
			t.Errorf("msg=%s: body lacks %q", msg, want)
		}
	}

	// The name comes back from the query string, so it must be escaped.
	body := s.get("/index.cgi?msg=account_made&username="+url.QueryEscape("<script>x</script>"), nil).Body.String()
	if strings.Contains(body, "<script>x") {
		t.Error("the username was written to the page unescaped")
	}
	if !strings.Contains(body, "Player &lt;script&gt;x&lt;/script&gt; created! You may now log in.</b>") {
		t.Error("the account-made message is missing")
	}
	if strings.Contains(body, "action='signup.cgi'") {
		t.Error("the signup form is still shown after an account was made")
	}

	// The settlement chosen before a failed signup is selected again.
	s.update(func(tx *store.Tx) error {
		for _, name := range []string{"A", "B"} {
			id, err := tx.CreateSettlement(name, 0, 0, s.now)
			if err != nil {
				return err
			}
			st, _ := tx.SettlementByID(id)
			st.AllowNewUsers = true
			if err := tx.UpdateSettlement(st); err != nil {
				return err
			}
		}
		return nil
	})
	body = s.get("/index.cgi?settlement=2&msg=too_short", nil).Body.String()
	if !strings.Contains(body, `<option value="2" selected="yes">B, </option>`) || strings.Contains(body, `value="1" selected`) {
		t.Error("settlement 2 is not the one selected")
	}
}

func TestLinks(t *testing.T) {
	s := newSite(t, Config{Links: Links{
		Forum: "https://forum.example.com", Wiki: "https://wiki.example.com",
		Source: "https://src.example.com", Donate: "https://donate.example.com",
	}})
	body := s.get("/", nil).Body.String()
	for _, want := range []string{
		`<a class="buttonlink" href="https://forum.example.com">Forum</a>`,
		`<a class="buttonlink" href="https://wiki.example.com">Help/Wiki</a>`,
		`<a href='https://src.example.com'>open-source</a>`,
		`<a class="buttonlink" href="https://donate.example.com">Donate</a>`,
	} {
		if !strings.Contains(body, want) {
			t.Errorf("body lacks %q", want)
		}
	}
}

func TestSignupChecks(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")

	long := strings.Repeat("x", 25)
	for _, tc := range []struct {
		name string
		edit func(form url.Values)
		msg  string
	}{
		{"name too long", func(f url.Values) { f.Set("username", long) }, "too_long"},
		{"password too long", func(f url.Values) {
			f.Set("password_1", strings.Repeat("p", 73))
			f.Set("password_2", strings.Repeat("p", 73))
		}, "too_long"},
		{"name too short", func(f url.Values) { f.Set("username", "x") }, "too_short"},
		{"name only spaces", func(f url.Values) { f.Set("username", "     ") }, "too_short"},
		{"password too short", func(f url.Values) { f.Set("password_1", "abc"); f.Set("password_2", "abc") }, "too_short"},
		{"name with a control character", func(f url.Values) { f.Set("username", "O\x00g") }, "bad_name"},
		{"name with a newline", func(f url.Values) { f.Set("username", "O\ng") }, "bad_name"},
		{"e-mail too long", func(f url.Values) { f.Set("email", strings.Repeat("e", 101)) }, "bad_email"},
		{"name taken", func(f url.Values) { f.Set("username", "UG") }, "name_taken"},
		// As in the Ruby, a taken name is reported before unequal passwords.
		{"name taken and passwords differ", func(f url.Values) { f.Set("username", "ug"); f.Set("password_2", "other") }, "name_taken"},
		{"passwords differ", func(f url.Values) { f.Set("password_2", "other") }, "pw_not_match"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			form := signupForm("Og", "secret")
			form.Set("settlement", "7")
			tc.edit(form)
			rec := s.post("/signup.cgi", form, nil)
			wantRedirect(t, rec, "/index.cgi?msg="+tc.msg+"&settlement=7")
		})
	}

	// None of those created Og.
	s.update(func(tx *store.Tx) error {
		if _, err := tx.UserByName("Og"); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("Og exists: %v", err)
		}
		return nil
	})

	if rec := s.get("/signup.cgi", nil); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("GET /signup.cgi: status %d, want 405", rec.Code)
	}
}

func TestSignupCreatesThePlayer(t *testing.T) {
	s := newSite(t, Config{})
	form := signupForm("  Ug the Bold  ", "secret")
	rec := s.post("/signup.cgi", form, nil)
	wantRedirect(t, rec, "/index.cgi?msg=account_made&settlement=0&username=Ug+the+Bold")
	if c := sessionCookieOf(rec); c != nil {
		t.Error("signing up logged the player in; the Ruby did not")
	}

	u := s.user("Ug the Bold")
	if u.Password == "secret" || isMD5Hex(u.Password) || !strings.HasPrefix(u.Password, "$2") {
		t.Errorf("stored password %q is not a bcrypt hash", u.Password)
	}
	if u.X < -20 || u.X > 19 || u.Y < -20 || u.Y > 19 {
		t.Errorf("starts at %d,%d, outside the starting square", u.X, u.Y)
	}
	s.update(func(tx *store.Tx) error {
		acct, err := tx.AccountByID(u.ID)
		if err != nil {
			return err
		}
		if acct.Email != "p@example.com" || !acct.Joined.Equal(s.now) {
			t.Errorf("account = %+v", *acct)
		}
		inv, err := tx.Inventory(u.ID)
		if err != nil {
			return err
		}
		if len(inv) != 1 || inv[0].Amount != game.StartingNoobcakes {
			t.Errorf("inventory = %+v, want 9 noobcakes", inv)
		}
		return nil
	})
}

func TestSignupIntoASettlement(t *testing.T) {
	s := newSite(t, Config{})
	var home int
	s.update(func(tx *store.Tx) (err error) {
		if home, err = tx.CreateSettlement("Dunmoor", 300, 300, s.now); err != nil {
			return err
		}
		st, _ := tx.SettlementByID(home)
		st.AllowNewUsers = true
		return tx.UpdateSettlement(st)
	})
	form := signupForm("Ug", "secret")
	form.Set("settlement", "1")
	wantRedirect(t, s.post("/signup.cgi", form, nil), "/index.cgi?msg=account_made&settlement=1&username=Ug")
	u := s.user("Ug")
	if u.X < 298 || u.X > 302 || u.Y < 298 || u.Y > 302 {
		t.Errorf("starts at %d,%d, not by the totem", u.X, u.Y)
	}
	s.update(func(tx *store.Tx) error {
		if acct, _ := tx.AccountByID(u.ID); acct.SettlementID != home {
			t.Errorf("settlement = %d, want %d", acct.SettlementID, home)
		}
		return nil
	})
}

// The phase's test: a new player can sign up, log in and log out.
func TestSignUpLogInLogOut(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")

	// Not logged in: the game sends the browser back to the home page.
	wantRedirect(t, s.get("/game.cgi", nil), "/index.cgi?msg=bad_pw")

	cookie := s.logIn("ug", "secret") // names match without regard to case
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode || cookie.Path != "/" {
		t.Errorf("cookie = %+v; want HttpOnly, SameSite=Lax, Path=/", cookie)
	}
	if cookie.Secure {
		t.Error("cookie is Secure on a plain HTTP request")
	}
	if strings.Contains(cookie.Value, s.user("Ug").Password) {
		t.Error("the cookie holds the password hash")
	}

	rec := s.get("/game.cgi", cookie)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /game.cgi: status %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, ">Ug</a>") || !strings.Contains(body, `value="Log out"`) {
		t.Errorf("game page lacks the name or the log out button:\n%s", body)
	}
	if strings.Contains(body, "ipwarning") {
		t.Error("IP warning shown on the first hit")
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", got)
	}

	// Log out.
	form := url.Values{"action": {"log out"}}
	rec = s.post("/game.cgi", form, cookie)
	wantRedirect(t, rec, "/index.cgi")
	if c := sessionCookieOf(rec); c == nil || c.MaxAge >= 0 {
		t.Errorf("log out did not clear the cookie: %+v", c)
	}

	// The old cookie is dead, not merely forgotten by the browser.
	wantRedirect(t, s.get("/game.cgi", cookie), "/index.cgi?msg=bad_pw")
}

func TestLoginFailures(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	stored := s.user("Ug").Password

	for _, tc := range []struct{ name, user, password string }{
		{"wrong password", "Ug", "wrong"},
		{"empty password", "Ug", ""},
		{"unknown user", "Nobody", "secret"},
		{"empty name", "", "secret"},
		{"the stored hash as the password", "Ug", stored},
		{"password too long for bcrypt", "Ug", "secret" + strings.Repeat("x", 80)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := s.post("/game.cgi", url.Values{"username": {tc.user}, "password": {tc.password}}, nil)
			wantRedirect(t, rec, "/index.cgi?msg=bad_pw")
			if c := sessionCookieOf(rec); c != nil {
				t.Errorf("a failed login set a cookie: %+v", c)
			}
		})
	}

	// The Ruby accepted a name and password in the query string.
	rec := s.get("/game.cgi?username=Ug&password=secret", nil)
	wantRedirect(t, rec, "/index.cgi?msg=bad_pw")
	if c := sessionCookieOf(rec); c != nil {
		t.Error("a GET logged the player in")
	}
}

// A forged log out does nothing, and a real one needs no token from the
// page: http.CrossOriginProtection tells them apart.
func TestForgedLogOut(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	cookie := s.logIn("Ug", "secret")
	logOut := url.Values{"action": {"log out"}}

	for name, header := range map[string]http.Header{
		"cross site":     {"Sec-Fetch-Site": {"cross-site"}},
		"origin differs": {"Origin": {"https://evil.example"}},
	} {
		rec := s.do(request{method: http.MethodPost, path: "/game.cgi", form: logOut, cookie: cookie, header: header})
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", name, rec.Code)
		}
	}
	if rec := s.get("/game.cgi", cookie); rec.Code != http.StatusOK {
		t.Fatalf("session lost to a forged log out: status %d", rec.Code)
	}

	rec := s.do(request{method: http.MethodPost, path: "/game.cgi", form: logOut, cookie: cookie,
		header: http.Header{"Sec-Fetch-Site": {"same-origin"}}})
	wantRedirect(t, rec, "/index.cgi")
	wantRedirect(t, s.get("/game.cgi", cookie), "/index.cgi?msg=bad_pw")
}

func TestSessionExpiry(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	cookie := s.logIn("Ug", "secret")

	// Each use pushes the expiry back.
	for range 3 {
		s.now = s.now.Add(sessionLifetime - time.Minute)
		if rec := s.get("/game.cgi", cookie); rec.Code != http.StatusOK {
			t.Fatalf("session expired while in use: status %d", rec.Code)
		}
	}
	s.now = s.now.Add(sessionLifetime)
	rec := s.get("/game.cgi", cookie)
	wantRedirect(t, rec, "/index.cgi?msg=bad_pw")
	if c := sessionCookieOf(rec); c == nil || c.MaxAge >= 0 {
		t.Error("the dead cookie was not cleared")
	}

	// The next login sweeps the expired row away.
	s.logIn("Ug", "secret")
	s.update(func(tx *store.Tx) error {
		if _, err := tx.SessionByTokenHash(hashToken(cookie.Value), s.now.Add(-24*time.Hour)); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("expired session still stored: %v", err)
		}
		return nil
	})
}

// MaxOnline turns away a login that would put too many players online,
// but never an administrator, a donor, or a player already online.
func TestMaxOnline(t *testing.T) {
	s := newSite(t, Config{MaxOnline: 2})
	for _, name := range []string{"Ug", "Og", "Ag", "Chief", "Patron"} {
		s.signUp(name, "secret")
	}
	s.update(func(tx *store.Tx) error {
		return errors.Join(tx.SetAdmin(s.user("Chief").ID, true), tx.SetDonated(s.user("Patron").ID, true))
	})
	refused := func(name string) {
		t.Helper()
		rec := s.post("/game.cgi", url.Values{"username": {name}, "password": {"secret"}}, nil)
		wantRedirect(t, rec, "/index.cgi?msg=world_full")
		if c := sessionCookieOf(rec); c != nil {
			t.Errorf("%s was refused but given a session cookie", name)
		}
	}
	home := func() string {
		t.Helper()
		return s.get("/index.cgi?msg=world_full", nil).Body.String()
	}

	if body := home(); !strings.Contains(body, "Online now: 0 of 2") {
		t.Errorf("home page lacks the empty count:\n%s", body)
	}
	s.logIn("Ug", "secret")
	og := s.logIn("Og", "secret")
	refused("Ag")
	body := home()
	if !strings.Contains(body, "Online now: 2 of 2") || !strings.Contains(body, "The world is full: 2 players are online") {
		t.Errorf("home page lacks the full count or the message:\n%s", body)
	}

	// Logging in again from another browser adds nobody.
	s.logIn("Ug", "secret")
	// Administrators and donors are let in past the limit, and counted.
	s.logIn("Chief", "secret")
	s.logIn("Patron", "secret")
	if body := home(); !strings.Contains(body, "Online now: 4 of 2") {
		t.Errorf("home page lacks the count past the limit:\n%s", body)
	}
	refused("Ag")

	// Logging out, or a session running out, frees a place. Ug's, Chief's
	// and Patron's run out; Og's is kept alive by use, then ended.
	s.now = s.now.Add(sessionLifetime / 2)
	if rec := s.get("/game.cgi", og); rec.Code != http.StatusOK {
		t.Fatalf("Og's session: status %d", rec.Code)
	}
	s.now = s.now.Add(sessionLifetime/2 + time.Second)
	s.logIn("Ag", "secret")
	refused("Ug")
	wantRedirect(t, s.post("/game.cgi", url.Values{"action": {"log out"}}, og), "/index.cgi")
	s.logIn("Ug", "secret")
}

// With no MaxOnline, the home page shows the count and no limit.
func TestOnlineCountWithoutLimit(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	s.logIn("Ug", "secret")
	body := s.get("/index.cgi", nil).Body.String()
	if !strings.Contains(body, "<b>Online now: 1</b>") {
		t.Errorf("home page lacks the count:\n%s", body)
	}
}

// Logging in from a browser that is already logged in replaces its session.
func TestLoginReplacesSession(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	s.signUp("Og", "hunter2")
	first := s.logIn("Ug", "secret")

	rec := s.post("/game.cgi", url.Values{"username": {"Og"}, "password": {"hunter2"}}, first)
	wantRedirect(t, rec, "/game.cgi")
	second := sessionCookieOf(rec)
	if body := s.get("/game.cgi", second).Body.String(); !strings.Contains(body, ">Og</a>") {
		t.Error("the new session is not Og's")
	}
	wantRedirect(t, s.get("/game.cgi", first), "/index.cgi?msg=bad_pw")

	// A failed login leaves the existing session alone.
	rec = s.post("/game.cgi", url.Values{"username": {"Ug"}, "password": {"wrong"}}, second)
	wantRedirect(t, rec, "/index.cgi?msg=bad_pw")
	if rec := s.get("/game.cgi", second); rec.Code != http.StatusOK {
		t.Errorf("a failed login ended the session: status %d", rec.Code)
	}
}

// An account from the original game has an MD5 password. It still works,
// and is replaced with a bcrypt hash the first time it is used.
func TestLegacyPassword(t *testing.T) {
	s := newSite(t, Config{})
	sum := md5.Sum([]byte("oldpass"))
	legacy := hex.EncodeToString(sum[:])
	s.update(func(tx *store.Tx) error {
		_, err := tx.CreateUser(store.NewUser{Name: "Elder", Password: legacy, Now: s.now})
		return err
	})

	wantRedirect(t, s.post("/game.cgi", url.Values{"username": {"Elder"}, "password": {"wrong"}}, nil), "/index.cgi?msg=bad_pw")
	wantRedirect(t, s.post("/game.cgi", url.Values{"username": {"Elder"}, "password": {legacy}}, nil), "/index.cgi?msg=bad_pw")
	if got := s.user("Elder").Password; got != legacy {
		t.Errorf("a failed login changed the stored password to %q", got)
	}

	s.logIn("Elder", "oldpass")
	if got := s.user("Elder").Password; !strings.HasPrefix(got, "$2") {
		t.Errorf("stored password %q was not rehashed", got)
	}
	s.logIn("Elder", "oldpass")
}

func TestPasswords(t *testing.T) {
	hash, err := HashPassword("secret")
	if err != nil {
		t.Fatal(err)
	}
	again, _ := HashPassword("secret")
	if hash == again {
		t.Error("two hashes of one password are equal: no salt")
	}
	for _, tc := range []struct {
		stored, password string
		ok, rehash       bool
	}{
		{hash, "secret", true, false},
		{hash, "Secret", false, false},
		{hash, "", false, false},
		{"5ebe2294ecd0e0f08eab7690d2a6ee69", "secret", true, true},
		{"5ebe2294ecd0e0f08eab7690d2a6ee69", "5ebe2294ecd0e0f08eab7690d2a6ee69", false, true},
		{"5EBE2294ECD0E0F08EAB7690D2A6EE69", "secret", false, false}, // not what encrypt wrote
		{"", "", false, false},
		{"secret", "secret", false, false}, // never a plain-text match
	} {
		ok, rehash := checkPassword(tc.stored, tc.password)
		if ok != tc.ok || (ok && rehash != tc.rehash) {
			t.Errorf("checkPassword(%q, %q) = %t, %t; want %t, %t", tc.stored, tc.password, ok, rehash, tc.ok, tc.rehash)
		}
	}
}

func TestIPLimit(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	s.signUp("Og", "secret")
	s.signUp("Patron", "secret")
	s.update(func(tx *store.Tx) error {
		return tx.SetActive(s.user("Ug").ID, false)
	})
	ug, og, patron := s.logIn("Ug", "secret"), s.logIn("Og", "secret"), s.logIn("Patron", "secret")

	page := func(cookie *http.Cookie, addr string) string {
		t.Helper()
		rec := s.do(request{method: http.MethodGet, path: "/game.cgi", cookie: cookie, remoteAddr: addr})
		if rec.Code != http.StatusOK {
			t.Fatalf("status %d", rec.Code)
		}
		return rec.Body.String()
	}
	const home, cafe = "198.51.100.7:4000", "203.0.113.9:4000"
	const warning = "You have exceeded your IP limit for their day (330 hits)."

	for i := 1; i <= game.MaxIPHits; i++ {
		if body := page(ug, home); strings.Contains(body, warning) {
			t.Fatalf("warned on hit %d", i)
		}
	}
	if !s.user("Ug").Active {
		t.Error("playing did not mark the player active")
	}
	if body := page(ug, home); !strings.Contains(body, warning) {
		t.Error("no warning on hit 331")
	}
	// The limit is on the address, not the player.
	if body := page(og, home); !strings.Contains(body, warning) {
		t.Error("another player at the same address was not limited")
	}
	if body := page(ug, cafe); strings.Contains(body, warning) {
		t.Error("the limit followed the player to another address")
	}
	// A different port is the same address.
	if body := page(ug, "198.51.100.7:5555"); !strings.Contains(body, warning) {
		t.Error("a new port escaped the limit")
	}

	// Donors are exempt, and their requests are not counted.
	if body := page(patron, home); !strings.Contains(body, warning) {
		t.Error("a player who has not donated was not limited")
	}
	s.update(func(tx *store.Tx) error { return tx.SetDonated(s.user("Patron").ID, true) })
	if body := page(patron, home); strings.Contains(body, warning) {
		t.Error("a donor was limited")
	}

	// A limited player can still log out.
	wantRedirect(t, s.do(request{
		method: http.MethodPost, path: "/game.cgi", cookie: ug, remoteAddr: home,
		form: url.Values{"action": {"log out"}},
	}), "/index.cgi")

	// The daily tick resets the count.
	s.update(func(tx *store.Tx) error { return tx.ResetIPHits() })
	if body := page(og, home); strings.Contains(body, warning) {
		t.Error("still limited after the reset")
	}
}

func TestClientIP(t *testing.T) {
	for _, tc := range []struct {
		name       string
		remoteAddr string
		forwarded  []string
		trust      bool
		want       string
	}{
		{"direct", "198.51.100.7:4000", nil, false, "198.51.100.7"},
		{"direct IPv6", "[2001:db8::1]:4000", nil, false, "2001:db8::1"},
		{"IPv4 mapped in IPv6", "[::ffff:198.51.100.7]:4000", nil, false, "198.51.100.7"},
		{"header ignored without trust", "198.51.100.7:4000", []string{"203.0.113.9"}, false, "198.51.100.7"},
		{"header used with trust", "127.0.0.1:4000", []string{"203.0.113.9"}, true, "203.0.113.9"},
		{"the proxy's entry is the last", "127.0.0.1:4000", []string{"10.9.9.9, 203.0.113.9"}, true, "203.0.113.9"},
		{"several headers", "127.0.0.1:4000", []string{"10.9.9.9", "10.8.8.8, 203.0.113.9"}, true, "203.0.113.9"},
		{"trusted but no header", "127.0.0.1:4000", nil, true, "127.0.0.1"},
		{"trusted but rubbish", "127.0.0.1:4000", []string{"not an address"}, true, "127.0.0.1"},
		{"no port", "198.51.100.7", nil, false, "198.51.100.7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.RemoteAddr = tc.remoteAddr
			for _, v := range tc.forwarded {
				r.Header.Add("X-Forwarded-For", v)
			}
			if got := clientIP(r, tc.trust); got != tc.want {
				t.Errorf("clientIP = %q, want %q", got, tc.want)
			}
		})
	}
}

// Behind a trusted proxy the limit counts the forwarded address, and the
// cookie is marked Secure when the proxy says the client used HTTPS.
func TestTrustProxy(t *testing.T) {
	s := newSite(t, Config{TrustProxy: true})
	s.signUp("Ug", "secret")
	rec := s.do(request{
		method: http.MethodPost, path: "/game.cgi",
		form:   url.Values{"username": {"Ug"}, "password": {"secret"}},
		header: http.Header{"X-Forwarded-Proto": {"https"}},
	})
	cookie := sessionCookieOf(rec)
	if cookie == nil || !cookie.Secure {
		t.Fatalf("cookie = %+v, want Secure", cookie)
	}
	s.do(request{
		method: http.MethodGet, path: "/game.cgi", cookie: cookie, remoteAddr: "127.0.0.1:9",
		header: http.Header{"X-Forwarded-For": {"203.0.113.9"}},
	})
	s.update(func(tx *store.Tx) error {
		if hits, _ := tx.IPHit("203.0.113.9", 0); hits != 2 {
			t.Errorf("hits for the forwarded address = %d, want 2", hits)
		}
		return nil
	})

	// Without trust, the header is ignored.
	plain := newSite(t, Config{})
	plain.signUp("Ug", "secret")
	rec = plain.do(request{
		method: http.MethodPost, path: "/game.cgi",
		form:   url.Values{"username": {"Ug"}, "password": {"secret"}},
		header: http.Header{"X-Forwarded-Proto": {"https"}},
	})
	if c := sessionCookieOf(rec); c == nil || c.Secure {
		t.Errorf("cookie = %+v, want not Secure", c)
	}
}

func TestOversizedForm(t *testing.T) {
	s := newSite(t, Config{})
	form := signupForm("Ug", "secret")
	form.Set("email", strings.Repeat("e", maxFormBytes))
	if rec := s.post("/signup.cgi", form, nil); rec.Code != http.StatusBadRequest {
		t.Errorf("status %d, want 400", rec.Code)
	}
}

func TestNameOK(t *testing.T) {
	for name, want := range map[string]bool{
		"Ug": true, "U": false, "": false, "Ug the Bold": true,
		strings.Repeat("u", 24): true, strings.Repeat("u", 25): false,
		"Ug\x00": false, "Ug\n": false, "\xff\xfe": false,
	} {
		if got := NameOK(name); got != want {
			t.Errorf("NameOK(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestLoginLimit(t *testing.T) {
	s := newSite(t, Config{})
	s.signUp("Ug", "secret")
	login := func(password, addr string) *httptest.ResponseRecorder {
		t.Helper()
		return s.do(request{method: http.MethodPost, path: "/game.cgi", remoteAddr: addr,
			form: url.Values{"username": {"Ug"}, "password": {password}}})
	}
	const guesser, player = "198.51.100.7:4000", "203.0.113.9:5000"

	for i := range loginBurst {
		if rec := login("wrong", guesser); rec.Header().Get("Location") != "/index.cgi?msg=bad_pw" {
			t.Fatalf("failure %d: redirect to %q, want bad_pw", i+1, rec.Header().Get("Location"))
		}
	}
	// Spent: even the right password is refused, and says nothing of it.
	rec := login("secret", guesser)
	wantRedirect(t, rec, "/index.cgi?msg=too_many_tries")
	if sessionCookieOf(rec) != nil {
		t.Fatal("a refused login set a cookie")
	}
	wantRedirect(t, login("wrong", guesser), "/index.cgi?msg=too_many_tries")

	// Another address is not held up.
	if sessionCookieOf(login("secret", player)) == nil {
		t.Fatal("another address could not log in")
	}

	// One try comes back after loginRefill, and is spent by one failure.
	s.now = s.now.Add(loginRefill - time.Second)
	wantRedirect(t, login("wrong", guesser), "/index.cgi?msg=too_many_tries")
	s.now = s.now.Add(time.Second)
	wantRedirect(t, login("wrong", guesser), "/index.cgi?msg=bad_pw")
	wantRedirect(t, login("wrong", guesser), "/index.cgi?msg=too_many_tries")

	// A success forgets the failures.
	s.now = s.now.Add(loginRefill)
	if sessionCookieOf(login("secret", guesser)) == nil {
		t.Fatal("the right password after the wait did not log in")
	}
	for i := range loginBurst {
		if rec := login("wrong", guesser); rec.Header().Get("Location") != "/index.cgi?msg=bad_pw" {
			t.Fatalf("failure %d after a success: redirect to %q, want bad_pw", i+1, rec.Header().Get("Location"))
		}
	}
}

func TestLoginLimiterSweep(t *testing.T) {
	l := newLoginLimiter()
	now := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	l.fail("192.0.2.1", now)
	later := now.Add(loginBurst * loginRefill)
	for i := range loginSweepAt {
		l.fail(fmt.Sprintf("10.0.%d.%d", i/256, i%256), later)
	}
	if _, ok := l.buckets["192.0.2.1"]; ok {
		t.Error("an address that had earned back every try was kept")
	}
	if len(l.buckets) != loginSweepAt {
		t.Errorf("%d addresses held, want %d", len(l.buckets), loginSweepAt)
	}
}
