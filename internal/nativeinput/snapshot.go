package nativeinput

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
)

const maxDeclaredBytes = 32 << 20

// File holds the bytes read from a declared, slash-separated workspace path.
// Consumers treat Data as read-only so it stays bound to the recorded digest.
type File struct {
	Name   string
	Data   []byte
	digest [sha256.Size]byte
}

func NewFile(name string, data []byte) File {
	return File{Name: name, Data: data, digest: sha256.Sum256(data)}
}

func (file File) SHA256() string {
	return hex.EncodeToString(file.digest[:])
}

// Snapshot holds the exact config and declared sources consumed by a build.
// Each source group keeps the config order. Headers and resource dependencies
// discovered by the toolchain are outside this snapshot.
type Snapshot struct {
	Manifest          File
	CInputs, RCInputs []File
}

func (snapshot Snapshot) Files() []File {
	return slices.Concat([]File{snapshot.Manifest}, snapshot.CInputs, snapshot.RCInputs)
}

// LoadSnapshot reads paths already validated by the platform config parser.
func LoadSnapshot(root *os.Root, platform string, manifest File, sources, resources []string, policy LoadOptions) (Snapshot, error) {
	snapshot := Snapshot{Manifest: manifest}
	total := 0
	for _, group := range []struct {
		names  []string
		output *[]File
	}{{sources, &snapshot.CInputs}, {resources, &snapshot.RCInputs}} {
		for _, name := range group.names {
			data, err := Read(root, name, MaxInputBytes, policy)
			if err != nil {
				return Snapshot{}, fmt.Errorf("%s build input %s: %w", platform, name, err)
			}
			total += len(data)
			if total > maxDeclaredBytes {
				return Snapshot{}, fmt.Errorf("%s build inputs exceed 32 MiB", platform)
			}
			*group.output = append(*group.output, NewFile(name, data))
		}
	}
	return snapshot, nil
}
