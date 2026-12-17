package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"runtime"
	"strings"
)

const template = project + "/src/public_cli_data.fy"

var function = regexp.MustCompile(`pub fn ref str version\(\)\{return "(?:[^"\\]|\\.)*";\}`)

func stamp(src, text string) string {
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	keys := []string{"compiler", "sdk", "language", "runtime", "revision", "modified"}
	if len(lines) == 9 {
		keys = []string{"product", "compiler", "sdk", "language", "default console", "runtime", "revision", "modified"}
	}
	must(strings.HasSuffix(text, "\n") && !strings.Contains(text, "\r") && len(lines) == len(keys)+1 && lines[0] == "Fairy C Stage 0", "invalid version report")
	for i, k := range keys {
		v, ok := strings.CutPrefix(lines[i+1], k+": ")
		must(ok && v != "" && (k != "modified" || v == "true" || v == "false" || v == "unknown"), "invalid version field ", k)
	}
	must(len(function.FindAllString(src, -1)) == 1, "expected one version function")
	b, e := json.Marshal(text)
	check(e)
	return function.ReplaceAllStringFunc(src, func(string) string { return "pub fn ref str version(){return " + string(b) + ";}" })
}
func state(root string) [3]string {
	git := func(args ...string) string {
		return string(execute(root, 30, nil, append([]string{"git", "--no-optional-locks"}, args...)...).want(0))
	}
	return [3]string{git("rev-parse", "HEAD"), git("status", "--porcelain", "--untracked-files=normal"), git("for-each-ref", "--format=%(refname) %(objectname)", "refs/tags")}
}
func generate(dir string) (string, M) {
	before := state(".")
	run(".", 120, "go", "run", "-mod=readonly", "./tools/candidate/fairyc-candidate-cli-embed", "--check", project+"/src")
	oracle := join(dir, "source-version")
	if runtime.GOOS == "windows" {
		oracle += ".exe"
	}
	run(".", 180, "go", "build", "-buildvcs=true", "-o", oracle, "./cmd/fairyc")
	text := string(run(dir, 30, oracle, "--version"))
	p := join(dir, "public_cli_data.fy")
	put(p, stamp(string(read(template)), text))
	must(before == state("."), "source build identity changed")
	return p, M{"text": text, "metadataOnlyGoInvoked": true, "goFrontendInvoked": false, "oracle": id(oracle), "template": id(template), "generated": id(rel(p))}
}
func init() {
	actions["version"] = func(o options) {
		must(strings.HasPrefix(rel(o.out), ".cache/"), "use ignored cache output")
		mkdir(o.out)
		_, m := generate(o.out)
		check(json.NewEncoder(os.Stdout).Encode(m))
	}
	actions["verify-version"] = func(o options) {
		fresh(o.out)
		src, m := generate(o.out)
		entry := o.file("main.fy")
		put(entry, "module main;\nimport public_cli_data as data;\nimport std::io as io;\n@effects(console) fn i32 main(){return if(io::write(data::version()).is_ok){0}else{4};}\n")
		paths := closure(entry, src, sdk)
		var sources, images []M
		for _, p := range paths {
			sources = append(sources, id(p))
		}
		manifest := o.file("sources.list")
		put(manifest, strings.Join(paths, "\n")+"\n")
		packet := o.file("version.bin")
		b := run(".", 120, abs(o.candidate), "--c-project-file", manifest)
		must(strings.HasPrefix(string(b), "FYCPARTS1\n"), "invalid packet")
		write(packet, b)
		outside := o.file("unrelated-workspace")
		put(join(outside, "fairy.toml"), "deliberately invalid workspace")
		for _, profile := range []string{"development", "release"} {
			image := o.file(profile + ".exe")
			args := []string{abs(o.builder), "--packet", packet, "--packet-sha256", sha(packet), "--output", image}
			if profile == "release" {
				args = append(args, "--release")
			}
			run(".", 180, args...)
			for _, dir := range []string{".", outside} {
				must(string(run(dir, 30, image)) == m["text"], "version mismatch")
			}
			row := id(image)
			row["profile"] = profile
			images = append(images, row)
		}
		save(o.file("receipt.json"), M{"passed": true, "scope": "generated version module through real candidate C emission and native linking", "buildVersion": m, "images": images, "sources": sources, "tools": M{"candidate": id(abs(o.candidate)), "builder": id(abs(o.builder))}})
		fmt.Print(m["text"])
	}
}
