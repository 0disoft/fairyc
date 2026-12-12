package packagesource

import (
	"crypto/ed25519"
	"encoding/json"
	"fmt"

	"github.com/0disoft/fairyc/internal/projectmanifest"
)

const BundleTrustSchema = "fairyc.package-bundle-trust/v1"

type BundleSigner struct {
	ID        string   `json:"id"`
	PublicKey string   `json:"publicKey"`
	Revoked   *bool    `json:"revoked"`
	Packages  []string `json:"packages"`
}

// VerifyBundleSignature authenticates exact bytes before any bundle decoding.
// Distinct IDs cannot re-enable a revoked key or broaden its package scope.
func VerifyBundleSignature(policy, data, sig []byte) (BundleSigner, error) {
	var empty BundleSigner
	fields, err := boundedObject(policy, MaxTrustBytes, "schema", "keys")
	if err != nil {
		return empty, err
	}
	var schema string
	var entries []json.RawMessage
	if json.Unmarshal(fields["schema"], &schema) != nil || schema != BundleTrustSchema || json.Unmarshal(fields["keys"], &entries) != nil || len(entries) == 0 || len(entries) > 8 || len(sig) != ed25519.SignatureSize {
		return empty, fmt.Errorf("invalid bundle trust or signature")
	}
	ids, keys := map[string]bool{}, map[string]bool{}
	var signer BundleSigner
	for _, raw := range entries {
		if _, err := object(raw, "id", "publicKey", "revoked", "packages"); err != nil {
			return empty, err
		}
		var s BundleSigner
		if json.Unmarshal(raw, &s) != nil || s.Revoked == nil || !projectmanifest.ValidPackageName(s.ID) || len(s.ID) > 64 || ids[s.ID] || keys[s.PublicKey] || len(s.Packages) == 0 || len(s.Packages) > 256 {
			return empty, fmt.Errorf("invalid or duplicate bundle signer")
		}
		ids[s.ID], keys[s.PublicKey] = true, true
		seen := map[string]bool{}
		for _, uid := range s.Packages {
			if !projectmanifest.ValidPackageUID(uid) || seen[uid] {
				return empty, fmt.Errorf("invalid bundle package scope")
			}
			seen[uid] = true
		}
		key, err := canonicalHex(s.PublicKey, ed25519.PublicKeySize)
		if err != nil {
			return empty, err
		}
		if !*s.Revoked && ed25519.Verify(key, data, sig) {
			signer = s
		}
	}
	if signer.ID == "" {
		return empty, fmt.Errorf("untrusted, revoked or mismatched bundle signature")
	}
	return signer, nil
}
