package packagesource

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"

	"github.com/0disoft/fairyc/internal/lockfile"
	"github.com/0disoft/fairyc/internal/projectmanifest"
)

const (
	sourceBundleSchema       = "fairyc.source-bundle/v1"
	sourceBundleManifestName = "fairy.source-bundle.json"
	maxSourceBundleMetadata  = 1024
	MaxSourceBundleBytes     = MaxTotalBytes + (64 << 10)
)

type sourceBundleHeader struct {
	Schema     string `json:"schema"`
	PlanSHA256 string `json:"sourcePlanSha256"`
	LockSHA256 string `json:"lockSha256"`
}

type lockedSourceBundle struct {
	plan     Plan
	language string
	lock     lockfile.Document
	header   sourceBundleHeader
}

func readLockedSourceBundle(root *os.Root) (lockedSourceBundle, error) {
	return readBundleInputs(root, lockfile.Parse)
}

func readBundleInputs(root *os.Root, parse func([]byte) (lockfile.Document, error)) (lockedSourceBundle, error) {
	planBytes, err := readRegular(root, FileName, MaxPlanBytes)
	if err != nil {
		return lockedSourceBundle{}, err
	}
	plan, err := Parse(planBytes)
	if err != nil {
		return lockedSourceBundle{}, err
	}
	manifestBytes, err := readRegular(root, projectmanifest.FileName, projectmanifest.MaxBytes)
	if err != nil {
		return lockedSourceBundle{}, err
	}
	manifest, err := projectmanifest.Parse(manifestBytes)
	if err != nil {
		return lockedSourceBundle{}, err
	}
	if err := Bind(plan, manifest); err != nil {
		return lockedSourceBundle{}, err
	}
	lock, lockBytes, err := readSourceLock(root, manifest, parse)
	if err != nil {
		return lockedSourceBundle{}, err
	}
	header := sourceBundleHeader{sourceBundleSchema, hash(planBytes), hash(lockBytes)}
	return lockedSourceBundle{plan: plan, language: manifest.Package.Language, lock: lock, header: header}, nil
}

func bundleArchiveName(pin Pin) string { return "archives/" + pin.SHA256 + ".zip" }

func (inputs lockedSourceBundle) verify(ctx context.Context, read sourceArchiveReader) ([][]byte, error) {
	archives := make([][]byte, 0, len(inputs.plan.Packages))
	err := visitVerifiedSourceArchives(ctx, inputs.plan, inputs.language, "source archive", read, func(pin Pin, data []byte, verified bundle) error {
		if err := verifyLockedSource(inputs.lock, pin, verified); err != nil {
			return err
		}
		archives = append(archives, data)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return archives, nil
}

// ExportSourceBundle copies locked cache objects without fetching or installing packages.
func ExportSourceBundle(ctx context.Context, root *os.Root) ([]byte, int, error) {
	inputs, err := readLockedSourceBundle(root)
	if err != nil {
		return nil, 0, err
	}
	archives, err := inputs.verify(ctx, cachedSourceArchives(root))
	if err != nil {
		return nil, 0, err
	}
	metadata, err := json.Marshal(inputs.header)
	if err != nil {
		return nil, 0, err
	}
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	write := func(name string, data []byte) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		header := zip.FileHeader{Name: name, Method: zip.Store}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(&header)
		if err != nil {
			return err
		}
		_, err = entry.Write(data)
		return err
	}
	if err := write(sourceBundleManifestName, metadata); err != nil {
		return nil, 0, err
	}
	for index, pin := range inputs.plan.Packages {
		if err := write(bundleArchiveName(pin), archives[index]); err != nil {
			return nil, 0, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, 0, err
	}
	return output.Bytes(), len(archives), ctx.Err()
}

// ImportSourceBundle validates every entry before publishing any cache object.
// The existing locked fetch command performs installation separately.
func ImportSourceBundle(ctx context.Context, root *os.Root, filename string) (count int, err error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	inputs, err := readLockedSourceBundle(root)
	if err != nil {
		return 0, err
	}
	data, err := readRegular(root, filename, MaxSourceBundleBytes)
	if err != nil {
		return 0, err
	}
	return inputs.importArchive(ctx, root, data)
}

// ImportSourceBundleBytes applies the same locked cache admission to a source
// bundle carried inside a review ZIP, without staging the nested ZIP as a file.
func ImportSourceBundleBytes(ctx context.Context, root *os.Root, data []byte) (int, error) {
	return importBundleBytes(ctx, root, data, lockfile.Parse)
}

// ImportReviewedSources accepts historical source evidence only in a private replay stage.
func ImportReviewedSources(ctx context.Context, root *os.Root, data []byte) (int, error) {
	return importBundleBytes(ctx, root, data, lockfile.ParseReview)
}

func importBundleBytes(ctx context.Context, root *os.Root, data []byte, parse func([]byte) (lockfile.Document, error)) (int, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if len(data) > MaxSourceBundleBytes {
		return 0, fmt.Errorf("source bundle ZIP byte bound")
	}
	inputs, err := readBundleInputs(root, parse)
	if err != nil {
		return 0, err
	}
	return inputs.importArchive(ctx, root, data)
}

func (inputs lockedSourceBundle) importArchive(ctx context.Context, root *os.Root, data []byte) (count int, err error) {
	entries, err := inputs.open(data)
	if err != nil {
		return 0, err
	}
	archives, err := inputs.verify(ctx, func(pin Pin, limit int) ([]byte, error) {
		return readArchiveEntryWithin(entries[bundleArchiveName(pin)], limit, MaxArchiveBytes, archiveReadOptions{Context: ctx})
	})
	if err != nil {
		return 0, err
	}
	if err := root.Mkdir(fetchLock, 0700); err != nil {
		return 0, fmt.Errorf("cannot acquire exclusive package fetch lock: %w", err)
	}
	defer func() { err = errors.Join(err, root.Remove(fetchLock)) }()
	missing := make([]bool, len(archives))
	for index, pin := range inputs.plan.Packages {
		name := cacheArchiveName(pin)
		existing, readErr := readRegularHash(root, name, MaxArchiveBytes)
		if errors.Is(readErr, os.ErrNotExist) {
			if aliasErr := rejectCaseAlias(root, CachePath, path.Base(name)); aliasErr != nil {
				return 0, aliasErr
			}
			missing[index] = true
			continue
		}
		if readErr != nil {
			return 0, readErr
		}
		if existing != pin.SHA256 {
			return 0, fmt.Errorf("source cache conflicts with source bundle: %s", pin.Path)
		}
	}
	for index, pin := range inputs.plan.Packages {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if missing[index] {
			if err := storeArchive(root, pin, archives[index]); err != nil {
				return 0, err
			}
		}
	}
	return len(archives), nil
}

func (inputs lockedSourceBundle) open(data []byte) (map[string]*zip.File, error) {
	if err := admitArchiveDirectory(data); err != nil {
		return nil, fmt.Errorf("invalid source bundle ZIP: %w", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, fmt.Errorf("invalid source bundle ZIP: %w", err)
	}
	entries := make(map[string]*zip.File, len(inputs.plan.Packages)+1)
	entries[sourceBundleManifestName] = nil
	for _, pin := range inputs.plan.Packages {
		entries[bundleArchiveName(pin)] = nil
	}
	if len(reader.File) != len(entries) {
		return nil, fmt.Errorf("source bundle entry set differs from the source plan")
	}
	for _, file := range reader.File {
		prior, expected := entries[file.Name]
		if !expected || prior != nil || !file.Mode().IsRegular() || file.Method != zip.Store ||
			file.CompressedSize64 != file.UncompressedSize64 {
			return nil, fmt.Errorf("source bundle has an invalid or duplicate entry")
		}
		entries[file.Name] = file
	}
	raw, err := readArchiveEntry(entries[sourceBundleManifestName], maxSourceBundleMetadata, archiveReadOptions{})
	if err != nil {
		return nil, err
	}
	if _, err := object(raw, "schema", "sourcePlanSha256", "lockSha256"); err != nil {
		return nil, fmt.Errorf("invalid source bundle metadata: %w", err)
	}
	var metadata sourceBundleHeader
	if err := json.Unmarshal(raw, &metadata); err != nil || metadata.Schema != sourceBundleSchema {
		return nil, fmt.Errorf("unsupported source bundle schema")
	}
	if metadata != inputs.header {
		return nil, fmt.Errorf("source bundle hashes differ from fairy.sources.json or fairy.lock")
	}
	return entries, nil
}
