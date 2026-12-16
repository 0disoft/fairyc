package cli

import (
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/target"
	"io"
	"os"
	"os/exec"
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

func inspectInputs(root string, tools bool, out, stderr io.Writer) int {
	p, err := linuxbuild.Load(root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	sum, err := inputIdentity(root, p, tools, target.X8664LinuxGNU)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if _, err = fmt.Fprintln(out, sum); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
