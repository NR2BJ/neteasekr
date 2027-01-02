package main

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

//go:embed ui/ko.txt
var dictionary string

//go:embed ui/translate.js
var translator string

//go:embed ui/download.js
var downloadScript string

type page struct {
	ID                   string
	Type                 string
	URL                  string
	WebSocketDebuggerURL string
}

func source() string {
	data, _ := json.Marshal(dictionary)
	return "(" + translator + ")(" + string(data) + ", " + detailsScript + ", " + albumScript + ", " + downloadScript + ")"
}

// 버전별 폴더와 빌드 해시만 허용하고 로그인, 결제 및 외부 문서는 제외한다.
var screen = regexp.MustCompile(`(?i)^/(?:pub/)?(?:v?[0-9]+(?:[.][0-9]+)*/)?(app|subapp|index)(?:[.-][0-9a-f]{6,64})?[.]html$`)

func (p page) mainWindow() bool {
	u, err := url.Parse(p.URL)
	if err != nil {
		return false
	}
	m := screen.FindStringSubmatch(u.EscapedPath())
	return m != nil && !strings.EqualFold(m[1], "subapp")
}

func (p page) localEndpoint(port string) (string, bool) {
	if p.Type != "page" || p.ID == "" || strings.ContainsAny(p.ID, "/?#") {
		return "", false
	}
	u, err := url.Parse(p.URL)
	if err != nil || u.Scheme != "orpheus" || u.Host != "orpheus" || u.User != nil {
		return "", false
	}
	if !screen.MatchString(u.EscapedPath()) {
		return "", false
	}
	// 주소는 응답에서 가져오지 않고 이 실행기가 배정한 루프백 주소로 고정한다.
	w, err := url.Parse(p.WebSocketDebuggerURL)
	if err != nil || w.Path != "/devtools/page/"+p.ID {
		return "", false
	}
	return "ws://127.0.0.1:" + port + w.EscapedPath(), true
}

var client = &http.Client{Timeout: 1500 * time.Millisecond, Transport: &http.Transport{}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

func listPages(port string) ([]page, error) {
	res, err := client.Get("http://127.0.0.1:" + port + "/json/list")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, errors.New("화면 목록 조회 실패")
	}
	var pages []page
	if err := json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&pages); err != nil {
		return nil, err
	}
	return pages, nil
}

// Windows 3.1.46의 CEF 91은 분할된 WebSocket 메시지를 받으면 연결을 끊는다.
// JSON으로 인코딩한 번역 명령 전체가 한 프레임에 들어가야 한다.
const devtoolsWriteBuffer = 256 << 10

func apply(endpoint string) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	dialer := websocket.Dialer{WriteBufferSize: devtoolsWriteBuffer}
	c, _, err := dialer.DialContext(ctx, endpoint, nil)
	if err != nil {
		return nil, err
	}
	success := false
	defer func() {
		if !success {
			c.Close()
		}
	}()
	c.SetReadLimit(2 << 20)
	c.SetReadDeadline(time.Now().Add(5 * time.Second))
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	script := source()
	// 화면 전환은 MutationObserver가 맡고 전체 새로고침은 CEF가 다시 적용한다.
	commands := []struct {
		method string
		params map[string]any
	}{
		{"Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": script}},
		{"Runtime.evaluate", map[string]any{"expression": script, "returnByValue": true}},
	}
	for i, cmd := range commands {
		if err := c.WriteJSON(map[string]any{"id": i + 1, "method": cmd.method, "params": cmd.params}); err != nil {
			return nil, err
		}
		for {
			var reply struct {
				ID     int
				Error  *struct{ Code int }
				Result struct {
					ExceptionDetails json.RawMessage
					Result           struct{ Value any }
				}
			}
			if err := c.ReadJSON(&reply); err != nil {
				return nil, err
			}
			if reply.ID != i+1 {
				continue
			}
			if reply.Error != nil || reply.Result.ExceptionDetails != nil {
				return nil, errors.New("번역 스크립트 적용 실패")
			}
			if i == 1 && reply.Result.Result.Value != true {
				return nil, errors.New("대상 화면 확인 실패")
			}
			break
		}
	}
	c.SetReadDeadline(time.Time{})
	success = true
	return c, nil
}

// Only Windows x64 supplies an exit guard. The normal update path stays active
// unless we observe a recent X click with the app's exit option selected.
type exitGuard struct {
	watch   func(string) func()
	clicks  chan time.Time
	check   func(bool) bool
	release func()
}

type exitRequest struct {
	clicked      time.Time
	disconnected bool
}

// The click expires if the user cancels a prompt. Once the app starts closing,
// allow the deadlock to surface during the usual reconnect window.
func (r *exitRequest) active(now time.Time, reached bool) bool {
	if r.clicked.IsZero() {
		return false
	}
	elapsed := now.Sub(r.clicked)
	if elapsed < 0 || elapsed >= reconnectWindow || (!r.disconnected && elapsed >= 4*time.Second) || (r.disconnected && reached) {
		*r = exitRequest{}
		return false
	}
	r.disconnected = !reached
	return true
}

func session(original os.FileInfo) (outcome, error) {
	var guard exitGuard
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return stop, errors.New("로컬 연결을 준비할 수 없습니다.")
	}
	port := strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
	l.Close()
	if err := startClient([]string{"--remote-debugging-address=127.0.0.1", "--remote-debugging-port=" + port}, &guard); err != nil {
		return stop, err
	}
	if guard.release != nil {
		defer guard.release()
	}
	return monitor(port, original, reopenRequested, &guard)
}

func monitor(port string, original os.FileInfo, reopen func() bool, guard *exitGuard) (outcome, error) {
	var request exitRequest
	var watchedID string
	var unwatch func()
	defer func() {
		if unwatch != nil {
			unwatch()
		}
	}()
	active := map[string]*websocket.Conn{}
	disconnected := make(chan string, 16)
	done := make(chan struct{})
	defer func() {
		close(done)
		for _, conn := range active {
			conn.Close()
		}
	}()
	state := recovery{started: time.Now()}
	for {
		pages, err := listPages(port)
		recognized, connected := false, false
		for _, p := range pages {
			endpoint, ok := p.localEndpoint(port)
			if !ok {
				continue
			}
			mainView := p.mainWindow()
			recognized = recognized || mainView
			if active[p.ID] == nil {
				c, err := apply(endpoint)
				if err != nil {
					continue
				}
				active[p.ID] = c
				if mainView && guard.watch != nil && unwatch == nil {
					watchedID, unwatch = p.ID, guard.watch(endpoint)
				}
				go func(id string, conn *websocket.Conn) {
					defer conn.Close()
					serveDetails(conn, publicClient)
					select {
					case disconnected <- id:
					case <-done:
					}
				}(p.ID, c)
			}
			connected = connected || mainView
		}
		if connected && !state.ready {
			fmt.Println("넷이즈 뮤직 한국어 적용 완료")
		}
		now := time.Now()
		status := observation{connected: connected, reached: err == nil, recognized: recognized, reopened: reopen()}
		fast := request.active(now, status.reached)
		if guard.check != nil && state.ready && fast && !status.reached {
			current, statErr := os.Stat(locate())
			if guard.check(statErr == nil && original != nil && !replaced(original, current)) {
				return stop, nil
			}
		}
		if !connected && !state.lostSince.IsZero() && now.Sub(state.lostSince) >= reconnectWindow {
			current, _ := os.Stat(locate())
			status.changed = replaced(original, current)
		}
		action := state.step(now, status)
		if action == incompatible {
			return stop, status.problem()
		}
		if action != wait {
			return action, nil
		}
		delay := 200 * time.Millisecond
		if fast {
			delay = 100 * time.Millisecond
		} else if connected {
			delay = 4 * time.Second
		} else if state.ready {
			delay = 500 * time.Millisecond
		}
		select {
		case click := <-guard.clicks:
			guard.check(false)
			request = exitRequest{clicked: click}
		case id := <-disconnected:
			delete(active, id)
			if id == watchedID && unwatch != nil {
				unwatch()
				unwatch = nil
			}
		case <-time.After(delay):
		}
	}
}

func worker() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		report(err.Error())
		os.Exit(1)
	}
}
