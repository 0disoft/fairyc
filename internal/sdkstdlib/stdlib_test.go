package sdkstdlib

import (
	"slices"
	"strings"
	"testing"
)

func TestEmbeddedStandardLibraryIdentity(t *testing.T) {
	t.Parallel()
	if Version != "0.9.0" {
		t.Fatalf("Version = %q", Version)
	}
	if LanguageRevision != "fairyc-language/20" {
		t.Fatalf("LanguageRevision = %q", LanguageRevision)
	}
	definition, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if len(definition.Sources) != 7 || len(definition.Modules) != 7 {
		t.Fatalf("definition = %+v", definition)
	}
	paths := []string{
		definition.Sources[0].Path, definition.Sources[1].Path, definition.Sources[2].Path,
		definition.Sources[3].Path, definition.Sources[4].Path, definition.Sources[5].Path, definition.Sources[6].Path,
	}
	modules := []string{
		definition.Modules[0].Path, definition.Modules[1].Path, definition.Modules[2].Path,
		definition.Modules[3].Path, definition.Modules[4].Path, definition.Modules[5].Path, definition.Modules[6].Path,
	}
	if !slices.Equal(paths, []string{"std/alloc.fy", "std/bytes.fy", "std/fs.fy", "std/io.fy", "std/num.fy", "std/process.fy", "std/text.fy"}) ||
		!slices.Equal(modules, []string{"std::alloc", "std::bytes", "std::fs", "std::io", "std::num", "std::process", "std::text"}) {
		t.Fatalf("source paths = %v, modules = %v", paths, modules)
	}
	if !strings.HasPrefix(definition.SourceIdentity, SDKIdentity+";"+RuntimeABI+";fysrc1-sha256-") {
		t.Fatalf("source identity = %q", definition.SourceIdentity)
	}
	if identity, err := BundledSourceIdentity(); err != nil || identity != definition.SourceIdentity {
		t.Fatalf("identity-only SDK load = %q, %v; want %q", identity, err, definition.SourceIdentity)
	}
	var fileKindVariants []string
	var pathKindVariants []string
	createDirAllPublic := false
	removeDirAllPublic := false
	copyFileBytesPublic := false
	pathKindPublic := false
	pathKindPredicates := make(map[string]bool)
	seekFunctions := make(map[string]bool)
	readOnlyPublic := false
	setReadOnlyPublic := false
	hardLinkCountPublic := false
	allocatedSizePublic := false
	fileMetadataPublic := false
	metadataPublic := false
	hardLinkPublic := false
	appendBytePublic := false
	emptyBufferPublic := false
	equalBytesPublic := false
	compareBytesPublic := false
	asBytesPublic := false
	intoBufferPublic := false
	stderrScalarFunctions := make(map[string]bool)
	for _, source := range definition.Sources {
		if source.Path == "std/num.fy" {
			parsePublic := false
			for _, function := range source.Module.Functions {
				if function.Name == "parse_i64_decimal" {
					parsePublic = function.Public
				}
			}
			if !parsePublic {
				t.Fatal("decimal parser is not public")
			}
			var parseVariants []string
			for _, enumeration := range source.Module.Enums {
				if enumeration.Name != "ParseI64Error" {
					continue
				}
				if !enumeration.Public {
					t.Fatal("parse error is not public")
				}
				for _, variant := range enumeration.Variants {
					if len(variant.Fields) != 0 {
						t.Fatal("parse error has a payload")
					}
					parseVariants = append(parseVariants, variant.Name)
				}
			}
			if !slices.Equal(parseVariants, []string{"Empty", "InvalidDecimal", "OutOfRange"}) {
				t.Fatalf("parse error variants = %v", parseVariants)
			}
		}
		if source.Path == "std/bytes.fy" {
			for _, function := range source.Module.Functions {
				if function.Name == "equal" {
					equalBytesPublic = function.Public
				}
				if function.Name == "compare" {
					compareBytesPublic = function.Public
				}
				if function.Name == "append_byte" {
					appendBytePublic = function.Public
				}
				if function.Name == "empty" {
					emptyBufferPublic = function.Public
				}
			}
		}
		if source.Path == "std/text.fy" {
			for _, function := range source.Module.Functions {
				if function.Name == "as_bytes" {
					asBytesPublic = function.Public
				}
				if function.Name == "into_buffer" {
					intoBufferPublic = function.Public
				}
			}
		}
		if source.Path == "std/io.fy" {
			for _, function := range source.Module.Functions {
				switch function.Name {
				case "write_stderr_i32", "write_stderr_u32", "write_stderr_usize", "write_stderr_bool":
					stderrScalarFunctions[function.Name] = function.Public
				}
			}
		}
		if source.Path != "std/fs.fy" {
			continue
		}
		for _, structure := range source.Module.Structs {
			if structure.Name == "FileKind" {
				t.Fatal("FileKind remains a struct")
			}
			if structure.Name == "FileMetadata" {
				fileMetadataPublic = structure.Public
				fields := make([]string, 0, len(structure.Fields))
				for _, field := range structure.Fields {
					fields = append(fields, field.Name)
				}
				if !slices.Equal(fields, []string{"size", "allocated_size", "hard_link_count", "kind", "read_only"}) {
					t.Fatalf("FileMetadata fields = %v", fields)
				}
			}
		}
		for _, enumeration := range source.Module.Enums {
			switch enumeration.Name {
			case "FileKind":
				if !enumeration.Public {
					t.Fatal("FileKind enum is not public")
				}
				for _, variant := range enumeration.Variants {
					if len(variant.Fields) != 0 {
						t.Fatalf("FileKind variant %q has payload fields", variant.Name)
					}
					fileKindVariants = append(fileKindVariants, variant.Name)
				}
			case "PathKind":
				if !enumeration.Public {
					t.Fatal("PathKind enum is not public")
				}
				for _, variant := range enumeration.Variants {
					if len(variant.Fields) != 0 {
						t.Fatalf("PathKind variant %q has payload fields", variant.Name)
					}
					pathKindVariants = append(pathKindVariants, variant.Name)
				}
			}
		}
		for _, function := range source.Module.Functions {
			switch function.Name {
			case "seek_current", "seek_end":
				seekFunctions[function.Name] = function.Public
			}
			if function.Name == "create_dir_all" {
				createDirAllPublic = function.Public
			}
			if function.Name == "remove_dir_all" {
				removeDirAllPublic = function.Public
			}
			if function.Name == "copy_file_bytes" {
				copyFileBytesPublic = function.Public
			}
			if function.Name == "path_kind" {
				pathKindPublic = function.Public
			}
			if function.Name == "path_kind_is_file" || function.Name == "path_kind_is_directory" {
				pathKindPredicates[function.Name] = function.Public
			}
			if function.Name == "is_read_only" {
				readOnlyPublic = function.Public
			}
			if function.Name == "set_read_only" {
				setReadOnlyPublic = function.Public
			}
			if function.Name == "hard_link_count" {
				hardLinkCountPublic = function.Public
			}
			if function.Name == "allocated_size" {
				allocatedSizePublic = function.Public
			}
			if function.Name == "metadata" {
				metadataPublic = function.Public
			}
			if function.Name == "hard_link" {
				hardLinkPublic = function.Public
			}
		}
	}
	if !slices.Equal(fileKindVariants, []string{"Unknown", "Disk", "Character", "Pipe"}) {
		t.Fatalf("FileKind variants = %v", fileKindVariants)
	}
	if !slices.Equal(pathKindVariants, []string{"File", "Directory", "Other"}) {
		t.Fatalf("PathKind variants = %v", pathKindVariants)
	}
	if !createDirAllPublic {
		t.Fatal("std::fs::create_dir_all is not public")
	}
	if !removeDirAllPublic {
		t.Fatal("std::fs::remove_dir_all is not public")
	}
	if !copyFileBytesPublic {
		t.Fatal("std::fs::copy_file_bytes is not public")
	}
	if !pathKindPublic {
		t.Fatal("std::fs::path_kind is not public")
	}
	for _, name := range []string{"path_kind_is_file", "path_kind_is_directory"} {
		if !pathKindPredicates[name] {
			t.Errorf("std::fs::%s is not public", name)
		}
	}
	if !readOnlyPublic {
		t.Fatal("std::fs::is_read_only is not public")
	}
	if !setReadOnlyPublic {
		t.Fatal("std::fs::set_read_only is not public")
	}
	if !hardLinkCountPublic {
		t.Fatal("std::fs::hard_link_count is not public")
	}
	if !allocatedSizePublic {
		t.Fatal("std::fs::allocated_size is not public")
	}
	if !fileMetadataPublic {
		t.Fatal("std::fs::FileMetadata is not public")
	}
	if !metadataPublic {
		t.Fatal("std::fs::metadata is not public")
	}
	if !hardLinkPublic {
		t.Fatal("std::fs::hard_link is not public")
	}
	for _, name := range []string{"seek_current", "seek_end"} {
		if !seekFunctions[name] {
			t.Errorf("std::fs::%s is not public", name)
		}
	}
	if !compareBytesPublic {
		t.Fatal("byte comparison is not public")
	}
	if !equalBytesPublic {
		t.Fatal("std::bytes::equal is not public")
	}
	if !appendBytePublic {
		t.Fatal("std::bytes::append_byte is not public")
	}
	if !emptyBufferPublic {
		t.Fatal("std::bytes::empty is not public")
	}
	if !intoBufferPublic {
		t.Fatal("std::text::into_buffer is not public")
	}
	if !asBytesPublic {
		t.Fatal("std::text::as_bytes is not public")
	}
	for _, name := range []string{"write_stderr_i32", "write_stderr_u32", "write_stderr_usize", "write_stderr_bool"} {
		if !stderrScalarFunctions[name] {
			t.Errorf("std::io::%s is not public", name)
		}
	}
}

func TestRetainedSDKBundleDigests(t *testing.T) {
	for _, test := range []struct {
		version string
		name    string
		vector  bool
		digest  string
	}{
		{"0.0.0-stage0.88", "core", false, "fysrc1-sha256-347997e5738457c6b418309da97de16ed97f443c8e307eff1a959adaf092c5bb"},
		{"0.0.0-stage0.88", "vector", true, "fysrc1-sha256-ee0156e041827bbb4ef33ffb7a64096a432b2c61772d7376ef943bbf963e7121"},
		{"0.0.0-stage0.89", "core", false, "fysrc1-sha256-d48a993e6343050416ad172108afff68086b1c67d84258e5bb83007e8bfe2199"},
		{"0.0.0-stage0.89", "vector", true, "fysrc1-sha256-f836d252883081cd0c2ba832ee6113214895724c2d3df905cce3c37af028bb52"},
		{"0.0.0-stage0.90", "core", false, "fysrc1-sha256-c3bf55fdac1e9a0f6fee394d38fceb15e650b7ac207254ca07a361ac69a136c6"},
		{"0.0.0-stage0.90", "vector", true, "fysrc1-sha256-4634d0f420a99071ad3e1655264061ac159f654090e02857341abfda278f5b6a"},
		{"0.3.0", "core", false, "fysrc1-sha256-4172ab8fec88216e1fa8244535a8ba932f4613321a73d0c2e8e5d1886318c7c0"},
		{"0.3.0", "vector", true, "fysrc1-sha256-4215daee3c40f72f9fb0f359685a61fa11e1c1876ee5e423e0d19204b223fd97"},
		{"0.4.0", "core", false, "fysrc1-sha256-2c09e07a0142b004292ceeca9d71fbb8b58c83058f60411173188300180ec57d"},
		{"0.4.0", "vector", true, "fysrc1-sha256-3d8b363c53c33f9b0fe2460e117ecfa2fecf6aeecf54ff0dc43027736027afba"},
		{"0.5.0", "core", false, "fysrc1-sha256-e3244643dd67c2210e7639a7152f7151e31aadcf084580a3cb0be83ec3be0f64"},
		{"0.5.0", "vector", true, "fysrc1-sha256-d7d63611a98a90d63d11aaaaff55957ec3c5f6e953172402b13b647c8a2a288a"},
		{"0.6.0", "core", false, "fysrc1-sha256-a98b9ec18e6806dcda1ed0d367eee18afd345b103678be0f29fdf810a2c1054c"},
		{"0.6.0", "vector", true, "fysrc1-sha256-266d0b219b68c1e1c4591e7b0f71d924cfd1315a5967b198625b4afe3640031a"},
		{"0.7.0", "core", false, "fysrc1-sha256-a98b9ec18e6806dcda1ed0d367eee18afd345b103678be0f29fdf810a2c1054c"},
		{"0.7.0", "vector", true, "fysrc1-sha256-09ba4b2c944ba8c933a7fbde710737bfc270ab2f5d699cef9f9752482c1de6cc"},
		{"0.8.0", "core", false, "fysrc1-sha256-a98b9ec18e6806dcda1ed0d367eee18afd345b103678be0f29fdf810a2c1054c"},
		{"0.8.0", "vector", true, "fysrc1-sha256-09ba4b2c944ba8c933a7fbde710737bfc270ab2f5d699cef9f9752482c1de6cc"},
	} {
		t.Run(test.version+"/"+test.name, func(t *testing.T) {
			bundle, err := LoadVersion(test.version, test.vector)
			if err != nil || bundle.Digest.String() != test.digest {
				t.Fatalf("retained bundle digest = %s, %v; want %s", bundle.Digest, err, test.digest)
			}
		})
	}
}

func TestIndependentSDKVersionsReuseStage090SourceDigests(t *testing.T) {
	for _, vector := range []bool{false, true} {
		legacy, err := LoadVersion("0.0.0-stage0.90", vector)
		if err != nil {
			t.Fatal(err)
		}
		for _, version := range []string{"0.1.0", "0.2.0"} {
			bundle, err := LoadVersion(version, vector)
			if err != nil {
				t.Fatal(err)
			}
			if bundle.Digest != legacy.Digest || bundle.SourceIdentity != legacy.SourceIdentity {
				t.Errorf("SDK %s changed the stage0.90 source bytes: vector=%t, got %s, want %s", version, vector, bundle.Digest, legacy.Digest)
			}
		}
	}
}
