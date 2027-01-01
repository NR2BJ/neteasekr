package main

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

// Run against an already launched KO session. Only report known UI labels.
func TestWindowsLiveTranslation(t *testing.T) {
	port := os.Getenv("NETEASEKR_TEST_PORT")
	if port == "" {
		t.Skip("set NETEASEKR_TEST_PORT to the running launcher's local port")
	}
	if n, err := strconv.ParseUint(port, 10, 16); err != nil || n == 0 {
		t.Fatal("invalid port")
	}
	pages, err := listPages(port)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pages {
		endpoint, ok := p.localEndpoint(port)
		if !ok || !p.mainWindow() {
			continue
		}
		d := websocket.Dialer{HandshakeTimeout: 5 * time.Second}
		c, _, err := d.Dial(endpoint, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
		c.SetReadLimit(1 << 20)
		c.SetReadDeadline(time.Now().Add(5 * time.Second))
		const expr = `(() => {
			const lines = new Set(document.body.innerText.split(/\n/).map(s => s.trim()));
			return {active: !!window[Symbol.for('neteasekr.observer')],
				labels: ['추천','둘러보기','팟캐스트','내 음악','좋아하는 음악','최근 재생','다운로드 관리','내 클라우드','로컬 음악','내 즐겨찾기','팔로우'].filter(s => lines.has(s))};
		})()`
		if err := c.WriteJSON(map[string]any{"id": 1, "method": "Runtime.evaluate", "params": map[string]any{"expression": expr, "returnByValue": true}}); err != nil {
			t.Fatal(err)
		}
		var reply struct {
			Result struct {
				Result struct {
					Value struct {
						Active bool
						Labels []string
					}
				}
			}
		}
		if err := c.ReadJSON(&reply); err != nil {
			t.Fatal(err)
		}
		v := reply.Result.Result.Value
		t.Logf("observer=%v, labels=%v", v.Active, v.Labels)
		if !v.Active || len(v.Labels) < 2 {
			t.Fatal("expected translated navigation on the main screen")
		}
		return
	}
	t.Fatal("no supported main page")
}
