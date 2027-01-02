//go:build amd64

package main

import (
	_ "embed"
	"fmt"
	"github.com/gorilla/websocket"
	"os"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	wct         = syscall.NewLazyDLL("advapi32.dll")
	openWCT     = wct.NewProc("OpenThreadWaitChainSession")
	closeWCT    = wct.NewProc("CloseThreadWaitChainSession")
	getChain    = wct.NewProc("GetThreadWaitChain")
	kernel      = syscall.NewLazyDLL("kernel32.dll")
	firstThread = kernel.NewProc("Thread32First")
	nextThread  = kernel.NewProc("Thread32Next")
	user32      = syscall.NewLazyDLL("user32.dll")
	enumWindows = user32.NewProc("EnumWindows")
	visible     = user32.NewProc("IsWindowVisible")
	owner       = user32.NewProc("GetWindowThreadProcessId")
	noWindow    = syscall.NewCallback(func(hwnd, pid uintptr) uintptr {
		var id uint32
		owner.Call(hwnd, uintptr(unsafe.Pointer(&id)))
		if uintptr(id) == pid {
			if v, _, _ := visible.Call(hwnd); v != 0 {
				return 0
			}
		}
		return 1
	})
)

// WAITCHAIN_NODE_INFO, x64. Only inspect thread IDs, never object names.
type waitNode struct {
	kind, status, pid, tid uint32
	rest                   [264]byte
}
type cyclePair [2]uint32

func identify(nodes []waitNode, pid uint32) cyclePair {
	if len(nodes) != 5 || pid == 0 {
		return cyclePair{}
	}
	for _, i := range []int{0, 2, 4} {
		if nodes[i].kind != 8 || nodes[i].pid != pid || nodes[i].tid == 0 {
			return cyclePair{}
		}
	}
	a, b := nodes[0].tid, nodes[2].tid
	if nodes[4].tid != a || a == b {
		return cyclePair{}
	}
	// WctCriticalSectionType and WctThreadWaitType, in either order.
	switch {
	case nodes[1].kind == 1 && nodes[3].kind == 6:
		return cyclePair{a, b}
	case nodes[1].kind == 6 && nodes[3].kind == 1:
		return cyclePair{b, a}
	}
	return cyclePair{}
}

func shutdownCycle(pid uint32) cyclePair {
	var none cyclePair
	if ok, _, _ := enumWindows.Call(noWindow, uintptr(pid)); ok == 0 {
		return none
	}
	s, err := syscall.CreateToolhelp32Snapshot(syscall.TH32CS_SNAPPROCESS|syscall.TH32CS_SNAPTHREAD, 0)
	if err != nil {
		return none
	}
	defer syscall.CloseHandle(s)
	var p syscall.ProcessEntry32
	p.Size = uint32(unsafe.Sizeof(p))
	found := false
	for err = syscall.Process32First(s, &p); err == nil; err = syscall.Process32Next(s, &p) {
		if strings.EqualFold(syscall.UTF16ToString(p.ExeFile[:]), "cloudmusic.exe") {
			if p.ProcessID != pid {
				return none
			}
			found = true
		}
	}
	if !found || err != syscall.ERROR_NO_MORE_FILES {
		return none
	}
	session, _, _ := openWCT.Call(0, 0)
	if session == 0 {
		return none
	}
	defer closeWCT.Call(session)
	var t struct{ Size, Usage, ID, Owner, Priority, Delta, Flags uint32 }
	t.Size = uint32(unsafe.Sizeof(t))
	for fn := firstThread; ; fn = nextThread {
		ok, _, _ := fn.Call(uintptr(s), uintptr(unsafe.Pointer(&t)))
		if ok == 0 {
			return none
		}
		if t.Owner != pid {
			continue
		}
		var nodes [16]waitNode
		var cycle uint32
		n := uint32(len(nodes))
		ok, _, _ = getChain.Call(session, 0, 0, uintptr(t.ID), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&nodes)), uintptr(unsafe.Pointer(&cycle)))
		if ok != 0 && cycle != 0 && n == 5 {
			if pair := identify(nodes[:n], pid); pair != (cyclePair{}) {
				return pair
			}
		}
	}
}

type exitEvidence struct {
	pair  cyclePair
	since time.Time
}

func (e *exitEvidence) confirmed(now time.Time, pair cyclePair) bool {
	if pair == (cyclePair{}) || pair != e.pair {
		e.pair, e.since = pair, now
		return false
	}
	return now.Sub(e.since) >= 350*time.Millisecond
}

//go:embed ui/exit.js
var exitScript string

// Keep the click listener independent of outstanding metadata requests.
func (g *exitGuard) watchMain(endpoint string) func() {
	d := websocket.Dialer{HandshakeTimeout: time.Second}
	c, _, err := d.Dial(endpoint, nil)
	if err != nil {
		return nil
	}
	c.SetReadLimit(64 << 10)
	go func() {
		defer c.Close()
		for id := 1; ; id++ {
			c.SetWriteDeadline(time.Now().Add(time.Second))
			if c.WriteJSON(map[string]any{"id": id, "method": "Runtime.evaluate", "params": map[string]any{
				"expression": exitScript, "awaitPromise": true, "returnByValue": true,
			}}) != nil {
				return
			}
			var reply struct {
				ID     int
				Result struct{ Result struct{ Value string } }
			}
			for reply.ID != id {
				if c.ReadJSON(&reply) != nil {
					return
				}
			}
			var clicked time.Time
			switch reply.Result.Result.Value {
			case "exit":
				clicked = time.Now()
			case "cancel":
			default:
				// A document reload destroys the pending promise.
				time.Sleep(500 * time.Millisecond)
				continue
			}
			select {
			case <-g.clicks:
			default:
			}
			select {
			case g.clicks <- clicked:
			default:
			}
		}
	}()
	return func() { c.Close() }
}

func (g *exitGuard) attach(proc *os.Process) bool {
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE, false, uint32(proc.Pid))
	if err != nil {
		return false
	}
	g.release = func() { syscall.CloseHandle(h); proc.Release() }
	g.clicks = make(chan time.Time, 1)
	g.watch = g.watchMain
	var evidence exitEvidence
	g.check = func(eligible bool) bool {
		if !eligible {
			evidence = exitEvidence{}
			return false
		}
		event, err := syscall.WaitForSingleObject(h, 0)
		if err != nil {
			return false
		}
		if event == syscall.WAIT_OBJECT_0 {
			return true
		}
		if event != syscall.WAIT_TIMEOUT {
			return false
		}
		pair := shutdownCycle(uint32(proc.Pid))
		if !evidence.confirmed(time.Now(), pair) {
			return false
		}
		// os.Process retains the original child handle, so PID reuse cannot target a new app.
		if proc.Kill() != nil {
			return false
		}
		fmt.Println("Recovered NetEase shutdown deadlock", proc.Pid, pair)
		return true
	}
	return true
}
