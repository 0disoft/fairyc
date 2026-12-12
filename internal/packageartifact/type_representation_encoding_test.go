package packageartifact

import (
	"crypto/sha256"
	"fmt"
	"testing"

	"github.com/0disoft/fairyc/internal/mircodec"
)

// The vectors use MIR 3 and interface 6 with an interned type
// handle. Changing an in-memory representation must not change artifact schemas.
func TestTypeRepresentationPreservesArtifactEncoding(t *testing.T) {
	_, program, identities, coordinates := checkedWorkspaceProgram(t)
	encoded, err := mircodec.Encode(program, stablePackageArtifactLimit)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		bytes int
		hash  string
	}{
		"whole-mir": {7441, "1fed385af54169eb37546418526dbdb57cbcb10fcab1fea3fc55daf3bb59659d"},
		"package-1": {2772, "7cd9edbdcf5981d7a1b3ac168946178f9056a86f2d5e96ad5d681d64c7ec02fb"},
		"package-2": {6088, "4477b44b4e6d9bd45e05b263baf2bad2a522c4612103660dcb3add9393f9f48a"},
	}
	check := func(name string, data []byte) {
		expected, ok := want[name]
		hash := fmt.Sprintf("%x", sha256.Sum256(data))
		if !ok || expected.bytes != len(data) || expected.hash != hash {
			t.Errorf("%s encoded %d bytes, SHA-256 %s; want %+v", name, len(data), hash, expected)
		}
		delete(want, name)
	}
	check("whole-mir", encoded)
	artifacts, err := ExtractAll(program, identities, coordinates)
	if err != nil {
		t.Fatal(err)
	}
	for _, artifact := range artifacts {
		stable, err := DescribeStableArtifact(artifact, stablePackageArtifactLimit)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := EncodeStableArtifact(stable, stablePackageArtifactLimit)
		if err != nil {
			t.Fatal(err)
		}
		check(fmt.Sprintf("package-%d", artifact.PackageID), encoded)
	}
	if len(want) != 0 {
		t.Fatalf("missing artifact encodings: %+v", want)
	}
}
