package main

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

func init() {
	actions["bootstrap"] = bootstrap
	actions["bootstrap-lexer"] = func(o options) { lexer(o) }
}
func number(m M, k string) int {
	v := m[k].(float64)
	must(float64(int(v)) == v, "invalid integer ", k)
	return int(v)
}
func binaryData(s string) []byte {
	must(!strings.ContainsAny(s, "\r\n"), "invalid base64")
	b, e := base64.StdEncoding.Strict().DecodeString(s)
	check(e)
	return b
}
func frames(req, oracle M) (stream, want []byte) {
	must(req["schema"] == "fairyc.candidate-lexer-reference-request/v1" && oracle["schema"] == "fairyc.candidate-lexer-reference/v1", "lexer schema")
	cases, expected := rows(req["cases"]), rows(oracle["cases"])
	must(len(cases) > 0 && len(cases) <= 2048 && len(cases) == len(expected), "lexer case count")
	for i, c := range cases {
		must(str(c, "name") == expected[i]["name"], "case order")
		data := binaryData(str(c, "source"))
		must(len(data) <= 32768, "source length")
		var mode byte
		if c["previous"].(bool) {
			mode = 1
		}
		limits, ok := c["limits"]
		if ok {
			mode += 2
		}
		stream = binary.LittleEndian.AppendUint16(append(stream, mode), uint16(len(data)))
		if ok {
			for _, k := range []string{"MaxBytes", "MaxTokens", "MaxDiagnostics", "MaxWorkUnits"} {
				v := number(limits.(M), k)
				must(v >= 0 && v <= 0xffffffff, k)
				stream = binary.LittleEndian.AppendUint32(stream, uint32(v))
			}
		}
		stream = append(stream, data...)
		want = append(want, binaryData(str(expected[i], "stdout"))...)
	}
	must(len(want) <= 16<<20, "token bound")
	return
}
func lexer(o options) M {
	fixture, ref := id(abs(o.fixtures)), id(abs(o.reference))
	mkdir(o.out)
	report := o.file("go-reference.json")
	must(len(run(".", 60, path(ref), path(fixture), report)) == 0, "oracle stdout")
	req := load(path(fixture))
	stream, want := frames(req, load(report))
	count := len(rows(req["cases"]))
	var observations []M
	for _, p := range [][2]string{{"input-seed", o.seed}, {"stage1", abs(o.stage1)}, {"stage2", o.stage2}} {
		if p[1] == "" {
			continue
		}
		image := id(abs(p[1]))
		start := time.Now()
		got := execute(".", 60, stream, path(image)).clean()
		if !bytes.Equal(want, got) {
			i := 0
			for i < min(len(want), len(got)) && want[i] == got[i] {
				i++
			}
			panic(fmt.Sprintf("%s token mismatch at byte %d", p[0], i))
		}
		var failures []M
		for i, b := range [][]byte{{4}, {0}, {0, 0}, {0, 1, 0}, {2, 0, 0}, {2, 0, 0, 1}, {0, 1, 128}} {
			code := 8
			if i == 6 {
				code = 4
			}
			r := execute(".", 10, b, path(image))
			must(len(r.want(code)) == 0 && len(r.diag) == 0, "malformed frame ", i)
			failures = append(failures, M{"case": i, "exit": code})
		}
		verify(image)
		observations = append(observations, M{"stage": p[0], "imageSHA256": image["sha256"], "seconds": time.Since(start).Seconds(), "cases": count, "stdoutBytes": len(got), "stdoutSHA256": sum(got), "malformedFrames": failures})
	}
	verify(fixture)
	verify(ref)
	r := M{"schema": "fairyc.candidate-bootstrap-lexer-differential/v1", "passed": true, "fixturesSHA256": fixture["sha256"], "referenceImageSHA256": ref["sha256"], "referenceReportSHA256": sha(report), "inputSHA256": sum(stream), "inputBytes": len(stream), "cases": count, "oracle": "Current Go lexer canonical tokens, cooked bytes, diagnostics and spans", "observations": observations, "scope": "Lexer and private framing only; parser, typing and executable behavior require separate differential evidence"}
	save(o.file("receipt.json"), r)
	return r
}
func stack(p string) int {
	b := read(p)
	must(len(b) >= 64 && string(b[:2]) == "MZ", "missing PE")
	i := int(binary.LittleEndian.Uint32(b[60:]))
	must(len(b) >= i+104 && string(b[i:i+4]) == "PE\x00\x00" && binary.LittleEndian.Uint16(b[i+24:]) == 0x20b, "expected PE32+")
	return int(binary.LittleEndian.Uint64(b[i+96:]))
}
func link(builder, packet, image string, host, release bool, reserve int) []string {
	args := []string{builder, "--packet", packet, "--packet-sha256", sha(packet), "--output", image}
	if host {
		args = append(args, "--compiler-host")
	}
	if release {
		args = append(args, "--release")
	}
	if reserve > 0 {
		args = append(args, "--stack-reserve-bytes", strconv.Itoa(reserve))
	}
	return args
}
func exact(m M) string { p := path(m); must(same(m, artifact(p)), "artifact drift ", p); return p }
func passed(m M)       { must(number(m, "exit") == 0 && str(m, "stderr") == "", "unsuccessful invocation") }
func bootstrap(o options) {
	must(o.timeout >= 1 && o.timeout <= 900, "frontend timeout")
	o.stack = max(0, o.stack)
	seed := artifact(o.seed)
	must(strings.HasPrefix(rel(o.out), ".cache/"), "expected repository cache")
	mkdir(o.out)
	version, meta := generate(o.out)
	paths := closure("", version, project+"/src", sdk)
	must(len(paths) > 0 && len(paths) <= 512, "bootstrap source count")
	var inputs []M
	var inventory strings.Builder
	total := len(paths) - 1
	for _, p := range paths {
		b := read(p)
		total += len(b)
		must(len(b) <= 65536 && total <= 4194304, "bootstrap source limit")
		inputs = append(inputs, id(p))
		inventory.WriteString(p + " " + sum(b) + "\n")
	}
	hash := sum([]byte(inventory.String()))
	manifest := o.file("self-source.manifest")
	put(manifest, strings.Join(paths, "\n")+"\n")
	policy := M{"identity": "fairyc.private-project-image-repro/v1", "compilerFlags": []string{"/Brepro"}, "linkerFlags": []string{"/INCREMENTAL:NO", "/Brepro"}, "comparison": "Exact full PE image bytes", "excludedBytes": []int{}}
	const prefix = "fairyc.candidate-two-stage-bootstrap/"
	var r M
	var stages, packets [2]string
	if o.prior != "" {
		r = load(o.prior)
		v2 := r["schema"] == prefix+"v2"
		must((v2 || r["schema"] == prefix+"v1") && r["passed"] == true && r["sourceInventorySHA256"] == hash && same(r["artifactPolicy"], policy) && number(r, "sourceFiles") == len(paths) && number(r, "frontendTimeoutSeconds") == o.timeout, "reuse policy")
		if _, ok := r["stackReserveBytes"]; ok {
			must(number(r, "stackReserveBytes") == o.stack, "stack policy")
		} else {
			must(o.stack == 0, "stack")
		}
		if v, ok := r["seedLexerCompared"]; ok {
			must(v == !o.emitterOnly, "seed scope")
		} else {
			must(!o.emitterOnly, "missing seed scope")
		}
		builds := rows(r["builds"])
		must(len(builds) == 2, "build count")
		for i, m := range builds {
			passed(m)
			stages[i] = exact(r[fmt.Sprintf("stage%d", i+1)].(M))
		}
		quick := func(m M) { passed(m); must(m["seconds"].(float64) < float64(o.timeout), "previous timeout") }
		if v2 {
			fs, ps := rows(r["frontends"]), rows(r["packets"])
			must(same(seed, r["seed"]) && len(fs) == 2 && len(ps) == 2, "reuse seed")
			for i, f := range fs {
				must(number(f, "stage") == i+1, "stage order")
				quick(f)
				packets[i] = exact(ps[i])
			}
		} else {
			quick(r["stage1Replay"].(M))
			for i, b := range builds {
				packets[i] = b["argv"].([]any)[1].(string)
			}
			must(sha(builds[0]["argv"].([]any)[2].(string)) == r["runtimeSHA256"], "runtime changed")
		}
		r["reusedReceiptSHA256"] = sha(o.prior)
	} else {
		builder := artifact(o.builder)
		compiler := path(seed)
		fronts, builds, images := []M{}, []M{}, []M{}
		progress := func(phase string, stage int) {
			save(o.file("progress.json"), M{"passed": false, "phase": phase, "stage": stage, "sourceInventorySHA256": hash, "sourceInputs": inputs, "frontends": fronts, "builds": builds, "images": images})
		}
		for i := range stages {
			stage := i + 1
			args := []string{compiler, "--c-project-file", manifest}
			x := execute(".", o.timeout, nil, args...)
			fronts = append(fronts, M{"stage": stage, "argv": args, "seconds": x.elapsed, "exit": x.code, "stdoutBytes": len(x.out), "stderr": string(x.diag)})
			progress("frontend", stage)
			b := x.clean()
			must(len(b) > 0 && len(b) <= 96<<20, "packet bound")
			packets[i] = o.file(fmt.Sprintf("stage%d-input.bin", stage))
			write(packets[i], b)
			if i > 0 {
				must(bytes.Equal(b, read(packets[0])), "packet mismatch")
			}
			stages[i] = o.file(fmt.Sprintf("stage%d.exe", stage))
			args = link(path(builder), packets[i], stages[i], false, true, o.stack)
			x = execute(".", 600, nil, args...)
			builds = append(builds, M{"stage": stage, "argv": args, "seconds": x.elapsed, "exit": x.code, "stdout": string(x.out), "stderr": string(x.diag)})
			if _, e := os.Stat(stages[i]); x.code == 0 && e == nil {
				images = append(images, artifact(stages[i]))
			}
			progress("build", stage)
			x.clean()
			compiler = stages[i]
		}
		exact(builder)
		r = M{"schema": prefix + "v2", "passed": true, "artifactPolicy": policy, "sourceInventorySHA256": hash, "sourceFiles": len(paths), "frontendTimeoutSeconds": o.timeout, "seed": seed, "builder": builder, "frontends": fronts, "builds": builds, "packets": []M{artifact(packets[0]), artifact(packets[1])}, "seedPacketSHA256": sha(packets[0]), "packetSHA256": sha(packets[1]), "stage1": images[0], "stage2": images[1]}
	}
	must(sha(packets[0]) == r["seedPacketSHA256"] && sha(packets[1]) == r["packetSHA256"] && bytes.Equal(read(packets[0]), read(packets[1])) && bytes.Equal(read(stages[0]), read(stages[1])), "generation mismatch")
	stacks := []int{stack(stages[0]), stack(stages[1])}
	must(o.stack == 0 || stacks[0] == o.stack && stacks[1] == o.stack, "stack mismatch")
	proof := o
	proof.out = o.file("lexer")
	proof.fixtures = "spec/fixtures/lexer/candidate-bootstrap-v1.json"
	proof.stage1, proof.stage2 = stages[0], stages[1]
	r["seedProtocolScope"] = "C-project emitter and lexer stdin"
	if o.emitterOnly {
		proof.seed = ""
		r["seedProtocolScope"] = "C-project emitter only"
	}
	r["lexerDifferential"] = lexer(proof)
	must(same(paths, closure("", version, project+"/src", sdk)), "closure drift")
	for _, m := range inputs {
		verify(m)
	}
	verify(meta["oracle"].(M))
	verify(meta["template"].(M))
	for _, p := range stages {
		must(string(run(o.out, 30, p, "--version")) == meta["text"], "compiler version drift")
	}
	exact(seed)
	for k, v := range (M{"scope": "Consecutive C-part generations from the recorded input seed; image equality compares Stage1 and Stage2", "buildVersion": meta, "seedImageSHA256": seed["sha256"], "seedLexerCompared": !o.emitterOnly, "manifestSHA256": sha(manifest), "sourceInputs": inputs, "stackReserveBytes": o.stack, "imageStackReserveBytes": stacks, "productTimeoutChanged": false, "promotionGateReady": false, "deferred": []string{"Full frontend differential", "Linux", "Current-commit hosted CI"}, "pushed": false}) {
		r[k] = v
	}
	save(o.file("receipt.json"), r)
}
