package sdkstdlib

const VectorCandidateIdentity = "fairyc-sdk-vector-candidate/0"

// LoadVectorCandidate retains an explicit, separately identified test lane.
func LoadVectorCandidate() (Definition, error) {
	definition, err := LoadVector()
	if err != nil {
		return Definition{}, err
	}
	definition.SourceIdentity = SourceIdentity(VectorCandidateIdentity, RuntimeABI, definition.Digest)
	return definition, nil
}

// LoadVector adds the on-demand std::vec module to the core SDK. The loader
// selects this exact bundle only when a resolved source imports std::vec.
func LoadVector() (Definition, error) {
	return LoadVersion(Version, true)
}
