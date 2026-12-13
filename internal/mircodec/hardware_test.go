package mircodec_test

import (
	"bytes"
	"os"
	"testing"

	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/mircodec"
)

func TestHardwareArtifact(t *testing.T) {
	src, err := os.ReadFile("../../examples/hardware/src/main.fy")
	if err != nil {
		t.Fatal(err)
	}
	p := verifiedSourceProgram(t, string(src))
	data, err := mircodec.Encode(p, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(mircodec.HardwareMIRVersion)) {
		t.Fatal("missing hardware version")
	}
	if _, err := mircodec.Decode(bytes.Replace(data, []byte(mircodec.HardwareMIRVersion), []byte(mircodec.SIMDMIRVersion), 1), artifactLimit); err == nil {
		t.Fatal("accepted obsolete version")
	}
	decoded, err := mircodec.Decode(data, artifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	seen := false
	for _, fn := range decoded.Functions {
		for _, b := range fn.Blocks {
			for i := range b.Operations {
				op := &b.Operations[i]
				if op.Operator == "atomic::store.release" {
					op.Operator = "atomic::store.acquire"
					if len(mir.Verify(decoded)) == 0 {
						t.Fatal("accepted acquire store")
					}
					op.Operator = "atomic::store.release"
					seen = true
				}
			}
		}
	}
	if !seen {
		t.Fatal("missing store")
	}
}
