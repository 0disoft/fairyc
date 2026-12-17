package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func write(root, name string, b []byte) {
	p := filepath.Join(root, name)
	check(os.MkdirAll(filepath.Dir(p), 0755))
	check(os.WriteFile(p, b, 0644))
}
func fixture(t *testing.T) string {
	root := t.TempDir()
	for _, env := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		t.Setenv(env, "")
		check(os.Unsetenv(env))
	}
	git(root, "init")
	git(root, "config", "user.name", "Fixture")
	git(root, "config", "user.email", "test@example.invalid")
	git(root, "config", "commit.gpgsign", "false")
	git(root, "config", "core.autocrlf", "false")
	write(root, ".gitignore", []byte(".cache/\n"))
	write(root, "run", bytes.Repeat([]byte("test\n"), 500))
	write(root, "binary", []byte{0, 255, 3})
	for _, file := range receipts {
		write(root, file, []byte("receipt\n"))
	}
	for _, file := range []string{"main.go", "process_linux.go", "handoff.go", "restore/main_linux.go"} {
		write(root, "tools/linuxvalidation/"+file, read(file))
	}
	for k, g := range groups {
		var b strings.Builder
		for _, test := range g.tests {
			fmt.Fprintf(&b, "func %s(t *testing.T) {}\n", test)
		}
		write(root, g.pkg+"/"+k+"_test.go", []byte(b.String()))
	}
	git(root, "add", ".")
	check(os.Chmod(filepath.Join(root, "run"), 0755))
	git(root, "update-index", "--chmod=+x", "run")
	git(root, "commit", "-m", "fixture")
	return root
}
func TestSnapshot(t *testing.T) {
	root := fixture(t)
	first := pack(root, ".cache/a", 60)
	second := pack(root, ".cache/b", 60)
	b := read(filepath.Join(root, ".cache/a/handoff.zip"))
	if first["sha256"] != digest(b) || second["sha256"] != digest(b) || first["linuxNativeExecuted"] != false || string(read(filepath.Join(root, ".cache/a/handoff.zip.sha256"))) != digest(b)+"  handoff.zip\n" {
		t.Fatal(first, second)
	}
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	check(e)
	dir := t.TempDir()
	last := ""
	for _, f := range z.File {
		n, ok := strings.CutPrefix(f.Name, prefix)
		if !ok || n <= last || f.Method != zip.Deflate {
			t.Fatal(n)
		}
		last = n
		r, e := f.Open()
		check(e)
		data, e := io.ReadAll(r)
		check(e)
		check(r.Close())
		write(dir, n, data)
		if src, ok := strings.CutPrefix(n, "source/"); ok {
			if !bytes.Equal(data, read(filepath.Join(root, src))) || (f.Mode().Perm() == 0755) != (src == "run") {
				t.Fatal(src)
			}
			if src == "run" && f.CompressedSize64 >= f.UncompressedSize64 {
				t.Fatal("uncompressed")
			}
		}
	}
	var p plan
	check(json.Unmarshal(read(filepath.Join(dir, "plan.json")), &p))
	if !slices.Equal(p.Groups, allGroups) || p.Root != "." || len(p.Commands) != 6 {
		t.Fatal(p)
	}
	count := 0
	for _, c := range p.Commands {
		count += len(c.Roots)
		if !slices.Equal(c.Args, []string{"go", "test", "-mod=readonly", "-count=1", "-json", "-timeout", "60s", c.Package, "-run", "^(" + strings.Join(c.Roots, "|") + ")$"}) {
			t.Fatal(c)
		}
	}
	var obs struct {
		LinuxNativeExecuted bool
		Remaining           []object
	}
	check(json.Unmarshal(read(filepath.Join(dir, "remaining-observations.json")), &obs))
	if count != 17 || obs.LinuxNativeExecuted || len(obs.Remaining) != 4 {
		t.Fatal(count, obs)
	}
	if runtime.GOOS != "linux" {
		return
	}
	run := func(name string, args ...string) error {
		cmd := exec.Command(name, args...)
		cmd.Dir = dir
		out, e := cmd.CombinedOutput()
		if e != nil {
			t.Log(string(out))
		}
		return e
	}
	check(run("sha256sum", "-c", "SHA256SUMS"))
	check(run("go", "build", "-o", "receiver", "restore.go"))
	file := filepath.Join(dir, "source/run")
	other := filepath.Join(dir, "source/tools/linuxvalidation/main.go")
	original := read(other)
	manifest := read(filepath.Join(dir, "manifest.json"))
	for _, kind := range []string{"hard", "sym", "changed", "unsafe"} {
		switch kind {
		case "hard", "sym":
			check(os.Rename(other, other+".orig"))
			link := os.Link
			if kind == "sym" {
				link = os.Symlink
			}
			check(link(other+".orig", other))
		case "changed":
			write(dir, "source/tools/linuxvalidation/main.go", []byte("changed"))
		case "unsafe":
			write(dir, "manifest.json", bytes.ReplaceAll(manifest, []byte("source/tools/linuxvalidation/main.go"), []byte("../escape")))
		}
		if run("./receiver") == nil {
			t.Fatal(kind)
		}
		st, e := os.Stat(file)
		check(e)
		if st.Mode().Perm()&0111 != 0 {
			t.Fatal("premature chmod")
		}
		switch kind {
		case "hard", "sym":
			check(os.Remove(other))
			check(os.Rename(other+".orig", other))
		case "changed":
			write(dir, "source/tools/linuxvalidation/main.go", original)
		case "unsafe":
			write(dir, "manifest.json", manifest)
		}
	}
	check(run("./receiver"))
	st, e := os.Stat(file)
	check(e)
	if st.Mode().Perm() != 0755 || clean(filepath.Join(dir, "source")) != clean(root) {
		t.Fatal("restoration")
	}
}
func TestRefusals(t *testing.T) {
	for _, name := range []string{".git/config", "foo/..", "/x", "a\\b", "LPT1.txt", "a:", "x.", "x ", ".cache/a", "credentials.json", "a.key", "a.zip", ".env", "build/x", "e\u0301"} {
		rejected(t, func() { safe(name, true) })
	}
	for _, s := range []string{"120000 blob 1\tfoo", "160000 commit 1\tfoo", "100644 blob 1\ta\x00100644 blob 2\tA"} {
		rejected(t, func() { entries([]byte(s)) })
	}
	for _, kind := range []string{"link", "path", "bytes", "secret", "missing", "duplicate"} {
		var buf bytes.Buffer
		tw := tar.NewWriter(&buf)
		b := []byte("abc")
		if kind == "secret" {
			b = []byte("AKIA" + strings.Repeat("X", 16))
		}
		files := map[string]entry{"x": {"100644", oid("blob", "sha1", b)}}
		if kind == "bytes" {
			b = []byte("xyz")
		}
		h := &tar.Header{Name: "x", Mode: 0644, Size: int64(len(b))}
		if kind == "path" {
			h.Name = "../x"
		}
		if kind == "link" {
			h.Typeflag = tar.TypeSymlink
			h.Size = 0
			b = nil
		}
		if kind != "missing" {
			check(tw.WriteHeader(h))
			_, e := tw.Write(b)
			check(e)
		}
		if kind == "duplicate" {
			check(tw.WriteHeader(h))
			_, e := tw.Write(b)
			check(e)
		}
		check(tw.Close())
		rejected(t, func() { sources(buf.Bytes(), files, "sha1") })
	}
}
func TestDirtyAndArchive(t *testing.T) {
	for _, kind := range []string{"tracked", "staged", "untracked", "assume-unchanged", "skip-worktree", "export-ignore", "export-subst", "missing"} {
		t.Run(kind, func(t *testing.T) {
			r := fixture(t)
			switch kind {
			case "tracked", "staged":
				write(r, "binary", nil)
				if kind == "staged" {
					git(r, "add", "binary")
				}
			case "untracked":
				write(r, "extra", nil)
			case "assume-unchanged", "skip-worktree":
				git(r, "update-index", "--"+kind, "binary")
				write(r, "binary", nil)
			case "export-ignore", "export-subst":
				write(r, ".gitattributes", []byte("binary "+kind+"\n"))
				write(r, "binary", []byte("$Format:%H$"))
				git(r, "add", ".")
				git(r, "commit", "-m", "attrs")
			case "missing":
				git(r, "rm", "internal/cli/cli_test.go")
				git(r, "commit", "-m", "missing")
			}
			rejected(t, func() { pack(r, ".cache/new", 60) })
			if _, e := os.Stat(filepath.Join(r, ".cache/new")); !os.IsNotExist(e) {
				t.Fatal(e)
			}
		})
	}
}
func TestOutput(t *testing.T) {
	r := fixture(t)
	for _, p := range []string{"out", ".cache/../x", ".cache"} {
		rejected(t, func() { outputDir(r, p) })
	}
	check(os.MkdirAll(filepath.Join(r, ".cache/existing"), 0700))
	rejected(t, func() { publish(r, ".cache/existing", nil, func() {}) })
	if runtime.GOOS != "windows" {
		check(os.Symlink(t.TempDir(), filepath.Join(r, ".cache/link")))
		rejected(t, func() { publish(r, ".cache/link/out", nil, func() {}) })
	}
	for _, foreign := range []bool{false, true} {
		p := filepath.Join(r, ".cache/new/handoff.zip")
		rejected(t, func() {
			publish(r, ".cache/new", nil, func() {
				if foreign {
					check(os.Rename(p, p+".old"))
					write(r, ".cache/new/handoff.zip", []byte("foreign"))
				}
				panic("revision changed")
			})
		})
		if foreign {
			if string(read(p)) != "foreign" {
				t.Fatal("foreign leaf removed")
			}
		} else if _, e := os.Stat(filepath.Dir(p)); !os.IsNotExist(e) {
			t.Fatal(e)
		}
	}
}
