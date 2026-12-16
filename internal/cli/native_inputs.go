package cli

import (
	"context"
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
)

func pinInputs(root string, p *linuxbuild.Project) (string, error) {
	if p == nil {
		return "", fmt.Errorf("expected fairy.linux.json")
	}
	r, err := os.OpenRoot(root)
	if err != nil {
		return "", err
	}
	defer r.Close()
	c, err := nativeinput.LoadClosure(r, nativeinput.LoadOptions{})
	if err != nil {
		return "", err
	}
	h := sha256.New()
	for _, f := range append(append(p.Files(), c.Manifest), c.Files...) {
		fmt.Fprintf(h, "%q %s\n", f.Name, f.SHA256())
	}
	p.Verified = c
	return fmt.Sprintf("%x", h.Sum(nil)), nil
}

func inputIdentity(root string, p *linuxbuild.Project, tools bool, id target.ID) (string, error) {
	sum, err := pinInputs(root, p)
	if err != nil || !tools {
		return sum, err
	}
	if id != target.X8664LinuxGNU {
		return "", fmt.Errorf("toolchain pin requires x86_64-linux-gnu")
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintln(h, id, sum)
	for _, tool := range []string{exe, "clang", "ld"} {
		path, e := exec.LookPath(tool)
		if e != nil {
			return "", e
		}
		digest, e := trainingHash(path)
		if e != nil {
			return "", e
		}
		fmt.Fprintln(h, digest)
	}
	return fmt.Sprintf("tools-v1:%x", h.Sum(nil)), nil
}

func inspectInputs(ctx context.Context, root string, tools bool, id target.ID, out, stderr io.Writer) int {
	p, err := linuxbuild.Load(root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	var sum string
	if id != "" {
		sum, err = targetIdentity(ctx, root, p, id)
	} else {
		sum, err = inputIdentity(root, p, tools, target.X8664LinuxGNU)
	}
	if err != nil {
		return buildFailure(stderr, err)
	}
	if _, err = fmt.Fprintln(out, sum); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}

func targetIdentity(ctx context.Context, root string, p *linuxbuild.Project, id target.ID) (string, error) {
	profile, ok := target.LinuxProfile(id)
	if !ok {
		return "", fmt.Errorf("expected a Linux LLVM target")
	}
	sum, err := pinInputs(root, p)
	if err != nil {
		return "", err
	}
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintln(h, id, profile.ABI, profile.Static, sum)
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	query := func(arg string) (string, error) {
		out, e := exec.CommandContext(ctx, profile.Driver, arg).Output()
		return strings.TrimSpace(string(out)), e
	}
	linker, e := query("-print-prog-name=ld")
	if e != nil {
		return "", e
	}
	for _, name := range []string{exe, "clang", profile.Driver, linker} {
		path, e := exec.LookPath(name)
		if e != nil {
			return "", e
		}
		digest, e := trainingHash(path)
		if e != nil {
			return "", e
		}
		fmt.Fprintln(h, path, digest)
	}
	options := []string{"--version", "-print-search-dirs"}
	if profile.Static {
		options = append(options, "-print-sysroot")
	} else {
		options = append(options, "-print-resource-dir")
	}
	for _, opt := range options {
		value, e := query(opt)
		if e != nil {
			return "", e
		}
		fmt.Fprintf(h, "%q %q\n", opt, value)
	}
	for _, lib := range p.Libraries {
		suffixes := []string{".so", ".a"}
		if profile.Static {
			suffixes = suffixes[1:]
		}
		found := false
		for _, suffix := range suffixes {
			name := "lib" + lib + suffix
			path, e := query("-print-file-name=" + name)
			if e != nil {
				return "", e
			}
			if path == name {
				continue
			}
			hash, e := trainingHash(path)
			if e != nil {
				return "", e
			}
			fmt.Fprintln(h, path, hash)
			found = true
		}
		if !found {
			return "", fmt.Errorf("cannot resolve library %s", lib)
		}
	}
	return fmt.Sprintf("tools-v2:%x", h.Sum(nil)), nil
}
