//go:build amd64

package main

import (
	"os"
	"strconv"
	"testing"
	"time"
)

func TestShutdownCycle(t *testing.T) {
	a, b := waitNode{kind: 8, pid: 11, tid: 22}, waitNode{kind: 8, pid: 11, tid: 33}
	cs, waitThread := waitNode{kind: 1}, waitNode{kind: 6}
	nodes := []waitNode{a, cs, b, waitThread, a}
	pair := cyclePair{22, 33}
	if identify(nodes, 11) != pair || identify([]waitNode{b, waitThread, a, cs, b}, 11) != pair {
		t.Fatal("cycle")
	}
	if identify(nodes, 12) != (cyclePair{}) || identify(nodes[:4], 11) != (cyclePair{}) {
		t.Fatal("wrong process or short chain")
	}
	nodes[2].pid = 12
	if identify(nodes, 11) != (cyclePair{}) {
		t.Fatal("cross-process")
	}
	var e exitEvidence
	now := time.Now()
	if e.confirmed(now, pair) || e.confirmed(now.Add(349*time.Millisecond), pair) || !e.confirmed(now.Add(350*time.Millisecond), pair) {
		t.Fatal("timing")
	}
	if e.confirmed(now.Add(4*time.Second), cyclePair{}) || e.confirmed(now.Add(5*time.Second), pair) {
		t.Fatal("reset")
	}
}
func TestExitRequest(t *testing.T) {
	now := time.Now()
	var r exitRequest
	if r.active(now, false) {
		t.Fatal("no exit click")
	}
	r.clicked = now
	if r.active(now.Add(5*time.Second), false) {
		t.Fatal("stale click")
	}
	r.clicked = now
	if !r.active(now, true) || !r.active(now.Add(time.Second), false) || !r.active(now.Add(10*time.Second), false) {
		t.Fatal("late shutdown deadlock")
	}
	if r.active(now.Add(11*time.Second), true) || r.active(now.Add(12*time.Second), false) {
		t.Fatal("reconnected")
	}
	r = exitRequest{clicked: now, disconnected: true}
	if r.active(now.Add(reconnectWindow), false) {
		t.Fatal("timeout")
	}
}
func TestCheckExisting(t *testing.T) {
	id, err := strconv.ParseUint(os.Getenv("NETEASEKR_CHECK_PID"), 10, 32)
	if err != nil {
		t.Skip()
	}
	t.Log("cycle", shutdownCycle(uint32(id)))
}
