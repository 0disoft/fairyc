package packagesource

import (
	"archive/zip"
	"bytes"
	"context"
	"maps"
	"testing"
)

func TestReviewBuildHandoffRoundTrip(t *testing.T) {
	ctx := t.Context()
	workspace := map[string][]byte{
		"fairy.toml":       []byte("manifest"),
		"src/정수 계산.fy":     []byte("source"),
		"build/sample.exe": {0, 1, 2, 255},
		"src/empty.fy":     {},
	}
	input := ReviewBuildHandoff{Review: []byte("original review archive"), Workspace: workspace}
	archive, err := MarshalReviewBuildHandoff(ctx, input)
	if err != nil {
		t.Fatal(err)
	}
	repeated, err := MarshalReviewBuildHandoff(ctx, input)
	if err != nil || !bytes.Equal(archive, repeated) {
		t.Fatalf("handoff serialization is not deterministic: %v", err)
	}
	out, err := ParseReviewBuildHandoff(ctx, archive)
	if err != nil || !bytes.Equal(out.Review, input.Review) || !maps.EqualFunc(out.Workspace, workspace, bytes.Equal) {
		t.Fatalf("handoff did not round-trip: %v", err)
	}
	zipReader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	start, err := zipReader.File[2].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	archive[start] ^= 1
	if _, err := ParseReviewBuildHandoff(ctx, archive); err == nil {
		t.Fatal("accepted a corrupted stored file")
	}
}

func TestReviewBuildHandoffRejectsUnsafeDirectory(t *testing.T) {
	for _, tc := range []struct {
		name    string
		entries []string
	}{
		{"traversal", []string{"workspace/../outside"}},
		{"device", []string{"workspace/COM¹.dat"}},
		{"stream", []string{"workspace/build/app:stream"}},
		{"dot suffix", []string{"workspace/build./app"}},
		{"VCS directory", []string{"workspace/.git/config"}},
		{"case alias", []string{"workspace/Src/main.fy", "workspace/src/other.fy"}},
		{"file-directory conflict", []string{"workspace/src", "workspace/src/main.fy"}},
		{"duplicate", []string{"workspace/lock", "workspace/lock"}},
		{"unexpected root", []string{"README.md"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var data bytes.Buffer
			writer := zip.NewWriter(&data)
			write := func(name, contents string) {
				t.Helper()
				header := zip.FileHeader{Name: name, Method: zip.Store}
				header.SetMode(0o600)
				entry, err := writer.CreateHeader(&header)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := entry.Write([]byte(contents)); err != nil {
					t.Fatal(err)
				}
			}
			write(reviewHandoffManifest, reviewHandoffVersion)
			write(reviewHandoffBundle, "review")
			for _, entry := range tc.entries {
				write(entry, "contents")
			}
			if err := writer.Close(); err != nil {
				t.Fatal(err)
			}
			if _, err := ParseReviewBuildHandoff(context.Background(), data.Bytes()); err == nil {
				t.Fatal("accepted an unsafe handoff directory")
			}
		})
	}
}
