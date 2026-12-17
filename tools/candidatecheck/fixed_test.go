package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSourceBounds(t *testing.T) {
	owner := string(read("../../" + project + "/src/candidate_limits.fy"))
	for k, n := range map[string]int{"source_files": maxFiles, "source_bytes": maxBytes, "source_set_bytes": maxSet} {
		if !strings.Contains(owner, fmt.Sprintf("pub fn usize %s(){return %d;}", k, n)) {
			t.Fatal(k)
		}
	}
	t.Chdir(t.TempDir())
	test := func(paths []string, valid bool) {
		t.Helper()
		var inputs []M
		for _, p := range paths {
			inputs = append(inputs, id(p))
		}
		for _, f := range []func(){func() { snapshot(paths) }, func() { validateSources(inputs) }} {
			if valid {
				f()
			} else {
				rejects(t, f)
			}
		}
	}
	var pp []string
	for i := range 1025 {
		p := fmt.Sprintf("m%d.fy", i)
		put(p, "module m;")
		pp = append(pp, p)
	}
	test(nil, false)
	test(pp[:646], true)
	test(pp[:1024], true)
	test(pp, false)
	initial := snapshot(pp[:1])
	put(pp[0], "changed")
	rejects(t, func() { validateSources(initial) })
	pp = pp[:128]
	for _, p := range pp {
		put(p, strings.Repeat(" ", 65536))
	}
	p := pp[127]
	check(os.Truncate(p, 65536-127))
	test(pp, true)
	check(os.Truncate(p, 65536-126))
	test(pp, false)
	check(os.Truncate(p, 65537))
	test(pp[127:], false)
}
func TestInvocationLog(t *testing.T) {
	for _, x := range []result{{out: []byte("ok"), elapsed: 2.5}, {}, {err: context.DeadlineExceeded, code: -1}, {out: []byte{0, 255}, diag: []byte("failed\n"), code: -1, err: context.DeadlineExceeded}, {code: 3, out: []byte("part"), diag: []byte("bad")}, {diag: []byte("warning")}, {code: -1, err: os.ErrNotExist}} {
		l := logbook{dir: t.TempDir()}
		args := []string{"image", "flag"}
		f := func() {
			if !bytes.Equal(l.record(x, 5, args), x.out) {
				t.Fatal("stdout")
			}
		}
		failed := x.err != nil || x.code != 0 || len(x.diag) > 0
		if failed {
			rejects(t, f)
		} else {
			f()
		}
		var log []M
		check(json.Unmarshal(read(join(l.dir, "invocations.json")), &log))
		m := log[0]
		if len(log) != 1 || !same(log, l.calls) || m["stdoutSHA256"] != sum(x.out) || number(m, "stdoutBytes") != len(x.out) || m["seconds"] != x.elapsed {
			t.Fatal(log)
		}
		if failed {
			for k, b := range map[string][]byte{"stdout": x.out, "stderr": x.diag} {
				if !bytes.Equal(read(join(l.dir, str(m, k+"Path"))), b) {
					t.Fatal(k)
				}
			}
		} else if len(m) != 6 || !same(m["argv"], args) || number(m, "exit") != 0 || str(m, "stderr") != "" {
			t.Fatal(m)
		}
		if x.err == context.DeadlineExceeded && (number(m, "timeoutSeconds") != 5 || m["timedOut"] != true || m["exit"] != nil) {
			t.Fatal(m)
		}
		if x.err == os.ErrNotExist && (m["error"].(M)["type"] != "FileNotFoundError" || m["exit"] != nil) {
			t.Fatal(m)
		}
	}
	l := logbook{dir: join(t.TempDir(), "missing")}
	defer func() {
		if recover() != context.DeadlineExceeded {
			t.Error("diagnostic masked timeout")
		}
	}()
	l.record(result{err: context.DeadlineExceeded}, 1, nil)
}
func testBuild(t *testing.T) string {
	t.Helper()
	t.Chdir(t.TempDir())
	for _, p := range []string{"tools/candidatecheck/fixed.go", "tools/candidatecheck/probe.go", lock, "driver.fy", "runtime.c", "bootstrap.exe", "seed.exe"} {
		put(p, p)
	}
	put("driver/sources.list", "driver.fy\n")
	put("cli/sources.list", "driver.fy\n")
	for _, p := range []string{"driver/driver.bin", "cli/candidate-packet.bin"} {
		put(p, "FYCPARTS1\npacket")
	}
	for _, d := range []string{"driver/release", "cli/release"} {
		put(join(d, companionName), "authored")
		put(join(d, packName), "runtime")
	}
	image := abs("cli/release/fairyc.exe")
	pe := make([]byte, 200)
	copy(pe, "MZ")
	pe[60] = 64
	copy(pe[64:], "PE")
	binary.LittleEndian.PutUint16(pe[88:], 0x20b)
	binary.LittleEndian.PutUint64(pe[160:], 16<<20)
	write(image, pe)
	row := func(d string) M {
		m := id(abs(join(d, companionName)))
		m["profile"] = "release"
		m["assetPath"] = abs(join(d, packName))
		m["assetSHA256"] = sha(join(d, packName))
		return m
	}
	src := []M{id("driver.fy")}
	builder := abs("bootstrap.exe")
	seed := abs("seed.exe")
	save("driver/receipt.json", M{"schema": driverSchema, "passed": true, "goFrontendInvoked": false, "runtimeGoBuilderRequired": false, "sourceFiles": 1, "sources": src, "runtimeSources": []M{id("runtime.c")}, "tools": M{"bootstrapBuilder": id(builder)}, "images": []M{row("driver/release")}, "packetSHA256": sha("driver/driver.bin")})
	release := row("cli/release")
	release["driverImplementation"] = "authored Fairy"
	release["driverSHA256"] = release["sha256"]
	release["path"] = image
	release["sha256"] = sha(image)
	packet := abs("cli/candidate-packet.bin")
	calls := []M{{"argv": []string{seed, "--c-project-file", abs("cli/sources.list")}, "exit": 0, "stderr": "", "stdoutSHA256": sha(packet), "stdoutBytes": len(read(packet))}, {"argv": link(builder, packet, image, true, true, 16<<20), "exit": 0, "stderr": ""}}
	p := abs("cli/receipt.json")
	save(p, M{"tools": M{"builder": id(builder), "candidate": id(seed), "authoredDriverReceipt": id(abs("driver/receipt.json"))}, "schema": probeSchema, "passed": true, "commandsOnly": false, "compilerOnly": false, "goFrontendInvoked": false, "sources": src, "lockSHA256": sha(lock), "images": []M{release}, "stackReserveBytes": 16 << 20, "candidatePacketSHA256": sha(packet), "buildVersion": M{"text": "version", "template": src[0], "oracle": id(seed)}, "invocations": calls})
	return p
}
func TestCompanion(t *testing.T) {
	b := load(testBuild(t))
	release := selectImage(b, "release")
	m := companion(b, release)
	if m["driver"].(M)["sha256"] == sha("bootstrap.exe") || m["assets"].(M)["sha256"] != release["assetSHA256"] {
		t.Fatal(m)
	}
	for _, p := range []string{"cli/release/" + companionName, "cli/release/" + packName, "driver.fy", "runtime.c", "driver/receipt.json", "driver/driver.bin", "driver/sources.list", "driver/release/" + companionName, "bootstrap.exe"} {
		old := read(p)
		put(p, "changed")
		rejects(t, func() { companion(b, release) })
		write(p, old)
	}
	delete(release, "driverImplementation")
	rejects(t, func() { companion(b, release) })
	delete(b["tools"].(M), "authoredDriverReceipt")
	p := "cli/release/" + companionName
	write(p, read("bootstrap.exe"))
	release["driverSHA256"] = sha(p)
	if companion(b, release)["implementation"] != "historical bootstrap builder" {
		t.Fatal("legacy")
	}
}
func TestFixed(t *testing.T) {
	for mode, schema := range map[string]string{"native-fixed-point": "fairyc.candidate-native-cli-fixed-point/v1", "companion-fixed-point": "fairyc.candidate-companion-fixed-point/v1"} {
		for _, when := range []string{"success", "empty", "before", "after"} {
			t.Run(mode+"/"+when, func(t *testing.T) {
				p := testBuild(t)
				calls := 0
				if when == "before" {
					put(lock, "changed")
				}
				if when == "empty" {
					b := load(p)
					b["sources"] = []M{}
					save(p, b)
				}
				o := options{mode: mode, timeout: 900, compile: 900, out: abs(".cache/test"), receipt: p}
				f := func() {
					fixed(o, func(_ string, _ int, args []string) result {
						calls++
						if calls == 3 && when == "after" {
							put(lock, "changed")
						}
						if args[1] == "--c-project-file" {
							return result{out: read("driver/driver.bin")}
						}
						if args[1] == "--version" {
							return result{out: []byte("version")}
						}
						if args[1] == "--packet-input" {
							write(filepath.Join(args[4], args[6]), read(args[0]))
						} else {
							write(args[6], read("cli/release/fairyc.exe"))
						}
						return result{}
					})
				}
				if when == "success" {
					f()
					r := load(o.file("receipt.json"))
					if r["schema"] != schema || r["passed"] != true || r["packetBytesEqual"] != true || r["optimizedImageBytesEqual"] != true || !same(r["excludedImageBytes"], []int{}) {
						t.Fatal(r)
					}
				} else {
					rejects(t, f)
				}
				n := 0
				if when == "success" || when == "after" {
					n = 3
				}
				if calls != n {
					t.Fatal(calls)
				}
			})
		}
	}
}
func TestCompilerHost(t *testing.T) {
	packet := join(t.TempDir(), "packet")
	put(packet, "bytes")
	for _, o := range []options{{}, {commandsOnly: true}, {compilerOnly: true}} {
		s, _ := o.entry()
		if strings.Contains(s, "network") == (o.commandsOnly || o.compilerOnly) {
			t.Fatal(s)
		}
		for _, n := range []int{0, 16 << 20} {
			expected := []string{"builder", "--packet", packet, "--packet-sha256", sha(packet), "--output", "stage", "--compiler-host", "--release"}
			if n != 0 {
				expected = append(expected, "--stack-reserve-bytes", "16777216")
			}
			if !same(link("builder", packet, "stage", true, true, n), expected) {
				t.Fatal(expected)
			}
		}
	}
}
