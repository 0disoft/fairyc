package cdriver

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMSVCLockEvidence(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	write := func(name, body string) string {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, file := range []string{"cl.exe", "link.exe", "c1.dll", "c2.dll", "system.h", "system lib.lib"} {
		write(file, file)
	}
	tc := WindowsHostToolchain{Path: filepath.Join(root, "cl.exe"), Version: "14.41", SDKVersion: "10.0.1", Environment: []string{"LIB=" + root, "INCLUDE=" + root}}
	run := func(l *NativeLock, flag, report string) error {
		dir := t.TempDir()
		c, err := l.beginMSVC(ctx, tc, dir, false)
		if err != nil {
			return err
		}
		c.command([]string{flag, "/Fo:" + filepath.Join(dir, "a.obj")})
		if err := c.add(ctx, "include", filepath.Join(root, "system.h")); err != nil {
			return err
		}
		body := fmt.Sprintf("\"%s\"\r\n\"%s\"\r\n", filepath.Join(dir, "a.obj"), filepath.Join(root, "system lib.lib"))
		if report != "" {
			body = report
		}
		if err := os.WriteFile(filepath.Join(dir, msvcLinkReport), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return c.finish(ctx, []string{"a.obj"})
	}
	l := &NativeLock{Inputs: "development"}
	if err := run(l, "/Od", ""); err != nil || len(l.Digest) != 64 {
		t.Fatal(err, l.Digest)
	}
	same := func() *NativeLock { return &NativeLock{Inputs: l.Inputs, Expected: l.Digest} }
	if err := run(same(), "/Od", ""); err != nil {
		t.Fatal(err)
	}
	reject := func(x *NativeLock, flag, report string) {
		t.Helper()
		if err := run(x, flag, report); err == nil || x.Digest != "" {
			t.Fatal("accepted changed input", x)
		}
	}
	reject(same(), "/O2", "")
	changed := same()
	changed.Inputs = "development-run"
	reject(changed, "/Od", "")
	tc.SDKVersion += "x"
	reject(same(), "/Od", "")
	tc.SDKVersion = "10.0.1"
	for _, bad := range []string{"garbage", "\"relative.lib\"", "\"" + filepath.Join(root, "system lib.lib") + "\""} {
		reject(&NativeLock{}, "/Od", bad)
	}
	for _, name := range []string{"cl.exe", "link.exe", "c1.dll", "c2.dll", "system.h", "system lib.lib"} {
		write(name, strings.Repeat("x", len(name)))
		reject(same(), "/Od", "")
		if err := l.RecheckMSVC(ctx); err == nil {
			t.Fatal("missed mutation", name)
		}
		if err := run(l.variant("release"), "/O2", ""); err == nil {
			t.Fatal("missed profile drift", name)
		}
		write(name, name)
	}
}

func TestMSVCLockSourceReport(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	src := filepath.Join(dir, "file.c")
	header := filepath.Join(dir, "header.h")
	data := map[string]any{"Source": src, "Includes": []string{header}}
	for _, bad := range []string{"", "Source", "ImportedModules", "ImportedHeaderUnits", "other directory"} {
		if bad == "other directory" {
			data["Source"] = filepath.Join(dir, "other", "file.c")
		} else if bad != "" {
			data[bad] = []string{"other"}
		}
		b, err := json.Marshal(map[string]any{"Version": "1.2", "Data": data})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, append([]byte{0xef, 0xbb, 0xbf}, b...), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := readMSVCReport(path, src)
		if bad == "" && (err != nil || len(got) != 1 || got[0] != header) || bad != "" && err == nil {
			t.Fatal(bad, got, err)
		}
		delete(data, bad)
		data["Source"] = src
	}
}
