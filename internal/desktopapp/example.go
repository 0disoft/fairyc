package desktopapp

import "os"

// Identity is the validated set of resource and distribution names used by
// the repository's external image checks.
type Identity struct {
	Product, Executable, Package, Icon, Version string
	Strings                                     map[string]string
}

func ReadIdentity(project string) (Identity, error) {
	root, e := os.OpenRoot(project)
	if e != nil {
		return Identity{}, e
	}
	defer root.Close()
	m, e := readMetadata(root)
	if e != nil {
		return Identity{}, e
	}
	values := map[string]string{}
	for _, field := range m.versionText() {
		values[field.key] = field.value
	}
	return Identity{m.Product, m.Executable, m.Package, m.Icon, m.version, values}, nil
}

// BuildArchive also verifies the contents against their uncompressed inputs.
func BuildArchive(executable string, image, guide, license []byte) ([]byte, error) {
	return buildPortableZIP(executable, image, guide, license)
}

// PublishArchive writes a verified archive and its checksum in an owned output directory.
func PublishArchive(root *os.Root, name string, data []byte) error {
	return publishPortableZIP(root, name, data)
}
