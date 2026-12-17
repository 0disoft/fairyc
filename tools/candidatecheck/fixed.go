package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

func companion(build, image M) M {
	dir := filepath.Dir(path(image))
	driver := artifact(join(dir, companionName))
	must(driver["sha256"] == image["driverSHA256"], "driver drift")
	tools := build["tools"].(M)
	if image["driverImplementation"] == nil {
		_, has := tools["authoredDriverReceipt"]
		must(!has && sha(path(tools["builder"].(M))) == driver["sha256"], "missing authored identity")
		return M{"implementation": "historical bootstrap builder", "driver": driver}
	}
	must(image["driverImplementation"] == "authored Fairy", "unknown companion")
	p := verify(tools["authoredDriverReceipt"].(M))
	d := checkedDriver(p)
	checkTools(d["tools"].(M))
	provider := selectImage(d, str(image, "profile"))
	assets := artifact(join(dir, packName))
	must(provider["sha256"] == driver["sha256"] && abs(str(image, "assetPath")) == path(assets) && sha(str(provider, "assetPath")) == provider["assetSHA256"] && provider["assetSHA256"] == assets["sha256"] && assets["sha256"] == image["assetSHA256"], "asset drift")
	list := join(filepath.Dir(p), "sources.list")
	packet := artifact(join(filepath.Dir(p), "driver.bin"))
	must(string(read(list)) == manifest(rows(d["sources"])) && packet["sha256"] == d["packetSHA256"], "companion inputs changed")
	return M{"implementation": "authored Fairy", "driver": driver, "assets": assets, "receipt": artifact(p), "manifest": artifact(list), "packet": packet, "sourceFiles": d["sourceFiles"]}
}

type launcher func(string, int, []string) result

func launch(scratch string, t int, args []string) result {
	return process(".", scratch, t, args)
}
func process(dir, scratch string, t int, args []string) result {
	return processEnv(dir, scratch, t, args, nil, nil)
}
func processEnv(dir, scratch string, t int, args []string, env []string, input []byte) result {
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(t)*time.Second)
	defer cancel()
	c := exec.CommandContext(ctx, args[0], args[1:]...)
	configureGroup(c)
	c.Dir = dir
	c.Env = env
	c.Stdin = bytes.NewReader(input)
	if scratch != "" {
		c.Env = append(os.Environ(), "TEMP="+scratch, "TMP="+scratch)
	}
	if runtime.GOOS == "windows" {
		c.Cancel = func() error {
			kill, done := context.WithTimeout(context.Background(), 15*time.Second)
			defer done()
			if exec.CommandContext(kill, "taskkill", "/PID", strconv.Itoa(c.Process.Pid), "/T", "/F").Run() == nil {
				return nil
			}
			return c.Process.Kill()
		}
	}
	c.WaitDelay = time.Second * 16
	var b, d bytes.Buffer
	c.Stdout = &b
	c.Stderr = &d
	start := time.Now()
	e := c.Run()
	if ctx.Err() != nil {
		e = ctx.Err()
	}
	return result{b.Bytes(), d.Bytes(), c.ProcessState.ExitCode(), time.Since(start).Seconds(), e}
}
func init() {
	for _, k := range []string{"companion-fixed-point", "native-fixed-point"} {
		actions[k] = func(o options) { fixed(o, launch) }
	}
}
func fixed(o options, invoke launcher) {
	driverOnly := o.mode == "companion-fixed-point"
	must(o.timeout >= 1 && o.timeout <= 1800 && o.compile >= 1 && o.compile <= 1800, "timeouts")
	receipt := artifact(o.receipt)
	build := load(o.receipt)
	src := rows(build["sources"])
	must(build["schema"] == probeSchema && build["passed"] == true && build["goFrontendInvoked"] == false && build["commandsOnly"] == false && build["compilerOnly"] == false, "probe scope")
	checkInputs := func() { must(sha(lock) == build["lockSHA256"], "compiler project lock changed"); validateSources(src) }
	checkInputs()
	release := selectImage(build, "release")
	compiler := path(release)
	stage1 := artifact(compiler)
	comp := companion(build, release)
	scratch := ""
	calls := []M{}
	run := func(t int, args ...string) []byte {
		x := invoke(scratch, t, args)
		calls = append(calls, M{"argv": args, "exit": x.code, "timedOut": x.err == context.DeadlineExceeded, "seconds": x.elapsed, "stdoutBytes": len(x.out), "stdoutSHA256": sum(x.out), "stderr": string(x.diag)})
		var log any = calls
		if !driverOnly {
			log = M{"passed": false, "adoptedBuild": receipt, "invocations": calls}
		}
		save(o.file("progress.json"), log)
		return x.clean()
	}
	r := M{"passed": true, "packetBytesEqual": true, "optimizedImageBytesEqual": true, "excludedImageBytes": []int{}, "companion": comp, "goFrontendInvoked": false, "productTimeoutChanged": false, "pushed": false}
	if driverOnly {
		must(comp["implementation"] == "authored Fairy", "requires authored companion")
		verifier, helper := artifact("tools/candidatecheck/fixed.go"), artifact("tools/candidatecheck/probe.go")
		fresh(o.out)
		scratch = o.file("scratch")
		mkdir(scratch)
		packet := o.file("driver.bin")
		write(packet, run(300, compiler, "--c-project-file", path(comp["manifest"].(M))))
		must(bytes.Equal(read(packet), read(path(comp["packet"].(M)))), "driver packet mismatch")
		current := path(comp["driver"].(M))
		generations := []M{artifact(current)}
		for _, n := range []string{"generation2", "generation3"} {
			home := o.file(n)
			mkdir(home)
			image := join(home, companionName)
			run(300, current, "--packet-input", packet, "--output-root", home, "--output", companionName, "--release", "--compile-timeout", "1m")
			must(bytes.Equal(read(image), read(current)), "driver images differ")
			assets := comp["assets"].(M)
			dst := join(home, packName)
			write(dst, read(path(assets)))
			must(sha(dst) == assets["sha256"], "asset drift")
			generations = append(generations, artifact(image))
			current = image
		}
		check(os.Remove(scratch))
		exact(verifier)
		exact(helper)
		for k, v := range (M{"schema": "fairyc.candidate-companion-fixed-point/v1", "buildReceipt": receipt, "compiler": stage1, "originalPacket": comp["packet"], "renewedPacket": artifact(packet), "generations": generations, "verifier": verifier, "helper": helper, "scratchDirectoryRemoved": true, "bootstrapBuilderInvoked": false, "linuxExecuted": false, "targetMaturityChanged": false, "scope": "Authored frontend reproduces companion packet and companions compile two successive release images.", "limitations": []string{"Companion accepts a C packet.", "Windows MSVC only."}}) {
			r[k] = v
		}
	} else {
		must(build["frontendReuse"] == nil, "reused frontend")
		version := build["buildVersion"].(M)
		verify(version["template"].(M))
		verify(version["oracle"].(M))
		base := filepath.Dir(abs(o.receipt))
		list := join(base, "sources.list")
		must(string(read(list)) == manifest(src), "manifest mismatch")
		packet := join(base, "candidate-packet.bin")
		must(sha(packet) == build["candidatePacketSHA256"], "packet drift")
		tools := build["tools"].(M)
		checkTools(tools)
		events := rows(build["invocations"])
		emission(events[0], path(tools["candidate"].(M)), list, packet)
		builder := artifact(path(tools["builder"].(M)))
		reserve := number(build, "stackReserveBytes")
		var original M
		for _, m := range events {
			if same(m["argv"], link(path(builder), packet, compiler, true, true, reserve)) {
				passed(m)
				original = m
				break
			}
		}
		must(original != nil && (reserve == 0 || stack(compiler) == reserve), "release build argv or stack")
		fresh(o.out)
		next := o.file("stage2-input.bin")
		image := o.file("stage2.exe")
		write(next, run(o.timeout, compiler, "--c-project-file", list))
		must(bytes.Equal(read(packet), read(next)), "stage packet mismatch")
		run(o.compile, link(path(builder), next, image, true, true, reserve)...)
		must(bytes.Equal(read(image), read(compiler)) && stack(compiler) == stack(image) && (reserve == 0 || stack(image) == reserve), "stage image or stack mismatch")
		copied := M{}
		for _, k := range []string{"driver", "assets"} {
			if m, ok := comp[k].(M); ok {
				dst := o.file(filepath.Base(path(m)))
				write(dst, read(path(m)))
				copied[k] = artifact(dst)
				must(sha(dst) == m["sha256"], "copy mismatch")
			}
		}
		must(string(run(30, image, "--version")) == version["text"], "version drift")
		verify(version["template"].(M))
		verify(version["oracle"].(M))
		exact(builder)
		must(sha(packet) == build["candidatePacketSHA256"], "packet drift")
		for k, v := range (M{"schema": "fairyc.candidate-native-cli-fixed-point/v1", "scope": "Consecutive full file_cli C-part generations; exact complete packet and optimized PE bytes", "adoptedStage1Build": receipt, "sourceInputs": src, "sourceFiles": len(src), "frozenBuildVersion": version, "originalFrontend": events[0], "originalReleaseBuild": original, "packets": []M{artifact(packet), artifact(next)}, "stage1": stage1, "stage2": artifact(image), "builder": builder, "stage2Companion": copied, "stackReserveBytes": stack(image), "limitations": []string{"Windows file_cli only, excludes stdin lexer.", "Companion fixed point requires a separate check."}}) {
			r[k] = v
		}
	}
	exact(receipt)
	exact(stage1)
	checkInputs()
	must(same(companion(build, release), comp), "companion drift")
	r["invocations"] = calls
	save(o.file("receipt.json"), r)
	fmt.Println("Verified", o.mode)
}
