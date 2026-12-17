package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os/exec"
	"reflect"
	"slices"
	"strings"
	"time"
)

type session struct {
	cmd        *exec.Cmd
	pid        uint32
	stdin      io.WriteCloser
	replies    chan obj
	done, stop chan struct{}
	err        error
	initial    obj
	rows       []obj
}

func open(image string) *session {
	s := &session{cmd: exec.Command(image, "--automation-stdio"), replies: make(chan obj, 8), done: make(chan struct{}), stop: make(chan struct{})}
	var e error
	s.stdin, e = s.cmd.StdinPipe()
	check(e)
	out, e := s.cmd.StdoutPipe()
	check(e)
	check(s.cmd.Start())
	s.pid = uint32(s.cmd.Process.Pid)
	go func() {
		defer func() { close(s.replies); out.Close(); s.err = s.cmd.Wait(); close(s.done) }()
		r := bufio.NewReaderSize(out, 8192)
		for {
			b, e := r.ReadSlice('\n')
			if e != nil {
				return
			}
			var reply obj
			if json.Unmarshal(b, &reply) != nil || reply == nil {
				return
			}
			select {
			case s.replies <- reply:
			case <-s.stop:
				return
			}
		}
	}()
	good := false
	defer func() {
		if !good {
			s.finish()
		}
	}()
	s.initial = s.receive()
	good = true
	return s
}
func (s *session) finish() {
	close(s.stop)
	s.stdin.Close()
	select {
	case <-s.done:
	case <-time.After(2 * time.Second):
		s.cmd.Process.Kill()
		<-s.done
	}
}
func (s *session) wait() {
	select {
	case <-s.done:
		check(s.err)
	case <-time.After(5 * time.Second):
		panic("GUI exit timeout")
	}
}
func (s *session) alive() bool {
	select {
	case <-s.done:
		return false
	default:
		return true
	}
}
func (s *session) receive() obj {
	select {
	case v, ok := <-s.replies:
		require(ok, "GUI closed its reply pipe or sent invalid data")
		return v
	case <-time.After(5 * time.Second):
		panic("GUI reply timed out after 5 seconds")
	}
}
func (s *session) wire(command string) obj {
	_, e := io.WriteString(s.stdin, command+"\n")
	check(e)
	return s.receive()
}
func (s *session) request(command string) obj {
	v := s.wire(command)
	require(v["ok"] == true, "GUI rejected "+command)
	return v
}
func (s *session) add(v obj) obj { s.rows = append(s.rows, v); return v }
func (s *session) report(kind string) obj {
	return obj{"ok": true, "verification": kind, "observations": s.rows, "processExited": true}
}
func (s *session) closeGUI()  { require(s.request("close")["closed"] == true, "close failed"); s.wait() }
func n(v obj, k string) int   { return int(v[k].(float64)) }
func sub(v obj, k string) obj { return v[k].(obj) }
func same(a, b obj, keys ...string) bool {
	for _, k := range keys {
		if _, ok := a[k]; !ok || !reflect.DeepEqual(a[k], b[k]) {
			return false
		}
	}
	return true
}
func sameData(a, b obj) bool      { return same(a, b, "input", "result", "edits", "clicks", "status") }
func without(v obj, k string) obj { a := maps.Clone(v); delete(a, k); return a }
func (s *session) key(name, focus string) obj {
	code, flags := 13, 0
	if strings.HasSuffix(name, "tab") {
		code = 9
	} else if name == "escape" {
		code = 27
	}
	if name == "shift-tab" {
		flags = 1
	} else if strings.HasPrefix(name, "ctrl-") {
		flags = 2
	}
	require(keys[name] != nil && name != "alt-f4" && slices.Contains([]string{"input", "apply", "keep"}, focus), "invalid key or focus")
	ctrl := map[string]int{"input": 201, "apply": 202}[focus]
	ready := s.request(fmt.Sprintf("arm-key\t%d\t%d", code, ctrl))
	require(n(ready, "pid") == int(s.pid) && n(ready, "awaitingKey") == code, "GUI did not arm key")
	if ctrl == 0 {
		ctrl = n(ready, "focus")
	}
	require(ctrl > 0, "no focused control")
	t := keyboard(s.pid, name, uintptr(ctrl), nil)
	v := s.receive()
	require(v["ok"] == true && n(v, "keyCode") == code && (n(v, "keyFlags") == flags || n(v, "keyFlags") == flags|32) && n(v, "keyFocus") == ctrl && n(v, "keys") == n(ready, "keys")+1, "missing native key delivery or Fairy keyboard acknowledgement")
	if v["closed"] == true {
		s.wait()
	}
	v["desktopInput"] = t.receipt
	return v
}
func (s *session) ime(keys ...byte) (v obj) {
	ready := s.request("ime-focus")
	require(n(ready, "focus") == 201, "IME focus")
	t := keyboard(s.pid, "ime-strokes", 201, keys)
	expected := n(sub(ready, "ime"), "nativeKeys")
	for _, k := range keys {
		if k != 21 {
			expected++
		}
	}
	deadline := time.Now().Add(6 * time.Second)
	stable := 0
	var prior obj
	for {
		if !s.alive() {
			return obj{"ok": true, "closed": true, "desktopInput": t.receipt}
		}
		t.check()
		v = s.wire("state")
		if reflect.DeepEqual(prior, v) {
			stable++
		} else {
			stable = 0
		}
		if stable >= 4 && n(sub(v, "ime"), "nativeKeys") >= expected {
			v["desktopInput"] = t.receipt
			return v
		}
		require(time.Now().Before(deadline), "native IME input did not settle")
		prior = v
		time.Sleep(40 * time.Millisecond)
	}
}
