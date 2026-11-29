// Copyright (c) 2026 Michael D Henderson.
// SPDX-License-Identifier: AGPL-3.0-or-later

package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/playbymail/shintolin"
	"github.com/playbymail/shintolin/internal/dotenv"
	"github.com/playbymail/shintolin/internal/game"
	"github.com/playbymail/shintolin/internal/store"
)

// syncBuffer is a bytes.Buffer that the server goroutine can write to while
// the test reads it.
type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestVersion(t *testing.T) {
	var stdout bytes.Buffer
	// No -env: printing the version must not need an environment.
	if err := run(t.Context(), []string{"version"}, &stdout, io.Discard); err != nil {
		t.Fatalf("run: %v", err)
	}
	if got, want := strings.TrimSpace(stdout.String()), shintolin.Version().String(); got != want {
		t.Errorf("version = %q, want %q", got, want)
	}
}

func TestRunErrors(t *testing.T) {
	t.Setenv("PBEM_ENV", "")
	for _, tc := range []struct {
		name string
		args []string
		want error
	}{
		{"no environment", nil, dotenv.ErrMissingEnvironment},
		{"unknown environment", []string{"-env", "staging"}, dotenv.ErrUnknownEnvironment},
		{"unknown command", []string{"-env", "test", "frobnicate"}, ErrUnknownCommand},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := run(t.Context(), tc.args, io.Discard, io.Discard)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
}

func TestParseServeFlags(t *testing.T) {
	t.Run("defaults come from the environment", func(t *testing.T) {
		t.Setenv("SHINTOLIN_HOST", "example.test")
		t.Setenv("SHINTOLIN_PORT", "1234")
		t.Setenv("SHINTOLIN_DATABASE", "tmp/x.db")
		t.Setenv("SHINTOLIN_TRUST_PROXY", "true")
		t.Setenv("SHINTOLIN_MAX_ONLINE", "64")
		cfg, err := parseServeFlags(nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		want := serveConfig{addr: "example.test:1234", db: "tmp/x.db", trustProxy: true, maxOnline: 64}
		if cfg != want {
			t.Errorf("cfg = %+v, want %+v", cfg, want)
		}
	})
	t.Run("flags override the environment", func(t *testing.T) {
		t.Setenv("SHINTOLIN_HOST", "example.test")
		t.Setenv("SHINTOLIN_PORT", "1234")
		t.Setenv("SHINTOLIN_DATABASE", "tmp/x.db")
		t.Setenv("SHINTOLIN_TRUST_PROXY", "true")
		t.Setenv("SHINTOLIN_MAX_ONLINE", "64")
		cfg, err := parseServeFlags(
			[]string{"-addr", ":9", "-db", "y.db", "-trust-proxy=false", "-max-online", "0"}, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		want := serveConfig{addr: ":9", db: "y.db", trustProxy: false, maxOnline: 0}
		if cfg != want {
			t.Errorf("cfg = %+v, want %+v", cfg, want)
		}
	})
	t.Run("built-in defaults", func(t *testing.T) {
		for _, k := range []string{"SHINTOLIN_HOST", "SHINTOLIN_PORT", "SHINTOLIN_DATABASE", "SHINTOLIN_TRUST_PROXY", "SHINTOLIN_MAX_ONLINE"} {
			t.Setenv(k, "")
		}
		cfg, err := parseServeFlags(nil, io.Discard)
		if err != nil {
			t.Fatal(err)
		}
		want := serveConfig{addr: "localhost:8080", db: "shintolin.db", trustProxy: false}
		if cfg != want {
			t.Errorf("cfg = %+v, want %+v", cfg, want)
		}
	})
	t.Run("bad trust-proxy variable is an error", func(t *testing.T) {
		t.Setenv("SHINTOLIN_TRUST_PROXY", "maybe")
		if _, err := parseServeFlags(nil, io.Discard); err == nil {
			t.Error("err = nil, want an error")
		}
	})
	t.Run("bad max-online is an error", func(t *testing.T) {
		for _, v := range []string{"lots", "-1", "6.4"} {
			t.Setenv("SHINTOLIN_MAX_ONLINE", v)
			if _, err := parseServeFlags(nil, io.Discard); err == nil {
				t.Errorf("SHINTOLIN_MAX_ONLINE=%q: err = nil, want an error", v)
			}
		}
		t.Setenv("SHINTOLIN_MAX_ONLINE", "")
		if _, err := parseServeFlags([]string{"-max-online", "-5"}, io.Discard); err == nil {
			t.Error("-max-online -5: err = nil, want an error")
		}
	})
	t.Run("stray argument is an error", func(t *testing.T) {
		if _, err := parseServeFlags([]string{"extra"}, io.Discard); err == nil {
			t.Error("err = nil, want an error")
		}
	})
}

// TestServe starts the server on a free port, fetches a static file over
// real HTTP, and checks that cancelling the context shuts it down cleanly.
func TestServe(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	db := filepath.Join(t.TempDir(), "game.db")
	var stderr syncBuffer
	done := make(chan error, 1)
	go func() {
		done <- run(ctx, []string{"-env", "test", "serve", "-addr", "127.0.0.1:0", "-db", db}, io.Discard, &stderr)
	}()

	const marker = "listening on "
	var base string
	deadline := time.Now().Add(5 * time.Second)
	for base == "" {
		select {
		case err := <-done:
			t.Fatalf("server exited early: %v\n%s", err, stderr.String())
		default:
		}
		if time.Now().After(deadline) {
			t.Fatalf("server did not start:\n%s", stderr.String())
		}
		if _, after, ok := strings.Cut(stderr.String(), marker); ok {
			if line, _, ok := strings.Cut(after, "\n"); ok {
				base = line
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}

	// The home page reads the database, which serve created.
	for _, path := range []string{"/healthz", "/shintolin.css", "/images/parchmentbg.jpg", "/"} {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Errorf("GET %s: status = %d, want 200", path, resp.StatusCode)
		}
	}

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("run returned %v after cancel, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("server did not stop after cancel")
	}
}

func TestInitDB(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	args := []string{"-env", "test", "initdb", "-db", db}

	// Twice: the second run finds the tables there and must not fail.
	for range 2 {
		var stdout bytes.Buffer
		if err := run(t.Context(), args, &stdout, io.Discard); err != nil {
			t.Fatalf("run: %v", err)
		}
		if got, want := stdout.String(), "initialised database "+db+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
	}

	// The result is a database the store can use.
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	err = st.Update(t.Context(), func(tx *store.Tx) error {
		_, err := tx.CreateUser(store.NewUser{Name: "Ug", Password: "hash", Now: time.Now()})
		return err
	})
	if err != nil {
		t.Errorf("CreateUser in the new database: %v", err)
	}
}

func TestInitDBErrors(t *testing.T) {
	t.Run("stray argument", func(t *testing.T) {
		db := filepath.Join(t.TempDir(), "game.db")
		err := run(t.Context(), []string{"-env", "test", "initdb", "-db", db, "extra"}, io.Discard, io.Discard)
		if err == nil || !strings.Contains(err.Error(), `unexpected argument "extra"`) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("directory does not exist", func(t *testing.T) {
		db := filepath.Join(t.TempDir(), "missing", "game.db")
		if err := run(t.Context(), []string{"-env", "test", "initdb", "-db", db}, io.Discard, io.Discard); err == nil {
			t.Error("initdb succeeded in a directory that does not exist")
		}
	})
}

func TestBackup(t *testing.T) {
	dir := t.TempDir()
	db := filepath.Join(dir, "game.db")
	if err := run(t.Context(), []string{"-env", "test", "initdb", "-db", db}, io.Discard, io.Discard); err != nil {
		t.Fatal(err)
	}
	dest := filepath.Join(dir, "backup.db")

	var stdout bytes.Buffer
	if err := run(t.Context(), []string{"-env", "test", "backup", "-db", db, dest}, &stdout, io.Discard); err != nil {
		t.Fatalf("backup: %v", err)
	}
	if got, want := stdout.String(), "backed up "+db+" to "+dest+"\n"; got != want {
		t.Errorf("stdout = %q, want %q", got, want)
	}
	if _, err := os.Stat(dest); err != nil {
		t.Errorf("backup file: %v", err)
	}

	t.Run("file exists", func(t *testing.T) {
		err := run(t.Context(), []string{"-env", "test", "backup", "-db", db, dest}, io.Discard, io.Discard)
		if !errors.Is(err, os.ErrExist) {
			t.Errorf("err = %v, want ErrExist", err)
		}
	})
	t.Run("no database", func(t *testing.T) {
		missing := filepath.Join(dir, "missing.db")
		err := run(t.Context(), []string{"-env", "test", "backup", "-db", missing, filepath.Join(dir, "b2.db")}, io.Discard, io.Discard)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("err = %v, want ErrNotExist", err)
		}
		if _, err := os.Stat(missing); !errors.Is(err, os.ErrNotExist) {
			t.Error("backup created the database it was asked to copy")
		}
	})
	for name, args := range map[string][]string{
		"no file":   {"-env", "test", "backup", "-db", db},
		"two files": {"-env", "test", "backup", "-db", db, "a.db", "b.db"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), args, io.Discard, io.Discard)
			if !errors.Is(err, ErrNoBackupFile) {
				t.Errorf("err = %v, want ErrNoBackupFile", err)
			}
		})
	}
}

func TestTick(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	// tick makes the tables it needs, so it works on a new file too.
	for _, group := range []string{"ap", "hunger", "day"} {
		var stdout bytes.Buffer
		before := time.Now()
		if err := run(t.Context(), []string{"-env", "test", "tick", "-db", db, group}, &stdout, io.Discard); err != nil {
			t.Fatalf("tick %s: %v", group, err)
		}
		if got, want := stdout.String(), "ran the "+group+" ticks in "+db+"\n"; got != want {
			t.Errorf("stdout = %q, want %q", got, want)
		}
		st, err := store.Open(db)
		if err != nil {
			t.Fatal(err)
		}
		err = st.Update(t.Context(), func(tx *store.Tx) error {
			last, ok, err := tx.TickLastRun(group)
			if err != nil {
				return err
			}
			if !ok || last.After(before) || before.Sub(last) > 24*time.Hour {
				t.Errorf("%s last ran %v, %v", group, last, ok)
			}
			return nil
		})
		if err := errors.Join(err, st.Close()); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTickErrors(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	for name, args := range map[string][]string{
		"no group":      {"-env", "test", "tick", "-db", db},
		"unknown group": {"-env", "test", "tick", "-db", db, "week"},
		"two groups":    {"-env", "test", "tick", "-db", db, "ap", "day"},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), args, io.Discard, io.Discard)
			if !errors.Is(err, game.ErrUnknownTickGroup) {
				t.Errorf("err = %v, want ErrUnknownTickGroup", err)
			}
		})
	}
}

func TestAdmin(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	st, err := store.Open(db)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.InitSchema(t.Context()); err != nil {
		t.Fatal(err)
	}
	err = st.Update(t.Context(), func(tx *store.Tx) error {
		for _, name := range []string{"Ug", "Og"} {
			if _, err := tx.CreateUser(store.NewUser{Name: name, Password: "h", Now: time.Now()}); err != nil {
				return err
			}
		}
		return nil
	})
	if err := errors.Join(err, st.Close()); err != nil {
		t.Fatal(err)
	}
	admin := func(args ...string) (string, error) {
		t.Helper()
		var stdout bytes.Buffer
		err := run(t.Context(), append([]string{"-env", "test", "admin", "-db", db}, args...), &stdout, io.Discard)
		return stdout.String(), err
	}
	player := func(name string) *store.User {
		t.Helper()
		st, err := store.Open(db)
		if err != nil {
			t.Fatal(err)
		}
		var u *store.User
		err = st.View(t.Context(), func(tx *store.Tx) (err error) {
			u, err = tx.UserByName(name)
			return err
		})
		if err := errors.Join(err, st.Close()); err != nil {
			t.Fatal(err)
		}
		return u
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"donors"}, ""},
		{[]string{"admins"}, ""},
		{[]string{"grant-ap", "Ug", "Og"}, "Ug has 999 AP\nOg has 999 AP\n"},
		{[]string{"set-donor", "og"}, "Og is a donor\n"},
		{[]string{"set-admin", "Ug"}, "Ug is an administrator\n"},
		{[]string{"donors"}, "Og\n"},
		{[]string{"admins"}, "Ug\n"},
	} {
		got, err := admin(tc.args...)
		if err != nil || got != tc.want {
			t.Errorf("admin %v = %q, %v; want %q", tc.args, got, err, tc.want)
		}
	}
	ug, og := player("Ug"), player("Og")
	if ug.APTenths != 9990 || og.APTenths != 9990 || !ug.IsAdmin || og.IsAdmin || ug.Donated || !og.Donated {
		t.Errorf("Ug = %+v\nOg = %+v", ug, og)
	}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"unset-donor", "Og"}, "Og is not a donor\n"},
		{[]string{"unset-admin", "Ug"}, "Ug is not an administrator\n"},
		{[]string{"donors"}, ""},
		{[]string{"admins"}, ""},
	} {
		got, err := admin(tc.args...)
		if err != nil || got != tc.want {
			t.Errorf("admin %v = %q, %v; want %q", tc.args, got, err, tc.want)
		}
	}

	// One name that is not known stops the task, with nothing changed.
	got, err := admin("set-admin", "Og", "Nobody")
	if !errors.Is(err, store.ErrNotFound) || got != "" {
		t.Errorf("admin set-admin Og Nobody = %q, %v; want ErrNotFound", got, err)
	}
	if player("Og").IsAdmin {
		t.Error("Og is an administrator after a task that failed")
	}
}

func TestAdminErrors(t *testing.T) {
	db := filepath.Join(t.TempDir(), "game.db")
	for name, tc := range map[string]struct {
		args []string
		want error
	}{
		"no task":      {nil, ErrUnknownAdminTask},
		"unknown task": {[]string{"smite", "Ug"}, ErrUnknownAdminTask},
		"no players":   {[]string{"grant-ap"}, ErrNoPlayers},
	} {
		t.Run(name, func(t *testing.T) {
			err := run(t.Context(), append([]string{"-env", "test", "admin", "-db", db}, tc.args...), io.Discard, io.Discard)
			if !errors.Is(err, tc.want) {
				t.Errorf("err = %v, want %v", err, tc.want)
			}
		})
	}
	if err := run(t.Context(), []string{"-env", "test", "admin", "-db", db, "donors", "Ug"}, io.Discard, io.Discard); err == nil {
		t.Error("admin donors Ug succeeded")
	}
}
