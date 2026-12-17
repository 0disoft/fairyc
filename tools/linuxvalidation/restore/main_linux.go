// Standalone Linux receiver. Verify SHA256SUMS before invoking this program.
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func check(e error) {
	if e != nil {
		panic(e)
	}
}
func require(ok bool, msg string) {
	if !ok {
		panic(msg)
	}
}
func body(path string) []byte {
	require(fs.ValidPath(path) && !strings.ContainsAny(path, "\\:\x00\t\n\r"), "unsafe manifest path")
	p := ""
	for _, part := range strings.Split(path, "/") {
		if p != "" {
			p += "/"
		}
		p += part
		stat, e := os.Lstat(p)
		check(e)
		if p == path {
			require(stat.Mode().IsRegular() && stat.Sys().(*syscall.Stat_t).Nlink == 1, "nonregular or hardlinked file")
		} else {
			require(stat.IsDir(), "unsafe parent")
		}
	}
	b, e := os.ReadFile(path)
	check(e)
	return b
}
func git(data []byte, args ...string) string {
	cmd := exec.Command("git", append([]string{"-c", "core.autocrlf=false"}, args...)...)
	cmd.Dir = "source"
	cmd.Stdin = bytes.NewReader(data)
	out, e := cmd.Output()
	check(e)
	return strings.TrimSpace(string(out))
}
func main() {
	_, e := os.Lstat("source/.git")
	require(os.IsNotExist(e), "existing Git context")
	var m struct {
		SchemaVersion, GitObjectFormat, SourceRevision, SourceTree string
		SourceFileCount                                            int
		Files                                                      []struct {
			Path, Mode, SHA256, GitBlob string
			Bytes                       int
		}
	}
	check(json.Unmarshal(body("manifest.json"), &m))
	require(m.SchemaVersion == "fairyc.linux-validation-handoff/v1" && (m.GitObjectFormat == "sha1" || m.GitObjectFormat == "sha256"), "unexpected manifest")
	seen := map[string]bool{}
	count := 0
	var commit []byte
	for _, item := range m.Files {
		require(!seen[item.Path], "duplicate path")
		seen[item.Path] = true
		b := body(item.Path)
		require(len(b) == item.Bytes && fmt.Sprintf("%x", sha256.Sum256(b)) == item.SHA256, "payload digest mismatch")
		if item.Path == "snapshot.commit" {
			commit = b
		}
		if strings.HasPrefix(item.Path, "source/") {
			require(item.Mode == "100644" || item.Mode == "100755", "invalid Git mode")
			count++
		}
	}
	require(len(commit) > 0 && count == m.SourceFileCount, "incomplete snapshot")
	var index bytes.Buffer
	for _, item := range m.Files {
		if name, ok := strings.CutPrefix(item.Path, "source/"); ok {
			mode := os.FileMode(0644)
			if item.Mode == "100755" {
				mode = 0755
			}
			check(os.Chmod(item.Path, mode))
			fmt.Fprintf(&index, "%s %s\t%s\x00", item.Mode, item.GitBlob, name)
		}
	}
	git(nil, "init", "--object-format="+m.GitObjectFormat)
	git(nil, "config", "core.autocrlf", "false")
	git(nil, "add", "--force", "--all")
	git(index.Bytes(), "update-index", "-z", "--index-info")
	require(git(nil, "write-tree") == m.SourceTree, "source tree mismatch")
	rev := git(commit, "hash-object", "-t", "commit", "-w", "--stdin")
	require(rev == m.SourceRevision, "revision mismatch")
	git(nil, "update-ref", "--no-deref", "HEAD", rev)
	git(nil, "config", "core.filemode", "false")
	require(git(nil, "status", "--porcelain", "--untracked-files=all") == "", "dirty extracted tree")
	fmt.Println(rev)
}
