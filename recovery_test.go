package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRestart(t *testing.T) {
	t0 := time.Now()
	r := recovery{started: t0}
	step := func(s int, status observation, want outcome) {
		t.Helper()
		if got := r.step(t0.Add(time.Duration(s)*time.Second), status); got != want {
			t.Fatalf("%ds got %d want %d", s, got, want)
		}
	}
	active := observation{connected: true, reached: true, recognized: true}
	step(0, observation{}, wait)
	step(28, active, wait)
	step(100, observation{}, wait)
	step(119, observation{changed: true}, wait)
	step(120, active, wait)
	step(200, observation{reached: true}, wait)
	step(220, observation{}, stop)
	step(220, observation{changed: true}, ask)
	step(220, observation{reopened: true}, retry)
	step(220, observation{reached: true}, incompatible)
}
func TestStartupTimeout(t *testing.T) {
	r := recovery{started: time.Now()}
	seen := map[string]bool{}
	for _, s := range []observation{{}, {reached: true}, {reached: true, recognized: true}} {
		if r.step(r.started.Add(30*time.Second), s) != incompatible {
			t.Fatal("시작 제한 시간 미적용")
		}
		seen[s.problem().Error()] = true
	}
	if len(seen) != 3 {
		t.Fatal("원인별 안내가 구분되지 않음")
	}
}
func TestAppFileReplacement(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "client")
	tmp := path + ".new"
	for _, p := range []string{path, tmp} {
		if err := os.WriteFile(p, []byte("same size"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	original, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if replaced(original, original) || replaced(original, nil) {
		t.Fatal("교체 오탐")
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
	current, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !replaced(original, current) {
		t.Fatal("원본 교체 감지 실패")
	}
}

func TestVersionedViews(t *testing.T) {
	p := page{Type: "page", ID: "A", WebSocketDebuggerURL: "ws://localhost/devtools/page/A"}
	for suffix, main := range map[string]bool{"pub/3.2.1/app.d0ba76a.html?source=abc": true, "v4/index-83bcda.html#/subApp.html": true, "pub/v4/subApp.fedcba.html": false} {
		p.URL = "orpheus://orpheus/" + suffix
		if _, ok := p.localEndpoint("1234"); !ok || p.mainWindow() != main {
			t.Fatal(suffix)
		}
	}
	for _, suffix := range []string{"pub/v4/login.html", "pub/other/app.html", "pub/app.login.html", "pub/3.2/checkout.html", "pub/%61pp.html"} {
		p.URL = "orpheus://orpheus/" + suffix
		if _, ok := p.localEndpoint("1234"); ok {
			t.Fatal(suffix)
		}
	}
}
