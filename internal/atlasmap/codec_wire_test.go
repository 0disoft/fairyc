package atlasmap

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"testing"
)

func TestPartitionTransportCanonicalAndDetached(t *testing.T) {
	// Language 21 fixtures encoded with the pre-optimization encoder (0d96d956f^).
	for _, version := range []struct {
		name   string
		schema string
		encode func(Partition, uint64) ([]byte, error)
		digest string
	}{
		{"v1", LogicalSchema, Encode, "c44f3d925015f50548d3700bff346f8794a1749549e22fd04347ec5ec88d8059"},
		{"v2", LogicalSchemaV2, EncodeV2, "31f554c64d085411264e0285b316cb9e3eba6683e49fb1bf29ea15120b3b1b8d"},
		{"v3", LogicalSchemaV3, EncodeV3, "aa7845f5c83410a935172628e3e56ba8119fa46bbec97b67d1d1a68c55d59588"},
	} {
		t.Run(version.name, func(t *testing.T) {
			_, plans := planInputsFixture(t, 4, version.schema)
			if version.schema == LogicalSchemaV3 {
				workspace, result := loadAggregateMapWorkspace(t, true)
				var err error
				_, plans, err = PrepareWorkspaceV3(workspace, result, testCompilerBuild())
				if err != nil {
					t.Fatal(err)
				}
			}
			partition := plans[0]
			encoded, err := version.encode(partition, testMapLimit)
			if err != nil {
				t.Fatal(err)
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(encoded))
			if digest != version.digest {
				t.Fatalf("canonical bytes changed: digest=%s", digest)
			}
			document := documentFromPartition(partition)
			mutateTransportStrings(reflect.ValueOf(&document))
			after, err := version.encode(partition, testMapLimit)
			if err != nil || !bytes.Equal(encoded, after) {
				t.Fatalf("mutating transport changed the partition: %v", err)
			}
			// Also check the opposite direction without sharing the expected value.
			document = documentFromPartition(partition)
			before, err := json.Marshal(document)
			if err != nil {
				t.Fatal(err)
			}
			partition.data.header.PackageReferences[0].UID = "changed"
			if len(partition.data.header.Features) != 0 {
				partition.data.header.Features[0] = "changed"
			}
			for i := range partition.data.declarations {
				declaration := &partition.data.declarations[i]
				if len(declaration.TypeParameters) != 0 {
					declaration.TypeParameters[0] = "changed"
				}
			}
			after, err = json.Marshal(document)
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("mutating the partition changed transport: %v", err)
			}
		})
	}
}

// Exercise every nested string slice, including generic and cleanup metadata.
func mutateTransportStrings(value reflect.Value) {
	switch value.Kind() {
	case reflect.Pointer:
		if !value.IsNil() {
			mutateTransportStrings(value.Elem())
		}
	case reflect.Struct:
		for i := 0; i < value.NumField(); i++ {
			mutateTransportStrings(value.Field(i))
		}
	case reflect.Slice:
		for i := 0; i < value.Len(); i++ {
			mutateTransportStrings(value.Index(i))
		}
	case reflect.String:
		value.SetString(value.String() + "-changed")
	}
}
