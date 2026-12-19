package cdriver

import (
	"github.com/0disoft/fairyc/internal/target"
	"testing"
)

func TestStableBuildPolicy(t *testing.T) {
	for _, tc := range []struct {
		id   target.ID
		cc   string
		want bool
	}{
		{target.X8664LinuxGNU, "", true}, {target.X8664LinuxGNU, "gcc", true}, {target.X8664LinuxGNU, "clang", false}, {target.X8664LinuxGNU, "other", false},
		{target.X8664WindowsMSVC, "", false}, {target.X8664WindowsMSVC, "gcc", false}, {target.AArch64LinuxGNU, "gcc", false}, {target.RISCV64LinuxGNU, "gcc", false}, {target.RISCV64NoneELF, "", false}, {"unknown", "gcc", false},
	} {
		p := StableBuildPolicy(tc.id, tc.cc)
		if !p.SourceLock || p.NativeLock != tc.want || p.FinalImageCache != tc.want || p.ReviewEvidence != tc.want || (p.Reason == "") != tc.want || (p.Suggestion == "") != tc.want {
			t.Errorf("%+v: %+v", tc, p)
		}
	}
}
