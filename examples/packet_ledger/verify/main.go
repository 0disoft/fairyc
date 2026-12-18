// Command verify checks the packet ledger in both profiles against an independent decoder.
package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

func expected(b []byte) int {
	if len(b) > 261 {
		return -2
	}
	if len(b) < 5 || string(b[:3]) != "FB\x01" {
		return -1
	}
	if b[3] > 64 || len(b) != 5+4*int(b[3]) {
		return -2
	}
	if checksum(b[:len(b)-1]) != b[len(b)-1] {
		return -3
	}
	total := 0
	last := byte(0)
	for i := 4; i < len(b)-1; i += 4 {
		if b[i] <= last {
			return -4
		}
		last = b[i]
		if b[i+1] == 0 {
			return -5
		}
		total += int(b[i+1]) * int(binary.LittleEndian.Uint16(b[i+2:]))
	}
	return total
}
func check(exe string, input, split []byte, want int) error {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second+time.Duration(len(split))*25*time.Millisecond)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	var out, diag bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &diag
	if split == nil {
		cmd.Stdin = bytes.NewReader(input)
		if err := cmd.Run(); err != nil {
			return err
		}
	} else {
		pipe, err := cmd.StdinPipe()
		if err != nil {
			return err
		}
		if err = cmd.Start(); err != nil {
			return err
		}
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		for _, n := range split {
			if _, err = pipe.Write(input[:n]); err != nil {
				cancel()
				<-done
				return err
			}
			input = input[n:]
			select {
			case err = <-done:
				return fmt.Errorf("exited before EOF: %v", err)
			case <-time.After(25 * time.Millisecond):
			}
		}
		if err = pipe.Close(); err != nil {
			cancel()
			<-done
			return err
		}
		if err = <-done; err != nil {
			return err
		}
	}
	if strings.ReplaceAll(out.String(), "\r\n", "\n") != strconv.Itoa(want)+"\n" || diag.Len() != 0 {
		return fmt.Errorf("want %d, stdout=%q stderr=%q", want, out.String(), diag.String())
	}
	return nil
}
func main() {
	compiler := flag.String("fairyc", "fairyc", "compiler path")
	project := flag.String("project", ".", "working copy of the packet ledger project")
	full := flag.Bool("full", false, "check 1024 inputs per profile")
	flag.Parse()
	if err := os.Chdir(*project); err != nil {
		panic(err)
	}
	inputs := corpus(*full)
	exe := filepath.Join("build", "packet-ledger")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	for _, profile := range []string{"development", "release"} {
		args := []string{"build", "--locked"}
		if profile == "release" {
			args = append(args, "--release")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 120*time.Second)
		if runtime.GOOS == "windows" {
			check, err := exec.CommandContext(ctx, *compiler, "check", "--locked").CombinedOutput()
			if err != nil || !bytes.HasSuffix(check, []byte("lock verified\n")) {
				cancel()
				panic(fmt.Sprintf("source lock: %v %s", err, check))
			}
			msg, err := exec.CommandContext(ctx, *compiler, args...).CombinedOutput()
			if exit, ok := err.(*exec.ExitError); !ok || exit.ExitCode() != 7 || !bytes.Contains(msg, []byte("missing supported native lock for x86_64-windows-msvc/")) {
				cancel()
				panic(fmt.Sprintf("MSVC locked build: %v %s", err, msg))
			}
			args = append([]string{"build"}, args[2:]...)
		}
		cmd := exec.CommandContext(ctx, *compiler, args...)
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		err := cmd.Run()
		cancel()
		if err != nil {
			panic(err)
		}
		for count, want := range map[int]int{5: 516, 2: -1, 3: -2, 4: -2} {
			if e := check(exe, []byte("FB\x01\x01\x01\x02\x02\x01\x90"), []byte{1, 2, 3, 2, 1}[:count], want); e != nil {
				panic(fmt.Sprintf("%s fragmented input %d: %v", profile, count, e))
			}
		}
		fmt.Printf("%s: complete fragmented stdin and three early EOF cases passed\n", profile)
		rejected := 0
		for _, v := range inputs {
			want := expected(v.data)
			if want < 0 {
				rejected++
			}
			if e := check(exe, v.data, nil, want); e != nil {
				panic(fmt.Sprintf("%s %s/%d (seed %d): %v; input=%x", profile, v.name, v.index, seed, e, v.data))
			}
		}
		fmt.Printf("%s: %d inputs matched (%d rejected, %d accepted)\n", profile, len(inputs), rejected, len(inputs)-rejected)
	}
}
