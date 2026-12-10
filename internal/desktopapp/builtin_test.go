package desktopapp

import (
	"archive/zip"
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/0disoft/fairyc/internal/projectscaffold"
)

func TestSelectPackagerRequiresAnExplicitValidMarker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("PATH", t.TempDir())
	_, err := SelectPackager(dir)
	var config *PackagingConfigError
	if !errors.As(err, &config) || !strings.Contains(err.Error(), "package_release.py") {
		t.Fatalf("markerless workspace did not require its helper: %v", err)
	}
	writeDesktopFixture(t, dir, "package_release.py", []byte("raise SystemExit(0)"))
	if _, err := SelectPackager(dir); err == nil || !strings.Contains(err.Error(), "Python 3.11+") {
		t.Fatalf("legacy package did not require Python: %v", err)
	}
	for _, marker := range []string{
		`{"schema":"other"}`,
		`{"schema":"fairyc.desktop-tools/v1","schema":"other"}`,
		`{"schema":"fairyc.desktop-tools/v1","helper":"external"}`,
	} {
		writeDesktopFixture(t, dir, desktopToolsFile, []byte(marker))
		if _, err := SelectPackager(dir); !errors.As(err, &config) {
			t.Fatalf("marker %s did not fail workspace preflight: %v", marker, err)
		}
	}
	writeDesktopFixture(t, dir, desktopToolsFile, []byte(`{"schema":"fairyc.desktop-tools/v1"}`))
	if packager, err := SelectPackager(dir); err != nil || packager.python != nil {
		t.Fatalf("built-in packager needed an interpreter: %v", err)
	}
}

func TestBuiltinResourcesMatchStarterAndPreservePastOutputOnFailure(t *testing.T) {
	parent := t.TempDir()
	const name = "my-tool"
	if err := projectscaffold.Create(parent, projectscaffold.Spec{Name: name, UID: "example." + name, Template: "win32"}); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(parent, name)
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	resource := filepath.Join("native", "app.rc")
	original := readDesktopFixture(t, dir, resource)
	if err := root.Remove(resource); err != nil {
		t.Fatal(err)
	}
	if err := prepareBuiltinResources(root); err != nil {
		t.Fatal(err)
	}
	if got := readDesktopFixture(t, dir, resource); !bytes.Equal(original, got) {
		t.Fatal("built-in resources differ from the starter's shipped resources")
	}
	app := readDesktopFixture(t, dir, "app.toml")
	const title = `한글 Ω \"quoted\" \\ path`
	updated := bytes.Replace(app, []byte(`product_name = "my-tool"`), []byte(`product_name = "`+title+`"`), 1)
	writeDesktopFixture(t, dir, "app.toml", updated)
	if err := prepareBuiltinResources(root); err != nil {
		t.Fatal(err)
	}
	prior := readDesktopFixture(t, dir, resource)
	if !bytes.Contains(prior, []byte(`101 L"한글 Ω ""quoted"" \\ path"`)) {
		t.Fatal("escaped title missing from the updated resources")
	}
	writeDesktopFixture(t, dir, "app.toml", bytes.Replace(updated, []byte("native/app.ico"), []byte("../app.ico"), 1))
	if err := prepareBuiltinResources(root); err == nil {
		t.Fatal("resource preparation accepted an icon outside the workspace")
	}
	if !bytes.Equal(prior, readDesktopFixture(t, dir, resource)) {
		t.Fatal("invalid settings modified existing resources")
	}
}

func TestPortableZIPVerifiesExactContentsAndDeterministicOutput(t *testing.T) {
	image, guide, license := []byte("image"), []byte("instructions"), []byte("license")
	archive, err := buildPortableZIP("tool.exe", image, guide, license)
	if err != nil {
		t.Fatal(err)
	}
	second, err := buildPortableZIP("tool.exe", image, guide, license)
	if err != nil || !bytes.Equal(archive, second) {
		t.Fatalf("equal inputs produced different archives: %v", err)
	}
	verify := []portableEntry{
		{"tool.exe", image}, {"README.txt", guide}, {"LICENSE.txt", license},
		{"SHA256SUMS.txt", []byte(shaString(image) + "  tool.exe\n" + shaString(guide) + "  README.txt\n" + shaString(license) + "  LICENSE.txt\n")},
	}
	if err := verifyPortableZIP(archive, verify); err != nil {
		t.Fatal(err)
	}
	tampered := bytes.Clone(archive)
	reader, err := zip.NewReader(bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	offset, err := reader.File[0].DataOffset()
	if err != nil {
		t.Fatal(err)
	}
	tampered[offset] ^= 0xff
	if err := verifyPortableZIP(tampered, verify); err == nil {
		t.Fatal("accepted damaged image data")
	}
	verify[0].data = []byte("other")
	if err := verifyPortableZIP(archive, verify); err == nil {
		t.Fatal("accepted a distinct image with the same size")
	}
}

func TestPortableZIPPreflightPreservesPreviousOutput(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	const name = "tool.zip"
	previous := []byte("old")
	writeDesktopFixture(t, dir, name, previous)
	if err := root.Mkdir(name+".sha256", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := publishPortableZIP(root, name, []byte("new")); err == nil {
		t.Fatal("accepted a non-file checksum destination")
	}
	if !bytes.Equal(previous, readDesktopFixture(t, dir, name)) {
		t.Fatal("failed preflight overwrote the previous archive")
	}
}

func writeDesktopFixture(t *testing.T, dir, name string, data []byte) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func readDesktopFixture(t *testing.T, dir, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return data
}
