package cli

import (
	"crypto/sha256"
	"fmt"
	"github.com/0disoft/fairyc/internal/linuxbuild"
	"github.com/0disoft/fairyc/internal/nativeinput"
	"io"
	"os"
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

func inspectInputs(root string, out, stderr io.Writer) int {
	p, err := linuxbuild.Load(root)
	if err != nil {
		return buildFailure(stderr, err)
	}
	sum, err := pinInputs(root, p)
	if err != nil {
		return buildFailure(stderr, err)
	}
	if _, err = fmt.Fprintln(out, sum); err != nil {
		return outputError(stderr)
	}
	return ExitSuccess
}
