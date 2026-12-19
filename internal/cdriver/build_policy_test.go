package cdriver

import (
	"github.com/0disoft/fairyc/internal/target"
	"strings"
	"testing"
)

func TestStableBuildPolicy(t *testing.T) {
	for _, tc := range []struct {
		id   target.ID
		cc   string
		want bool
	}{
		{target.X8664LinuxGNU, "", true}, {target.X8664LinuxGNU, "gcc", true}, {target.X8664LinuxGNU, "clang", false}, {target.X8664LinuxGNU, "other", false},
		{target.X8664WindowsMSVC, "", true}, {target.X8664WindowsMSVC, "msvc", true}, {target.X8664WindowsMSVC, "gcc", false}, {target.AArch64LinuxGNU, "gcc", false}, {target.RISCV64LinuxGNU, "gcc", false}, {target.RISCV64NoneELF, "", false}, {"unknown", "gcc", false},
	} {
		p := StableBuildPolicy(tc.id, tc.cc)
		if !p.SourceLock || p.NativeLock != tc.want || p.FinalImageCache != (tc.want && tc.id == target.X8664LinuxGNU) || p.ReviewEvidence != tc.want || (p.Reason == "") != tc.want || (p.Suggestion == "") != tc.want {
			t.Errorf("%+v: %+v", tc, p)
		}
	}
}

func TestNativeLockHint(t *testing.T) {
	unsupported := StableBuildPolicy(target.X8664WindowsMSVC, "gcc")
	for _, state := range []string{"missing", "stale", "invalid", "matched"} {
		hint := unsupported.NativeLockHint(state)
		if !strings.Contains(hint, "fairyc check --locked") || strings.Contains(hint, "--native") || strings.Contains(hint, "run fairyc lock") != (state != "matched") {
			t.Fatalf("%s: %s", state, hint)
		}
	}
	if hint := StableBuildPolicy(target.X8664LinuxGNU, "gcc").NativeLockHint("matched"); hint != "" {
		t.Fatal(hint)
	}
}
