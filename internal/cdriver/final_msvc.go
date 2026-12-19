package cdriver

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/0disoft/fairyc/internal/buildidentity"
	"github.com/0disoft/fairyc/internal/pecoff"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

func newMSVCFinal(workspace []byte, profile Profile, app *windowsbuild.Project) (*FinalBuild, string) {
	tc, err := ResolveWindowsHostMSVC()
	if err != nil || !filepath.IsAbs(tc.Path) {
		return nil, "toolchain_bypass"
	}
	id, err := buildidentity.Current()
	if err != nil {
		return nil, "identity_unavailable"
	}
	subsystem := applicationSubsystem(app)
	data, err := json.Marshal([]any{"windows-amd64-v1", profile.Name, workspace, id, tc.Path, tc.Version, tc.SDKVersion, subsystem, canonicalRuntimeEnvironment(tc.Environment)})
	if err != nil {
		return nil, "identity_unavailable"
	}
	return &FinalBuild{key: sha256.Sum256(data), compilerID: id, msvc: tc.Path, subsystem: subsystem}, ""
}

func validMSVCImage(image []byte, subsystem uint16) bool {
	if _, err := pecoff.InspectExecutableSubsystem(image, subsystem); err != nil {
		return false
	}
	_, err := pecoff.InspectAMD64UnwindSubsystem(image, subsystem)
	return err == nil
}

func (c *FinalBuild) inputSignature(paths []string) ([32]byte, bool) {
	if c.msvc == "" {
		return finalSignature(paths)
	}
	return msvcSignature(paths, nil)
}

// Lock capture already hashed these files. Reuse that snapshot only while
// recording. Both publication and subsequent lookups read current contents.
func msvcSignature(paths []string, snapshot map[string][32]byte) ([32]byte, bool) {
	if len(paths) == 0 || len(paths) > 1024 {
		return [32]byte{}, false
	}
	h := sha256.New()
	remaining := int64(512 << 20)
	for _, name := range paths {
		if !filepath.IsAbs(name) {
			return [32]byte{}, false
		}
		info, err := os.Stat(name)
		if err != nil {
			return [32]byte{}, false
		}
		if info.IsDir() {
			fmt.Fprintf(h, "dir %q %d\n", name, info.ModTime().UnixNano())
			continue
		}
		if !info.Mode().IsRegular() || info.Size() > remaining {
			return [32]byte{}, false
		}
		remaining -= info.Size()
		sum, ok := snapshot[name]
		if !ok {
			sum, err = nativeFileHash(name)
			if err != nil {
				return [32]byte{}, false
			}
		}
		fmt.Fprintf(h, "file %q %x\n", name, sum)
	}
	return [32]byte(h.Sum(nil)), true
}

func (c *FinalBuild) captureMSVC(tc WindowsHostToolchain, cap *msvcCapture, app *windowsbuild.Project) {
	if cap.lock.Digest == "" || cap.lock.Digest != cap.lock.Expected {
		return
	}
	inputs := cap.lock.msvc.files
	paths := make([]string, 0, len(inputs)*2)
	search := map[string]bool{}
	parents := map[string]bool{}
	for _, key := range []string{"INCLUDE", "LIB"} {
		paths = append(paths, filepath.SplitList(environmentValue(tc.Environment, key))...)
	}
	if app != nil {
		if len(app.RCInputs) != 0 {
			return
		}
		for _, src := range app.CInputs {
			if volatileCInput(string(src.Data)) {
				return
			}
		}
		// Creating build/ after taking the root stamp would invalidate the first hit.
		if err := os.Mkdir(filepath.Join(app.Root, "build"), 0755); err != nil && !os.IsExist(err) {
			return
		}
		paths = append(paths, app.Root)
		search[app.Root] = true
		for name := range inputs {
			if withinNativeRoot(app.Root, name) {
				search[filepath.Dir(name)] = true
			}
		}
	}
	for name := range inputs {
		paths = append(paths, name, filepath.Dir(name))
		// A new nested header in an earlier search directory can shadow a
		// dependency without changing the file previously selected by cl.
		if app != nil {
			parents[filepath.Dir(name)] = true
		}
		if app != nil && withinNativeRoot(app.Root, name) {
			info, err := os.Stat(name)
			if err != nil || info.Size() > 2<<20 {
				return
			}
			data, err := os.ReadFile(name)
			if err != nil || sha256.Sum256(data) != inputs[name] || volatileCInput(string(data)) {
				return
			}
		}
	}
	if !trackMSVCIncludeDirs(search, parents, &paths) {
		return
	}
	slices.Sort(paths)
	paths = slices.Compact(paths)
	signature, ok := msvcSignature(paths, inputs)
	if !ok {
		return
	}
	c.inputs, c.signature = paths, signature
	files := map[string][32]byte{}
	headers, tools := sha256.New(), sha256.New()
	for _, name := range paths {
		if sum, ok := inputs[name]; ok {
			h := headers
			switch strings.ToLower(filepath.Ext(name)) {
			case ".dll", ".exe", ".lib":
				h = tools
			default:
				files[name] = sum
			}
			fmt.Fprintf(h, "%q %x\n", name, sum)
		}
	}
	c.evidence = NativeEvidence{Files: files, Headers: [32]byte(headers.Sum(nil)), Tools: [32]byte(tools.Sum(nil))}
}

// For each possible include suffix, record the nearest existing directory.
// Its timestamp also covers creation of the first missing path component.
func trackMSVCIncludeDirs(roots, parents map[string]bool, paths *[]string) bool {
	seen := map[string]bool{}
	for parent := range parents {
		tail := strings.TrimPrefix(parent, filepath.VolumeName(parent))
		for tail != "" {
			tail = strings.TrimLeft(tail, string(os.PathSeparator))
			if tail == "" {
				break
			}
			for root := range roots {
				for dir := filepath.Join(root, tail); dir != root && !seen[dir]; dir = filepath.Dir(dir) {
					if len(seen) >= 4096 || !withinNativeRoot(root, dir) {
						return false
					}
					seen[dir] = true
					info, err := os.Stat(dir)
					if os.IsNotExist(err) {
						continue
					}
					if err != nil || !info.IsDir() {
						return false
					}
					*paths = append(*paths, dir)
					break
				}
			}
			_, tail, _ = strings.Cut(tail, string(os.PathSeparator))
		}
	}
	return true
}
