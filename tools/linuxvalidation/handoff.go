package main

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha1"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"fmt"
	"golang.org/x/text/cases"
	"golang.org/x/text/unicode/norm"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"
	"unicode/utf8"
)

const prefix = "fairyc-linux-validation/"

var allGroups = []string{"candidatebuild", "trap-runtime", "runtime", "fetch-host", "fetch-native", "cli"}
var receipts = []string{
	"docs/development/linux-native-batch-20261107.md",
	"docs/development/candidate-linux-package-20261107.md",
	"docs/development/candidate-linux-runtime-sync-20261106.md",
	"docs/development/candidate-linux-package-fetch-20261106.md",
	"docs/development/candidate-linux-fetch-cli-20261106.md",
	"docs/development/candidate-linux-atlas-cli-20261106.md",
	"docs/development/candidate-linux-atlas-edit-20261106.md",
	"docs/abi/linux-toolchain-v0.md",
}

//go:embed restore/main_linux.go
var restore []byte
var forbiddenDirs = strings.Fields(".git .cache build node_modules dist __pycache__ .venv venv _toolchain toolchains offlinearchives offline-archives offline_archives secrets .ssh .aws")
var forbiddenExtensions = strings.Fields(".zip .tar .gz .tgz .xz .7z .rar .exe .dll .so .o .obj .pyc .pfx .p12 .pem .key")
var secret = regexp.MustCompile(`(?m)^-----BEGIN (?:RSA |EC |OPENSSH |DSA |ENCRYPTED )?PRIVATE KEY-----|\bAKIA[0-9A-Z]{16}\b|\bsk-proj-[A-Za-z0-9_-]{30,}`)
var forbiddenName = regexp.MustCompile(`(?i)^(con|prn|aux|nul|com[1-9]|lpt[1-9])(?:\..*)?$`)
var unsafeName = regexp.MustCompile(`[\\<>:"|?*\x00-\x1f\x7f]`)

func safe(name string, source bool) {
	require(utf8.ValidString(name) && norm.NFC.IsNormalString(name) && fs.ValidPath(name) && name != "." && !unsafeName.MatchString(name), "unsafe path")
	for _, part := range strings.Split(name, "/") {
		require(!strings.HasSuffix(part, ".") && !strings.HasSuffix(part, " ") && !forbiddenName.MatchString(part), "unsafe component")
		if source {
			require(!slices.Contains(forbiddenDirs, strings.ToLower(part)), "forbidden directory")
		}
	}
	if source {
		leaf := strings.ToLower(path.Base(name))
		require(!strings.HasPrefix(leaf, ".env") && !slices.Contains(strings.Fields("credentials credentials.json id_rsa id_ed25519"), leaf), "credential path")
		require(!slices.Contains(forbiddenExtensions, path.Ext(leaf)) || name == "internal/projectscaffold/assets/win32.zip", "tracked artifact: "+name)
	}
}
func git(root string, args ...string) []byte {
	cmd := exec.Command("git", append([]string{"--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "core.untrackedCache=false"}, args...)...)
	cmd.Dir = root
	b, e := cmd.Output()
	require(e == nil, "git operation failed: "+args[0])
	return b
}
func query(root string, args ...string) string { return strings.TrimSpace(string(git(root, args...))) }
func clean(root string) string {
	require(len(git(root, "status", "--porcelain=v1", "-z", "--untracked-files=all", "--ignore-submodules=none")) == 0, "dirty source tree")
	for _, line := range strings.Split(string(git(root, "ls-files", "-v", "-z")), "\x00") {
		if line != "" {
			require(line[0] != 'S' && (line[0] < 'a' || line[0] > 'z'), "hidden index change")
		}
	}
	return query(root, "rev-parse", "--verify", "HEAD^{commit}")
}
func digest(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }
func oid(kind, algorithm string, b []byte) string {
	raw := append(fmt.Appendf(nil, "%s %d\x00", kind, len(b)), b...)
	if algorithm == "sha1" {
		return fmt.Sprintf("%x", sha1.Sum(raw))
	}
	require(algorithm == "sha256", "unknown Git algorithm")
	return digest(raw)
}

type entry struct{ mode, hash string }

func entries(raw []byte) map[string]entry {
	files := map[string]entry{}
	seen := map[string]bool{}
	fold := cases.Fold()
	for _, line := range strings.Split(string(raw), "\x00") {
		if line == "" {
			continue
		}
		meta, name, ok := strings.Cut(line, "\t")
		m := strings.Fields(meta)
		require(ok && len(m) == 3 && (m[0] == "100644" || m[0] == "100755") && m[1] == "blob", "nonregular Git entry")
		safe(name, true)
		key := fold.String(name)
		require(!seen[key], "case alias")
		seen[key] = true
		files[name] = entry{m[0], m[2]}
	}
	return files
}
func sources(raw []byte, files map[string]entry, algorithm string) map[string][]byte {
	archive := tar.NewReader(bytes.NewReader(raw))
	seen, dirs := map[string]bool{}, map[string]bool{}
	for name := range files {
		for d := path.Dir(name); d != "."; d = path.Dir(d) {
			dirs[d] = true
		}
	}
	result := map[string][]byte{}
	for {
		member, e := archive.Next()
		if e == io.EOF {
			break
		}
		check(e)
		name := member.Name
		if member.Typeflag == tar.TypeXGlobalHeader && name == "pax_global_header" && len(member.PAXRecords) == 1 && member.PAXRecords["comment"] != "" {
			continue
		}
		if member.Typeflag == tar.TypeDir {
			name = strings.TrimSuffix(name, "/")
		}
		safe(name, false)
		require(!seen[name], "duplicate archive entry")
		seen[name] = true
		if member.Typeflag == tar.TypeDir {
			require(dirs[name], "unexpected directory")
			continue
		}
		item, ok := files[name]
		require(ok && member.Typeflag == tar.TypeReg, "unexpected archive entry")
		data, e := io.ReadAll(archive)
		check(e)
		require(oid("blob", algorithm, data) == item.hash, "archive bytes differ from Git blob")
		require(!secret.Match(data), "possible tracked credential: "+name)
		result[name] = data
	}
	require(len(result) == len(files), "missing archive entry")
	if b, ok := result["internal/projectscaffold/assets/win32.zip"]; ok {
		var manifest struct{ BundleSHA256 string }
		check(json.Unmarshal(result["internal/projectscaffold/assets/win32.inputs.json"], &manifest))
		require(manifest.BundleSHA256 == digest(b), "unverified starter archive")
		zr, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
		check(e)
		require(len(zr.File) <= 128, "starter count")
		total := 0
		for _, f := range zr.File {
			safe(f.Name, true)
			require(f.Mode().IsRegular() && f.UncompressedSize64 <= 1<<20 && !strings.HasSuffix(f.Name, ".zip"), "starter entry")
			stream, e := f.Open()
			check(e)
			content, e := io.ReadAll(io.LimitReader(stream, (1<<20)+1))
			check(stream.Close())
			check(e)
			total += len(content)
			require(len(content) <= 1<<20 && total <= 4<<20 && !secret.Match(content), "invalid starter content")
		}
	}
	return result
}
func zipData(payload map[string][]byte, files map[string]entry) []byte {
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	z.RegisterCompressor(zip.Deflate, func(w io.Writer) (io.WriteCloser, error) { return flate.NewWriter(w, 6) })
	for _, name := range slices.Sorted(maps.Keys(payload)) {
		safe(name, false)
		header := zip.FileHeader{Name: prefix + name, Method: zip.Deflate, ModifiedDate: 33}
		header.SetMode(0644)
		if p, ok := strings.CutPrefix(name, "source/"); ok && files[p].mode == "100755" {
			header.SetMode(0755)
		}
		w, e := z.CreateHeader(&header)
		check(e)
		_, e = w.Write(payload[name])
		check(e)
	}
	check(z.Close())
	return buf.Bytes()
}
func payloadFor(data map[string][]byte, files map[string]entry, revision, tree, algo string, commit []byte, deadline int) map[string][]byte {
	inventory := fstest.MapFS{}
	payload := map[string][]byte{}
	total := 0
	for name, b := range data {
		inventory[name] = &fstest.MapFile{Data: b}
		payload["source/"+name] = b
		total += len(b)
	}
	p := makePlan(inventory, ".", allGroups, deadline)
	payload["plan.json"] = encode(p)
	payload["snapshot.commit"] = commit
	payload["restore.go"] = restore
	var authored []string
	for _, name := range receipts {
		_, ok := data[name]
		require(ok, "missing receipt "+name)
		authored = append(authored, "source/"+name)
	}
	payload["remaining-observations.json"] = encode(object{"linuxNativeExecuted": false, "complete": false, "scope": "All selected roots await Linux replay.", "authoredReceipts": authored, "remaining": []object{
		{"id": "trusted-tls", "status": "unexecuted", "observation": "Trusted HTTPS with libcurl, CA trust and publication."},
		{"id": "atlas-stdio-pipes", "status": "unexecuted", "observation": "Atlas stdio before EOF, SIGPIPE and closed pipes."},
		{"id": "cold-warm-cache", "status": "unexecuted", "observation": "Linux publication, reuse, corruption and offline replay."},
		{"id": "consecutive-self-build-full-acceptance", "status": "unexecuted", "observation": "Consecutive self-builds and distribution acceptance."},
	}})
	options := "--group " + strings.Join(allGroups, " --group ") + " --timeout-seconds " + strconv.Itoa(deadline)
	payload["README.md"] = fmt.Appendf(nil, `# Linux source validation

Revision %s, tree %s (%s). UNEXECUTED. Review remaining-observations.json before interpreting results.
Verify the external handoff.zip.sha256 and extract into a new folder. From this directory run

    sha256sum -c SHA256SUMS
    go run restore.go
    cd source
    go run ./tools/linuxvalidation %s --output .cache/linux-handoff-plan

Use Ubuntu amd64 with the Go version in go.mod, Git, GCC, Clang, pkg-config, libcurl,
development headers, a trusted CA store and an offline Go module cache. See docs/abi/linux-toolchain-v0.md.
To execute the selected tests separately, run

    go run ./tools/linuxvalidation --execute %s --output .cache/linux-handoff-native
`, revision, tree, algo, options, options)
	var list []object
	for _, name := range slices.Sorted(maps.Keys(payload)) {
		b := payload[name]
		f := object{"path": name, "bytes": len(b), "sha256": digest(b)}
		if src, ok := strings.CutPrefix(name, "source/"); ok {
			f["mode"] = files[src].mode
			f["gitBlob"] = files[src].hash
		}
		list = append(list, f)
	}
	payload["manifest.json"] = encode(object{"schemaVersion": "fairyc.linux-validation-handoff/v1", "sourceRevision": revision, "sourceTree": tree, "gitObjectFormat": algo, "sourceFileCount": len(data), "sourceBytes": total, "linuxNativeExecuted": false, "planCwd": ".", "files": list})
	var sums strings.Builder
	for _, name := range slices.Sorted(maps.Keys(payload)) {
		fmt.Fprintf(&sums, "%s  %s\n", digest(payload[name]), name)
	}
	payload["SHA256SUMS"] = []byte(sums.String())
	return payload
}
func outputDir(root, output string) string {
	require(!slices.Contains(strings.Split(filepath.ToSlash(output), "/"), ".."), "output traversal")
	if !filepath.IsAbs(output) {
		output = filepath.Join(root, output)
	}
	relative, e := filepath.Rel(root, output)
	check(e)
	name := filepath.ToSlash(relative)
	safe(name, false)
	require(strings.HasPrefix(name, ".cache/"), "expected new .cache directory")
	git(root, "check-ignore", "-q", "--no-index", "--", name+"/probe")
	return relative
}
func checkDir(p string) os.FileInfo {
	info, e := os.Lstat(p)
	check(e)
	require(info.IsDir() && info.Mode()&os.ModeSymlink == 0 && !reparse(p), "unsafe output directory")
	return info
}
func publish(root, rel string, data []byte, checkRevision func()) {
	current := root
	for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
		current = filepath.Join(current, part)
		if e := os.Mkdir(current, 0700); e != nil {
			require(current != filepath.Join(root, rel) && os.IsExist(e), "output exists or cannot be created")
		}
		checkDir(current)
	}
	id := checkDir(current)
	dir, e := os.OpenRoot(current)
	check(e)
	verify := func() {
		p := root
		for _, part := range strings.Split(filepath.ToSlash(rel), "/") {
			p = filepath.Join(p, part)
			checkDir(p)
		}
		require(os.SameFile(id, checkDir(p)), "output identity changed")
	}
	created := map[string]os.FileInfo{}
	done := false
	defer func() {
		defer dir.Close()
		if done {
			return
		}
		verify()
		for name, info := range created {
			if actual, e := dir.Lstat(name); e == nil && os.SameFile(info, actual) {
				_ = dir.Remove(name)
			}
		}
		_ = dir.Close()
		verify()
		_ = os.Remove(current)
	}()
	for _, name := range []string{"handoff.zip", "handoff.zip.sha256"} {
		verify()
		f, e := dir.OpenFile(name, os.O_WRONLY|os.O_EXCL|os.O_CREATE, 0600)
		check(e)
		info, e := f.Stat()
		if e != nil {
			f.Close()
			check(e)
		}
		created[name] = info
		b := data
		if name != "handoff.zip" {
			b = []byte(digest(data) + "  handoff.zip\n")
		}
		_, e = f.Write(b)
		closeErr := f.Close()
		check(e)
		check(closeErr)
	}
	checkRevision()
	verify()
	done = true
}
func pack(root, output string, deadline int) object {
	top, e := filepath.EvalSymlinks(query(root, "rev-parse", "--show-toplevel"))
	check(e)
	real, e := filepath.EvalSymlinks(root)
	check(e)
	require(real == top, "expected repository root")
	revision := clean(root)
	rel := outputDir(root, output)
	algorithm := query(root, "rev-parse", "--show-object-format")
	tree := query(root, "rev-parse", revision+"^{tree}")
	files := entries(git(root, "ls-tree", "-r", "-z", "--full-tree", revision))
	data := sources(git(root, "archive", "--format=tar", revision), files, algorithm)
	for _, name := range []string{"main.go", "process_linux.go", "handoff.go", "restore/main_linux.go"} {
		file := "tools/linuxvalidation/" + name
		require(len(data[file]) > 0 && bytes.Equal(data[file], read(filepath.Join(root, file))), "collector source mismatch")
	}
	commit := git(root, "cat-file", "commit", revision)
	require(oid("commit", algorithm, commit) == revision, "unexpected commit hash")
	payload := payloadFor(data, files, revision, tree, algorithm, commit, deadline)
	archive := zipData(payload, files)
	verify := func() { require(clean(root) == revision, "revision changed during packaging") }
	verify()
	publish(root, rel, archive, verify)
	return object{"sourceRevision": revision, "sourceTree": tree, "sourceFileCount": len(files), "zipEntryCount": len(payload), "sha256": digest(archive), "bytes": len(archive), "linuxNativeExecuted": false}
}
