// Command fairyc-release-target supplies the source checkout's native policy to local packers.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"runtime"

	"github.com/0disoft/fairyc/internal/target"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	host := target.Host{OS: runtime.GOOS, Arch: runtime.GOARCH}
	var support target.NativeSupport
	var found bool
	switch len(args) {
	case 0:
		support, found = target.DefaultNativeSupport(host)
		if !found {
			return fmt.Errorf("no default release target for %s/%s", host.OS, host.Arch)
		}
	case 1:
		support, found = target.LookupNativeSupport(target.ID(args[0]))
		if !found || !support.CanBuildFrom(host) {
			return fmt.Errorf("release target %q cannot be built on %s/%s", args[0], host.OS, host.Arch)
		}
	default:
		return fmt.Errorf("usage: fairyc-release-target [target-id]")
	}
	return json.NewEncoder(os.Stdout).Encode(struct {
		target.NativeSupport
		target.NativeCapabilities
		BuildHost target.Host `json:"buildHost"`
	}{support, support.Capabilities(host), host})
}
