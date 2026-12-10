package packagesource

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"time"
)

type RegistryReleaseKit struct {
	Snapshot      GitSnapshot `json:"snapshot"`
	SourceArchive string      `json:"sourceArchive"`
	CatalogSHA256 string      `json:"catalogSha256"`
	Data          []byte      `json:"-"`
}

// PrepareRegistryRelease binds an immutable local Git snapshot to one unsigned
// registry catalog. The kit includes the exact bytes an external signer needs.
func PrepareRegistryRelease(ctx context.Context, repository, commit, url string, sequence uint64, expiry string, now time.Time) (RegistryReleaseKit, error) {
	if sequence == 0 {
		return RegistryReleaseKit{}, fmt.Errorf("registry sequence must be positive")
	}
	if err := validateRegistryExpiry(expiry, now); err != nil {
		return RegistryReleaseKit{}, err
	}
	snapshot, err := PrepareGitSnapshot(ctx, repository, commit)
	if err != nil {
		return RegistryReleaseKit{}, err
	}
	release := RegistryRelease{PackageUID: snapshot.PackageUID, Version: snapshot.Version, URL: url, SHA256: snapshot.SHA256}
	if err := validateRegistryRelease(release); err != nil {
		return RegistryReleaseKit{}, err
	}
	catalog, err := json.Marshal(RegistryCatalog{Schema: RegistryCatalogSchema, Sequence: sequence, Expires: expiry, Packages: []RegistryRelease{release}})
	if err != nil {
		return RegistryReleaseKit{}, err
	}
	if len(catalog) > MaxCatalogBytes {
		return RegistryReleaseKit{}, fmt.Errorf("catalog UTF-8 byte bound")
	}
	archiveName := "archives/" + snapshot.SHA256 + ".zip"
	var output bytes.Buffer
	writer := zip.NewWriter(&output)
	for _, member := range []struct {
		name string
		data []byte
	}{
		{archiveName, snapshot.Archive},
		{"catalog.json", catalog},
		{"catalog-signing.bin", append([]byte(RegistrySignatureDomain), catalog...)},
	} {
		if err := ctx.Err(); err != nil {
			return RegistryReleaseKit{}, err
		}
		header := zip.FileHeader{Name: member.name, Method: zip.Store}
		header.SetMode(0o644)
		entry, err := writer.CreateHeader(&header)
		if err != nil {
			return RegistryReleaseKit{}, err
		}
		if _, err := entry.Write(member.data); err != nil {
			return RegistryReleaseKit{}, err
		}
	}
	if err := writer.Close(); err != nil {
		return RegistryReleaseKit{}, err
	}
	snapshot.Archive = nil
	return RegistryReleaseKit{Snapshot: snapshot, SourceArchive: archiveName, CatalogSHA256: hash(catalog), Data: output.Bytes()}, ctx.Err()
}
