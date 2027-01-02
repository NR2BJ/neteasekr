package main

import (
	"encoding/json"
	"net"
	"sync/atomic"
	"time"

	"github.com/gorilla/websocket"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLocalEndpoint(t *testing.T) {
	p := page{Type: "page", ID: "ABC", WebSocketDebuggerURL: "ws://other.invalid:9222/devtools/page/ABC"}
	for _, target := range []string{"orpheus://orpheus/app.html#/settings", "orpheus://orpheus/pub/app.html", "orpheus://orpheus/subApp.html"} {
		p.URL = target
		if got, ok := p.localEndpoint("12345"); !ok || got != "ws://127.0.0.1:12345/devtools/page/ABC" {
			t.Fatal(got)
		}
	}
	for _, target := range []string{"https://music.163.com/app.html", "orpheus://orpheus/login.html", "orpheus://other/app.html", "orpheus://orpheus/other/app.html"} {
		p.URL = target
		if _, ok := p.localEndpoint("12345"); ok {
			t.Fatal(target)
		}
	}
}
func TestApply(t *testing.T) {
	for _, failure := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			var up websocket.Upgrader
			c, err := up.Upgrade(w, r, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer c.Close()
			// Windows에서 마지막 응답을 읽기 전에 테스트 서버가 소켓을 닫지 않도록 기다린다.
			defer func() {
				c.SetReadDeadline(time.Now().Add(5 * time.Second))
				c.ReadMessage()
			}()
			for i, method := range []string{"Page.addScriptToEvaluateOnNewDocument", "Runtime.evaluate"} {
				var req struct {
					ID     int
					Method string
					Params map[string]any
				}
				if err := c.ReadJSON(&req); err != nil {
					t.Error(err)
					return
				}
				if req.Method != method || req.ID != i+1 {
					t.Error(req.Method)
				}
				key := []string{"source", "expression"}[i]
				if req.Params[key] != source() {
					t.Error("번역 본문 불일치")
				}
				encoded, err := json.Marshal(map[string]any{"id": req.ID, "method": req.Method, "params": req.Params})
				// WriteJSON appends a newline. CEF 91 requires one frame.
				if err != nil || len(encoded)+1 > devtoolsWriteBuffer {
					t.Errorf("%s: %d bytes exceed single-frame budget (%d): %v", method, len(encoded)+1, devtoolsWriteBuffer, err)
				}
				c.WriteJSON(map[string]any{"method": "Page.frameNavigated"})
				if failure && i == 1 {
					c.WriteJSON(map[string]any{"id": 2, "result": map[string]any{"exceptionDetails": map[string]any{}}})
					return
				}
				c.WriteJSON(map[string]any{"id": i + 1, "result": map[string]any{"result": map[string]any{"value": true}}})
			}
		}))
		conn, err := apply("ws" + strings.TrimPrefix(server.URL, "http"))
		if conn != nil {
			conn.Close()
		}
		server.Close()
		if (err != nil) != failure {
			t.Fatal(err)
		}
	}
}

// 초기 창을 닫은 뒤 한 번 응답이 끊기고 버전 경로가 바뀐 창으로 돌아오는 상황.
func TestMonitorReattaches(t *testing.T) {
	var stage atomic.Int32
	var reopen atomic.Bool
	applied := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/json/list" {
			id, local := "A", "app.html"
			switch stage.Load() {
			case 1:
				stage.Store(2)
				http.Error(w, "restarting", http.StatusServiceUnavailable)
				return
			case 2:
				id, local = "B", "pub/v3.2/app.abcdef01.html"
			case 3:
				http.Error(w, "closed", http.StatusServiceUnavailable)
				return
			}
			json.NewEncoder(w).Encode([]page{{Type: "page", ID: id, URL: "orpheus://orpheus/" + local, WebSocketDebuggerURL: "ws://localhost/devtools/page/" + id}})
			return
		}
		var up websocket.Upgrader
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		for i := 1; i <= 2; i++ {
			var req struct {
				ID     int
				Method string
			}
			if err := c.ReadJSON(&req); err != nil {
				t.Error(err)
				return
			}
			if req.ID != i {
				t.Error("명령 순서 불일치")
				return
			}
			if err := c.WriteJSON(map[string]any{"id": i, "result": map[string]any{"result": map[string]any{"value": true}}}); err != nil {
				t.Error(err)
				return
			}
		}
		// 두 번째 응답까지 받은 실행기가 곡 정보 요청을 시작하면 연결을 끊는다.
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		if _, _, err := c.ReadMessage(); err != nil {
			t.Error(err)
			return
		}
		applied <- r.URL.Path
		if r.URL.Path == "/devtools/page/A" {
			stage.Store(1)
		} else {
			stage.Store(3)
			reopen.Store(true)
		}
	}))
	defer server.Close()
	_, port, _ := net.SplitHostPort(server.Listener.Addr().String())
	done := make(chan outcome, 1)
	go func() {
		action, err := monitor(port, nil, reopen.Load, &exitGuard{})
		if err != nil {
			t.Error(err)
		}
		done <- action
	}()
	select {
	case result := <-done:
		if result != retry || len(applied) != 2 || <-applied != "/devtools/page/A" || <-applied != "/devtools/page/B" {
			t.Fatal("새 메인 화면 재연결 실패")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("재연결 시간 초과")
	}
}
