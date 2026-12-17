package main

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"fmt"
	"github.com/0disoft/fairyc/internal/desktopapp"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func identity(root string) desktopapp.Identity {
	m, e := desktopapp.ReadIdentity(root)
	check(e)
	return m
}
func resources(root string, b []byte) obj {
	check(desktopapp.VerifyImage(root, b))
	m := identity(root)
	ico := read(filepath.Join(root, m.Icon))
	var sizes []int
	for i := range int(binary.LittleEndian.Uint16(ico[4:])) {
		w := int(ico[6+i*16])
		if w == 0 {
			w = 256
		}
		sizes = append(sizes, w)
	}
	return obj{"ok": true, "verification": "fairy-hash-pe-resources", "version": m.Version, "strings": m.Strings, "windowTitle": m.Product, "iconSizes": sizes, "iconBytes": len(ico), "exeBytes": len(b), "sha256": digest(b), "subsystem": "windows", "architecture": "x64", "certificateTablePresent": false, "guiLaunched": false, "inputInjected": false}
}
func license(root string) []byte {
	p := filepath.Join(root, "LICENSE")
	if _, e := os.Stat(p); os.IsNotExist(e) {
		p = filepath.Join(root, "../../LICENSE")
	}
	return read(p)
}
func guide(root string, m desktopapp.Identity) []byte {
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n").Replace(string(read(filepath.Join(root, "distribution/README.ko.txt"))))
	return []byte("\ufeff" + strings.NewReplacer("@PRODUCT@", m.Product, "@VERSION@", m.Version, "@EXECUTABLE@", m.Executable).Replace(text))
}
func extract(b []byte, m desktopapp.Identity, guide, license []byte) []byte {
	z, e := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	check(e)
	require(len(z.File) == 4, "expected 4 entries")
	files := map[string][]byte{}
	remaining := int64(32 << 20)
	for _, f := range z.File {
		_, found := files[f.Name]
		require(!found && f.Flags&1 == 0 && f.Mode().IsRegular() && f.UncompressedSize64 <= uint64(remaining), "invalid ZIP entry")
		r, e := f.Open()
		check(e)
		data, e := io.ReadAll(io.LimitReader(r, remaining+1))
		check(r.Close())
		check(e)
		remaining -= int64(len(data))
		require(remaining >= 0, "archive too large")
		files[f.Name] = data
	}
	var sums strings.Builder
	for _, n := range []string{m.Executable, "README.txt", "LICENSE.txt"} {
		b, ok := files[n]
		require(ok, "missing "+n)
		fmt.Fprintf(&sums, "%s  %s\n", digest(b), n)
	}
	require(string(files["SHA256SUMS.txt"]) == sums.String() && bytes.Equal(files["LICENSE.txt"], license) && bytes.Equal(files["README.txt"], guide), "portable contents mismatch")
	return files[m.Executable]
}
func verifyArchive(root string, b []byte) obj {
	m := identity(root)
	image := extract(b, m, guide(root, m), license(root))
	pe := resources(root, image)
	dir := temp()
	defer os.RemoveAll(dir)
	exe := filepath.Join(dir, m.Executable)
	save(exe, image)
	result := obj{"ok": true, "verification": "fairy-hash-portable-package", "version": m.Version, "files": []string{m.Executable, "README.txt", "LICENSE.txt", "SHA256SUMS.txt"}, "zipBytes": len(b), "exeBytes": len(image), "zipSha256": digest(b), "resources": pe, "guiLaunched": false, "inputInjected": false}
	for _, mode := range []string{"cli", "compare", "checksum"} {
		name := mode
		if mode == "compare" {
			name = "comparison"
		}
		result[name+"Cases"] = verify(exe, mode)["cases"]
	}
	check(os.RemoveAll(dir))
	result["temporaryExtractionRemoved"] = true
	return result
}
func prepare(root string) error {
	r, e := os.OpenRoot(root)
	if e != nil {
		return e
	}
	defer r.Close()
	return desktopapp.PrepareResources(r)
}
func release(root, compiler, exe, out string) obj {
	if compiler != "" {
		check(prepare(root))
		command(root, 180, abs(compiler), "build", "--locked", "--release")
		exe = filepath.Join(root, "build/win32-hash.exe")
	}
	m := identity(root)
	data := read(exe)
	check(desktopapp.VerifyImage(root, data))
	b, e := desktopapp.BuildArchive(m.Executable, data, guide(root, m), license(root))
	check(e)
	result := verifyArchive(root, b)
	check(os.MkdirAll(out, 0755))
	r, e := os.OpenRoot(out)
	check(e)
	defer r.Close()
	name := m.Package + "-" + m.Version + "-windows-x64.zip"
	check(desktopapp.PublishArchive(r, name, b))
	path := abs(filepath.Join(out, name))
	result["archive"] = path
	result["checksumFile"] = path + ".sha256"
	result["published"] = false
	result["signed"] = false
	return result
}
func settings(compiler string) obj {
	require(compiler != "", "expected --compiler")
	original := map[string][]byte{}
	for _, n := range []string{"app.toml", "fairy.toml", "native/app.rc", "native/app.ico"} {
		original[n] = read(n)
	}
	root := temp()
	defer os.RemoveAll(root)
	copyExample(root, ".", []string{"src", "native", "distribution"}, []string{"fairy.toml", "fairy.lock", "fairy.windows.json"})
	save(filepath.Join(root, "LICENSE"), license("."))
	check(os.Mkdir(filepath.Join(root, "custom"), 0755))
	icon := render(bytes.ReplaceAll(read("native/app.svg"), []byte("#286454"), []byte("#4e507a")))
	require(!bytes.Equal(icon, original["native/app.ico"]), "expected alternate icon")
	save(filepath.Join(root, "custom/brand.ico"), icon)
	config := `[app]
product_name = '검증 "해시" Ω'
company_name = ""
description = '테스트 "개발자" & 도구'
executable_name = "BrandHash.exe"
package_name = "brand-hash"
assembly_name = "Brand.Hash"
icon = "custom/brand.ico"
`
	path := filepath.Join(root, "app.toml")
	save(path, []byte(config))
	r := release(root, compiler, "", filepath.Join(root, "dist"))
	pe := r["resources"].(obj)
	fields := pe["strings"].(map[string]string)
	require(pe["windowTitle"] == `검증 "해시" Ω` && fields["CompanyName"] == "" && fields["FileDescription"] == `테스트 "개발자" & 도구` && fields["InternalName"] == "BrandHash", "identity mismatch")
	archive := r["archive"].(string)
	require(r["files"].([]string)[0] == "BrandHash.exe" && filepath.Base(archive) == "brand-hash-0.1.0-windows-x64.zip", "package names")
	rc := filepath.Join(root, "native/app.rc")
	oldRC, oldZip := read(rc), read(archive)
	save(path, []byte(strings.Replace(config, "BrandHash.exe", "../escape.exe", 1)))
	require(prepare(root) != nil && bytes.Equal(oldRC, read(rc)) && bytes.Equal(oldZip, read(archive)), "invalid path protection")
	for n, b := range original {
		require(bytes.Equal(read(n), b), "original settings changed")
	}
	return obj{"ok": true, "verification": "fairy-hash-app-settings", "customTitle": pe["windowTitle"], "emptyPublisherRoundTrip": true, "customIconSha256": digest(icon), "customNamesVerified": true, "unicodeAndQuotesRoundTrip": true, "cliCases": r["cliCases"], "comparisonCases": r["comparisonCases"], "checksumCases": r["checksumCases"], "invalidPathRejected": true, "priorArtifactsPreserved": true, "sourceSettingsUnchanged": true, "guiLaunched": false, "inputInjected": false}
}
