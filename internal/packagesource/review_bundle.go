package packagesource

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"

	"github.com/0disoft/fairyc/internal/lockfile"
)

const (
	maxReviewBundleReport = 4*lockfile.MaxBytes + 2*MaxPlanBytes
	MaxReviewBundleBytes  = maxReviewBundleReport + MaxCatalogBytes + MaxSignatureBytes +
		MaxPlanBytes + MaxSourceBundleBytes + (4 << 10)
	ReviewBundleSources = "candidate-sources.zip"
)

// ReviewBundle holds the evidence for a batch review. Trust and the original
// workspace contents remain with the person replaying it.
type ReviewBundle struct {
	Report    []byte
	Catalog   []byte
	Signature []byte
	Requests  []byte
	Sources   []byte
}

type reviewBundleMember struct {
	name  string
	limit int
	data  *[]byte
}

func (bundle *ReviewBundle) members() []reviewBundleMember {
	return []reviewBundleMember{
		{"review.json", maxReviewBundleReport, &bundle.Report},
		{"catalog.json", MaxCatalogBytes, &bundle.Catalog},
		{"signature.json", MaxSignatureBytes, &bundle.Signature},
		{"requests.json", MaxPlanBytes, &bundle.Requests},
		{ReviewBundleSources, MaxSourceBundleBytes, &bundle.Sources},
	}
}

func MarshalReviewBundle(ctx context.Context, bundle ReviewBundle) ([]byte, error) {
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, item := range bundle.members() {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if len(*item.data) == 0 || len(*item.data) > item.limit {
			return nil, fmt.Errorf("review bundle %s byte bound", item.name)
		}
		header := zip.FileHeader{Name: item.name, Method: zip.Store}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(&header)
		if err != nil {
			return nil, err
		}
		if _, err := entry.Write(*item.data); err != nil {
			return nil, err
		}
	}
	if err := writer.Close(); err != nil {
		return nil, err
	}
	return output.Bytes(), ctx.Err()
}

func ParseReviewBundle(data []byte) (ReviewBundle, error) {
	var bundle ReviewBundle
	members := bundle.members()
	if len(data) > MaxReviewBundleBytes {
		return ReviewBundle{}, fmt.Errorf("review bundle byte bound")
	}
	if err := admitArchiveDirectoryWithin(data, len(members)); err != nil {
		return ReviewBundle{}, fmt.Errorf("review bundle directory: %w", err)
	}
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return ReviewBundle{}, err
	}
	if len(reader.File) != len(members) {
		return ReviewBundle{}, fmt.Errorf("review bundle must contain exactly %d files", len(members))
	}
	for index, member := range members {
		entry := reader.File[index]
		if entry.Name != member.name || !entry.Mode().IsRegular() || entry.Method != zip.Store ||
			entry.UncompressedSize64 == 0 || entry.UncompressedSize64 > uint64(member.limit) {
			return ReviewBundle{}, fmt.Errorf("invalid review bundle entry for %s", member.name)
		}
		contents, err := readArchiveEntryWithin(entry, member.limit, member.limit)
		if err != nil {
			return ReviewBundle{}, fmt.Errorf("read review bundle entry %s: %w", member.name, err)
		}
		*member.data = contents
	}
	return bundle, nil
}
