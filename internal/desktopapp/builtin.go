package desktopapp

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/0disoft/fairyc/internal/nativeinput"
	"github.com/0disoft/fairyc/internal/projectmanifest"
	"github.com/BurntSushi/toml"
)

const desktopToolsFile = "fairy.desktop.json"
const desktopToolsSchema = "fairyc.desktop-tools/v1"
const packageReportSchema = "fairyc.package-report/v1"

var (
	executableName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.exe$`)
	packageName    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	assemblyName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]*$`)
	stableVersion  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
)

type appSettings struct {
	Product     string `toml:"product_name"`
	Company     string `toml:"company_name"`
	Description string `toml:"description"`
	Executable  string `toml:"executable_name"`
	Package     string `toml:"package_name"`
	Assembly    string `toml:"assembly_name"`
	Icon        string `toml:"icon"`
}

type desktopMetadata struct {
	appSettings
	version string
	numbers [4]uint16
}

func validateDesktopTools(root *os.Root) error {
	data, err := nativeinput.Read(root, desktopToolsFile, nativeinput.MaxManifestBytes, nativeinput.LoadOptions{}.WithDefaults())
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var schema string
	if err := nativeinput.DecodeConfig(data, desktopToolsFile, "desktop tools", map[string]any{"schema": &schema}); err != nil {
		return err
	}
	if schema != desktopToolsSchema {
		return fmt.Errorf("%s requires schema %s", desktopToolsFile, desktopToolsSchema)
	}
	return nil
}

func readMetadata(root *os.Root) (desktopMetadata, error) {
	var metadata desktopMetadata
	policy := nativeinput.LoadOptions{}.WithDefaults()
	data, err := nativeinput.Read(root, "app.toml", 64<<10, policy)
	if err != nil {
		return metadata, fmt.Errorf("read app.toml: %w", err)
	}
	var document struct {
		App appSettings `toml:"app"`
	}
	keys, err := toml.Decode(string(data), &document)
	if err != nil {
		return metadata, fmt.Errorf("invalid app.toml: %w", err)
	}
	if len(keys.Undecoded()) != 0 {
		return metadata, fmt.Errorf("app.toml contains an unknown field: %s", keys.Undecoded()[0])
	}
	app := document.App
	for _, field := range []struct{ name, value string }{
		{"product_name", app.Product}, {"company_name", app.Company}, {"description", app.Description},
		{"executable_name", app.Executable}, {"package_name", app.Package}, {"assembly_name", app.Assembly}, {"icon", app.Icon},
	} {
		limit := 255
		if field.name == "product_name" {
			limit = 127
		}
		if !keys.IsDefined("app", field.name) || field.name != "company_name" && strings.TrimSpace(field.value) == "" ||
			strings.IndexFunc(field.value, func(r rune) bool { return r < 32 || r == 127 }) != -1 || len(utf16.Encode([]rune(field.value))) > limit {
			return metadata, fmt.Errorf("app.toml %s must be defined and fit %d UTF-16 units of single-line text", field.name, limit)
		}
	}
	if !executableName.MatchString(app.Executable) || !filepath.IsLocal(app.Executable) {
		return metadata, errors.New("executable_name must be a portable ASCII .exe filename")
	}
	if !packageName.MatchString(app.Package) || !assemblyName.MatchString(app.Assembly) {
		return metadata, errors.New("invalid package_name or assembly_name in app.toml")
	}
	if !validIconPath(app.Icon) {
		return metadata, errors.New("icon must be a project-relative ICO path")
	}
	data, err = nativeinput.Read(root, "fairy.toml", projectmanifest.MaxBytes, policy)
	if err != nil {
		return metadata, err
	}
	manifest, err := projectmanifest.Parse(data)
	if err != nil {
		return metadata, err
	}
	version := manifest.Package.Version
	parts := stableVersion.FindStringSubmatch(version)
	if parts == nil {
		return metadata, errors.New("Windows packaging requires a stable major.minor.patch version")
	}
	for i, part := range parts[1:] {
		value, err := strconv.ParseUint(part, 10, 16)
		if err != nil {
			return metadata, errors.New("Windows version component exceeds 65535")
		}
		metadata.numbers[i] = uint16(value)
	}
	metadata.appSettings, metadata.version = app, version
	return metadata, nil
}

func validIconPath(name string) bool {
	if !fs.ValidPath(name) || !filepath.IsLocal(name) || strings.ContainsAny(name, `\<>:"|?*`) || !strings.EqualFold(path.Ext(name), ".ico") {
		return false
	}
	for part := range strings.SplitSeq(name, "/") {
		if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
			return false
		}
	}
	return true
}

type versionText struct{ key, value string }

func (m desktopMetadata) versionText() []versionText {
	return []versionText{
		{"CompanyName", m.Company}, {"FileDescription", m.Description}, {"FileVersion", m.version},
		{"InternalName", strings.TrimSuffix(m.Executable, ".exe")}, {"OriginalFilename", m.Executable},
		{"ProductName", m.Product}, {"ProductVersion", m.version},
	}
}

var rcEscape = strings.NewReplacer(`\`, `\\`, `"`, `""`)

func (m desktopMetadata) resources() []byte {
	var fields strings.Builder
	for _, field := range m.versionText() {
		fmt.Fprintf(&fields, "      VALUE \"%s\", L\"%s\"\n", field.key, rcEscape.Replace(field.value))
	}
	numbers := fmt.Sprintf("%d,%d,%d,0", m.numbers[0], m.numbers[1], m.numbers[2])
	// Keep the same RC text as the shipped Python helper, including its header,
	// so optional legacy resource checkers can inspect the new build as well.
	return fmt.Appendf(nil, `// Generated from app.toml and fairy.toml by prepare_resources.py; version is not bumped.
#include <windows.h>
LANGUAGE LANG_ENGLISH, SUBLANG_ENGLISH_US
1 ICON "%s"
1 VERSIONINFO
 FILEVERSION %s
 PRODUCTVERSION %s
 FILEFLAGSMASK VS_FFI_FILEFLAGSMASK
 FILEFLAGS 0
 FILEOS VOS_NT_WINDOWS32
 FILETYPE VFT_APP
 FILESUBTYPE 0
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "040904b0"
    BEGIN
%s    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x0409, 1200
  END
END
STRINGTABLE
BEGIN
  101 L"%s"
END
1 RT_MANIFEST
BEGIN
  "<?xml version='1.0' encoding='UTF-8' standalone='yes'?><assembly xmlns='urn:schemas-microsoft-com:asm.v1' manifestVersion='1.0'><assemblyIdentity type='win32' name='%s' version='%s.0' processorArchitecture='amd64'/><dependency><dependentAssembly><assemblyIdentity type='win32' name='Microsoft.Windows.Common-Controls' version='6.0.0.0' processorArchitecture='amd64' publicKeyToken='6595b64144ccf1df' language='*'/></dependentAssembly></dependency></assembly>"
END
`, m.Icon, numbers, numbers, fields.String(), rcEscape.Replace(m.Product), m.Assembly, m.version)
}

func prepareBuiltinResources(root *os.Root) error {
	metadata, err := readMetadata(root)
	if err != nil {
		return err
	}
	if _, err := readDesktopFile(root, metadata.Icon, maxPackageBytes); err != nil {
		return fmt.Errorf("read configured icon: %w", err)
	}
	native, err := openDesktopDirectory(root, "native")
	if err != nil {
		return err
	}
	defer native.Close()
	resource := metadata.resources()
	previous, err := readDesktopFile(native, "app.rc", 64<<10)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	if bytes.Equal(previous, resource) {
		return nil
	}
	return replaceDesktopFile(native, "app.rc", resource)
}

// PrepareResources validates the optional desktop marker and renders the project's RC file.
func PrepareResources(root *os.Root) error {
	if err := validateDesktopTools(root); err != nil {
		return err
	}
	return prepareBuiltinResources(root)
}
