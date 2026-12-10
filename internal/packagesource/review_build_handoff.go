package packagesource

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

const (
	reviewHandoffManifest      = "handoff.json"
	reviewHandoffVersion       = "{\"schema\":\"fairyc.review-build-handoff/v1\"}\n"
	reviewHandoffBundle        = "review.zip"
	reviewHandoffPrefix        = "workspace/"
	maxHandoffWorkspaceFiles   = 8192
	maxHandoffWorkspaceBytes   = 160 << 20
	maxHandoffWorkspaceFile    = 64 << 20
	MaxReviewBuildHandoffBytes = MaxReviewBundleBytes + maxHandoffWorkspaceBytes + (20 << 20)
)

// ReviewBuildHandoff carries the original review ZIP and the selected files
// from its published candidate. The CLI verifies the contents against a trusted
// build receipt before accepting them as reviewed inputs.
type ReviewBuildHandoff struct {
	Review    []byte
	Workspace map[string][]byte
}

func MarshalReviewBuildHandoff(ctx context.Context, handoff ReviewBuildHandoff) ([]byte, error) {
	if len(handoff.Review) == 0 || len(handoff.Review) > MaxReviewBundleBytes ||
		len(handoff.Workspace) == 0 || len(handoff.Workspace) > maxHandoffWorkspaceFiles {
		return nil, fmt.Errorf("review build handoff byte or entry bound")
	}
	names := make([]string, 0, len(handoff.Workspace))
	for name := range handoff.Workspace {
		names = append(names, name)
	}
	slices.Sort(names)
	paths := newHandoffPathIndex()
	remaining := maxHandoffWorkspaceBytes
	for _, name := range names {
		size := len(handoff.Workspace[name])
		if err := admitHandoffFile(&paths, name, uint64(size), remaining); err != nil {
			return nil, err
		}
		remaining -= size
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		header := zip.FileHeader{Name: name, Method: zip.Store}
		header.SetMode(0o600)
		entry, err := writer.CreateHeader(&header)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	if err := write(reviewHandoffManifest, []byte(reviewHandoffVersion)); err != nil {
		return nil, err
	}
	if err := write(reviewHandoffBundle, handoff.Review); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := write(reviewHandoffPrefix+name, handoff.Workspace[name]); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	if output.Len() > MaxReviewBuildHandoffBytes {
		return nil, fmt.Errorf("review build handoff ZIP byte bound")
	}
	return output.Bytes(), ctx.Err()
}

func ParseReviewBuildHandoff(ctx context.Context, data []byte) (ReviewBuildHandoff, error) {
	if len(data) > MaxReviewBuildHandoffBytes {
		return ReviewBuildHandoff{}, fmt.Errorf("review build handoff ZIP byte bound")
	}
	if err := admitArchiveDirectoryWithin(data, maxHandoffWorkspaceFiles+2); err != nil {
		return ReviewBuildHandoff{}, fmt.Errorf("review build handoff directory: %w", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ReviewBuildHandoff{}, err
	}
	if len(reader.File) < 3 || reader.File[0].Name != reviewHandoffManifest || reader.File[1].Name != reviewHandoffBundle {
		return ReviewBuildHandoff{}, fmt.Errorf("review build handoff is missing its manifest, review ZIP or workspace")
	}
	for _, entry := range reader.File {
		if !entry.Mode().IsRegular() || entry.Method != zip.Store || entry.CompressedSize64 != entry.UncompressedSize64 {
			return ReviewBuildHandoff{}, fmt.Errorf("review build handoff requires stored regular files")
		}
	}
	policy := archiveReadOptions{Context: ctx}
	manifest, err := readArchiveEntryWithin(reader.File[0], len(reviewHandoffVersion), len(reviewHandoffVersion), policy)
	if err != nil {
		return ReviewBuildHandoff{}, fmt.Errorf("read review build handoff manifest: %w", err)
	}
	if string(manifest) != reviewHandoffVersion {
		return ReviewBuildHandoff{}, fmt.Errorf("invalid review build handoff manifest")
	}
	paths := newHandoffPathIndex()
	remaining := maxHandoffWorkspaceBytes
	previous := ""
	for _, entry := range reader.File[2:] {
		name, found := strings.CutPrefix(entry.Name, reviewHandoffPrefix)
		if !found || name <= previous {
			return ReviewBuildHandoff{}, fmt.Errorf("review build handoff workspace entries must be sorted and unique")
		}
		if err := admitHandoffFile(&paths, name, entry.UncompressedSize64, remaining); err != nil {
			return ReviewBuildHandoff{}, err
		}
		previous = name
		remaining -= int(entry.UncompressedSize64)
	}
	review, err := readArchiveEntryWithin(reader.File[1], MaxReviewBundleBytes, MaxReviewBundleBytes, policy)
	if err != nil {
		return ReviewBuildHandoff{}, fmt.Errorf("read review ZIP in build handoff: %w", err)
	}
	if len(review) == 0 {
		return ReviewBuildHandoff{}, fmt.Errorf("invalid review ZIP in build handoff")
	}
	files := make(map[string][]byte, len(reader.File)-2)
	for _, entry := range reader.File[2:] {
		contents, err := readArchiveEntryWithin(entry, int(entry.UncompressedSize64), maxHandoffWorkspaceFile, policy)
		if err != nil {
			return ReviewBuildHandoff{}, fmt.Errorf("read handoff entry %q: %w", entry.Name, err)
		}
		files[strings.TrimPrefix(entry.Name, reviewHandoffPrefix)] = contents
	}
	return ReviewBuildHandoff{Review: review, Workspace: files}, ctx.Err()
}

func newHandoffPathIndex() archivePathIndex {
	return archivePathIndex{seen: map[string]archivePathEntry{}, explicit: map[string]bool{}}
}

func admitHandoffFile(paths *archivePathIndex, name string, size uint64, remaining int) error {
	if !handoffWorkspacePath(name) {
		return fmt.Errorf("nonportable review build handoff path %q", name)
	}
	if size > maxHandoffWorkspaceFile || size > uint64(remaining) {
		return fmt.Errorf("review build handoff workspace byte bound at %q", name)
	}
	return paths.add(name, false)
}

func handoffWorkspacePath(name string) bool {
	if len(name) > maxArchivePathBytes || name == "." || !fs.ValidPath(name) || strings.Contains(name, `\`) {
		return false
	}
	parts := strings.Split(name, "/")
	if len(parts) > maxArchivePathDepth {
		return false
	}
	for _, part := range parts {
		if len(part) > 255 || strings.HasSuffix(part, ".") || strings.HasSuffix(part, " ") {
			return false
		}
		for _, char := range part {
			if char < 0x20 || strings.ContainsRune(`<>:"|?*`, char) {
				return false
			}
		}
		switch strings.ToLower(part) {
		case ".git", ".hg", ".svn":
			return false
		}
		stem, _, _ := strings.Cut(part, ".")
		stem = strings.ToUpper(strings.TrimRight(stem, " "))
		switch stem {
		case "CON", "AUX", "NUL", "PRN", "CONIN$", "CONOUT$":
			return false
		}
		if strings.HasPrefix(stem, "COM") || strings.HasPrefix(stem, "LPT") {
			switch stem[3:] {
			case "1", "2", "3", "4", "5", "6", "7", "8", "9", "¹", "²", "³":
				return false
			}
		}
	}
	return true
}
