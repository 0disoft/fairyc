package packageartifact

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/0disoft/fairyc/internal/contractstatemir"
)

const (
	StableCompilationSchema  = "fairyc.stable-package-compilation/v1"
	StableCompilationVersion = "fairyc-stable-package-compilation/4"
)

var (
	ErrStableCompilationTooLarge = errors.New("stable package compilation artifact exceeds the caller byte limit")
	ErrStableCompilationEncoding = errors.New("stable package compilation artifact is not canonically encoded")
)

// StableCompilationArtifact binds one package's stable MIR and exact
// contract-state body payload without merging their independent schemas.
type StableCompilationArtifact struct {
	LocalOrder [][]int                                  `json:"localOrder,omitempty"`
	MIR        StableArtifact                           `json:"mir"`
	StateBody  contractstatemir.StableStateBodyArtifact `json:"stateBody"`
}

type stableCompilationEnvelope struct {
	Schema      string                    `json:"schema"`
	Version     string                    `json:"version"`
	Compilation StableCompilationArtifact `json:"compilation"`
}

// DescribeStableCompilationArtifact projects process-local MIR and binds it to
// one independently verified stable contract-state body.
func DescribeStableCompilationArtifact(artifact Artifact, stateBody contractstatemir.StableStateBodyArtifact, maxBytes uint64) (StableCompilationArtifact, error) {
	mirArtifact, err := DescribeStableArtifact(artifact, maxBytes)
	if err != nil {
		return StableCompilationArtifact{}, err
	}
	result := StableCompilationArtifact{MIR: mirArtifact, StateBody: stateBody}
	// DescribeStableArtifact has already validated MIR. Only the independent
	// state body and the shared coordinate remain unchecked at this boundary.
	if err := validateStableCompilationStateBody(result); err != nil {
		return StableCompilationArtifact{}, err
	}
	return result, nil
}

// ValidateStableCompilationArtifact independently validates both payloads and
// requires one exact stable package-coordinate owner.
func ValidateStableCompilationArtifact(artifact StableCompilationArtifact) error {
	if err := ValidateStableArtifact(artifact.MIR); err != nil {
		return fmt.Errorf("stable compilation MIR: %w", err)
	}
	return validateStableCompilationStateBody(artifact)
}

func validateStableCompilationStateBody(artifact StableCompilationArtifact) error {
	if len(artifact.LocalOrder) != 0 {
		if len(artifact.LocalOrder) != len(artifact.MIR.Functions) {
			return fmt.Errorf("invalid function order count")
		}
		for i, order := range artifact.LocalOrder {
			if uint64(len(order)) != artifact.MIR.Functions[i].LocalCount {
				return fmt.Errorf("invalid local order count")
			}
		}
	}
	if err := contractstatemir.ValidateStableStateBody(artifact.StateBody); err != nil {
		return fmt.Errorf("stable compilation contract-state body: %w", err)
	}
	if artifact.MIR.Coordinate != artifact.StateBody.Package {
		return fmt.Errorf("stable compilation MIR and contract-state body have different package coordinates")
	}
	return nil
}

// EncodeStableCompilationArtifact returns canonical exact-version JSON under
// a mandatory caller limit.
func EncodeStableCompilationArtifact(artifact StableCompilationArtifact, maxBytes uint64) ([]byte, error) {
	if maxBytes == 0 {
		return nil, fmt.Errorf("stable package compilation artifact byte limit must be positive")
	}
	if err := ValidateStableCompilationArtifact(artifact); err != nil {
		return nil, err
	}
	return marshalStableCompilationArtifact(artifact, maxBytes)
}

// marshalStableCompilationArtifact requires semantic validation and a positive
// byte limit from its caller. Decoding and cache projection perform both checks
// before calling it; public encoding validates arbitrary caller-owned artifacts.
func marshalStableCompilationArtifact(artifact StableCompilationArtifact, maxBytes uint64) ([]byte, error) {
	envelope := stableCompilationEnvelope{Schema: StableCompilationSchema, Version: StableCompilationVersion, Compilation: artifact}
	tooLarge, err := stableJSONExceedsLimit(envelope, maxBytes)
	if err != nil {
		return nil, fmt.Errorf("encode stable package compilation artifact: %w", err)
	}
	if tooLarge {
		if err := stableJSONOperationError(artifact.MIR.Functions); err != nil {
			return nil, fmt.Errorf("encode stable package compilation artifact: %w", err)
		}
		return nil, ErrStableCompilationTooLarge
	}
	encoded, err := json.Marshal(envelope)
	if err != nil {
		return nil, fmt.Errorf("encode stable package compilation artifact: %w", err)
	}
	if uint64(len(encoded)) > maxBytes {
		return nil, ErrStableCompilationTooLarge
	}
	return encoded, nil
}

// DecodeStableCompilationArtifact enforces caller bounds, exact versions,
// strict fields, canonical JSON, and both nested semantic validators.
func DecodeStableCompilationArtifact(encoded []byte, maxBytes uint64) (StableCompilationArtifact, error) {
	if maxBytes == 0 {
		return StableCompilationArtifact{}, fmt.Errorf("stable package compilation artifact byte limit must be positive")
	}
	if len(encoded) == 0 {
		return StableCompilationArtifact{}, fmt.Errorf("stable package compilation artifact is empty")
	}
	if uint64(len(encoded)) > maxBytes {
		return StableCompilationArtifact{}, ErrStableCompilationTooLarge
	}
	var envelope stableCompilationEnvelope
	// The canonical comparison below rejects unknown fields, duplicate fields,
	// alternate spellings and extra bytes. Decode directly from the bounded
	// input so a hit needs no streaming input buffer.
	if err := json.Unmarshal(encoded, &envelope); err != nil {
		return StableCompilationArtifact{}, stableCompilationDecodeError(encoded, err)
	}
	if envelope.Schema != StableCompilationSchema || envelope.Version != StableCompilationVersion {
		return StableCompilationArtifact{}, stableCompilationDecodeError(encoded, fmt.Errorf("stable package compilation artifact schema or version is incompatible"))
	}
	if err := ValidateStableCompilationArtifact(envelope.Compilation); err != nil {
		return StableCompilationArtifact{}, stableCompilationDecodeError(encoded, fmt.Errorf("verify decoded stable package compilation artifact: %w", err))
	}
	canonical, err := marshalStableCompilationArtifact(envelope.Compilation, maxBytes)
	if err != nil {
		return StableCompilationArtifact{}, stableCompilationDecodeError(encoded, err)
	}
	if !bytes.Equal(encoded, canonical) {
		return StableCompilationArtifact{}, stableCompilationDecodeError(encoded, ErrStableCompilationEncoding)
	}
	return envelope.Compilation, nil
}

// Preserve strict-field and trailing-value errors on the rejected-input path.
func stableCompilationDecodeError(encoded []byte, fallback error) error {
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.DisallowUnknownFields()
	var envelope stableCompilationEnvelope
	if err := decoder.Decode(&envelope); err != nil {
		return fmt.Errorf("decode stable package compilation artifact: %w", err)
	}
	if hasTrailingJSON(encoded, decoder) {
		return fmt.Errorf("decode stable package compilation artifact: trailing JSON value or invalid data")
	}
	return fallback
}
