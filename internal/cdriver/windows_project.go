package cdriver

import (
	"bytes"
	"context"
	"debug/pe"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/0disoft/fairyc/internal/pecoff"
	"github.com/0disoft/fairyc/internal/windowsbuild"
)

// BuildWindowsMSVCTargetParts consumes already generated private C transport.
// The caller owns frontend and packet validation. Each C file is compiled under
// the existing command deadline, followed by one separately bounded link.
// The shared header is written once; no source concatenation or frontend fallback
// occurs here. Failed compilation/linking returns no publishable image.
func BuildWindowsMSVCTargetParts(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string) (WindowsHostArtifact, error) {
	return BuildWindowsMSVCTargetPartsWithTimeout(toolchain, profile, header, literals, units, runtimeSource, commandTimeout)
}

// BuildWindowsMSVCTargetPartsWithTimeout applies the deadline separately to
// each compiler invocation and the final link; it does not change program execution.
func BuildWindowsMSVCTargetPartsWithTimeout(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string, timeout time.Duration) (WindowsHostArtifact, error) {
	return BuildWindowsMSVCTargetPartsWithStackReserve(toolchain, profile, header, literals, units, runtimeSource, timeout, 0)
}

// ValidateWindowsProjectStackReserve bounds a private compiler-host reservation.
// Zero retains the native linker's default. Commit size is never overridden.
func ValidateWindowsProjectStackReserve(reserve uint64) error {
	if reserve != 0 && (reserve < 65536 || reserve > 16*1024*1024 || reserve%65536 != 0) {
		return fmt.Errorf("project stack reserve must be zero or 64 KiB aligned in [64 KiB,16 MiB]")
	}
	return nil
}

// BuildWindowsMSVCTargetPartsWithStackReserve is for explicitly sized private
// compiler images; ordinary project builds use the zero-reservation wrapper.
func BuildWindowsMSVCTargetPartsWithStackReserve(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string, timeout time.Duration, reserve uint64) (WindowsHostArtifact, error) {
	return buildWindowsMSVCTargetParts(toolchain, profile, header, literals, units, runtimeSource, timeout, reserve, true, false, nil, NativeBuildControl{})
}

// BuildWindowsMSVCTargetPartsImageWithStackReserve builds the same private
// image as BuildWindowsMSVCTargetPartsWithStackReserve while inspecting each
// COFF object and releasing its bytes before the link. Publication callers that
// consume only Bytes keep one object resident at a time instead of the whole
// object set; the returned artifact has no Objects.
func BuildWindowsMSVCTargetPartsImageWithStackReserve(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string, timeout time.Duration, reserve uint64) (WindowsHostArtifact, error) {
	return buildWindowsMSVCTargetParts(toolchain, profile, header, literals, units, runtimeSource, timeout, reserve, false, false, nil, NativeBuildControl{})
}

// BuildWindowsMSVCCompilerHostPartsWithStackReserve consumes verified private
// compiler-host C with a separately bounded 8MiB header. Ordinary target builders
// retain their 2MiB header limit. All other source, stack, timeout, COFF and image
// policies are unchanged. Each object is inspected and released before linking;
// the result contains the image without retaining the complete object set.
// Compiler-host partitions use at most two concurrent CL commands; the runtime
// remains serial and ordinary target project builds retain serial compilation.
func BuildWindowsMSVCCompilerHostPartsWithStackReserve(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string, timeout time.Duration, reserve uint64) (WindowsHostArtifact, error) {
	return buildWindowsMSVCTargetParts(toolchain, profile, header, literals, units, runtimeSource, timeout, reserve, false, true, nil, NativeBuildControl{})
}

// maxProjectRetainedObjectBytes bounds the aggregate COFF bytes kept in
// WindowsHostArtifact.Objects, independently of the source transport limit.
const maxProjectRetainedObjectBytes = 256 << 20

// retainProjectObject appends one already inspected COFF object while the
// aggregate retained size stays inside the budget.
func retainProjectObject(objects []WindowsHostObject, retained int, object WindowsHostObject) ([]WindowsHostObject, int, error) {
	if retained < 0 || retained > maxProjectRetainedObjectBytes || len(object.Bytes) > maxProjectRetainedObjectBytes-retained {
		return objects, retained, fmt.Errorf("retained project objects exceed %d MiB; use the image-only project build", maxProjectRetainedObjectBytes>>20)
	}
	return append(objects, object), retained + len(object.Bytes), nil
}

func buildWindowsMSVCTargetParts(toolchain WindowsHostToolchain, profile Profile, header, literals string, units []string, runtimeSource string, timeout time.Duration, reserve uint64, retainObjects, compilerHost bool, application *windowsbuild.Project, control NativeBuildControl) (WindowsHostArtifact, error) {
	if err := ValidateWindowsProjectStackReserve(reserve); err != nil {
		return WindowsHostArtifact{}, err
	}
	if timeout <= 0 || timeout > 10*time.Minute {
		return WindowsHostArtifact{}, fmt.Errorf("MSVC project compile timeout must be in (0,10m]")
	}
	if err := control.validate(); err != nil {
		return WindowsHostArtifact{}, err
	}
	ctx := control.context()
	compileTimeout := buildTimeout(control.CompileTimeout, timeout)
	linkTimeout := buildTimeout(control.LinkTimeout, timeout)
	if runtime.GOOS != "windows" || runtime.GOARCH != "amd64" {
		return WindowsHostArtifact{}, fmt.Errorf("MSVC project build requires windows/amd64")
	}
	if toolchain.Name != "msvc" || toolchain.Path == "" || toolchain.Version == "" || len(toolchain.Environment) == 0 {
		return WindowsHostArtifact{}, fmt.Errorf("invalid resolved MSVC project toolchain")
	}
	if profile != LowProfile && profile != OptimizedProfile {
		return WindowsHostArtifact{}, fmt.Errorf("unsupported project C profile %q", profile.Name)
	}
	if err := validateWindowsProjectInputs(header, literals, units, runtimeSource, compilerHost); err != nil {
		return WindowsHostArtifact{}, err
	}
	directory, err := os.MkdirTemp("", "fairyc-msvc-project-")
	if err != nil {
		return WindowsHostArtifact{}, fmt.Errorf("create project build directory: %w", err)
	}
	defer os.RemoveAll(directory)
	// Windows TEMP can contain an 8.3 alias. Use the same long directory
	// spelling for compiler arguments, dependency reports and linker inputs.
	directory, err = filepath.EvalSymlinks(directory)
	if err != nil {
		return WindowsHostArtifact{}, fmt.Errorf("resolve project build directory: %w", err)
	}
	if err := os.WriteFile(filepath.Join(directory, "fy_project.h"), []byte(header), 0o600); err != nil {
		return WindowsHostArtifact{}, fmt.Errorf("write project C header: %w", err)
	}
	var capture *msvcCapture
	if control.Lock != nil {
		if compilerHost || retainObjects {
			return WindowsHostArtifact{}, fmt.Errorf("invalid MSVC lock mode")
		}
		for _, key := range []string{"CL", "_CL_", "LINK", "_LINK_", "LIBPATH"} {
			toolchain.Environment = replaceWindowsEnvironment(toolchain.Environment, key, "")
		}
		capture, err = control.Lock.beginMSVC(ctx, toolchain, directory, application != nil && len(application.RCInputs) > 0)
		if err != nil {
			return WindowsHostArtifact{}, err
		}
		if err := capture.add(ctx, "header", filepath.Join(directory, "fy_project.h")); err != nil {
			return WindowsHostArtifact{}, err
		}
	}
	var verified *verifiedNativeInputs
	if application != nil && application.Verified != nil {
		verified, err = stageVerifiedNativeInputs(directory, application.Root, "fy_project.h", application.Verified,
			filepath.SplitList(environmentValue(toolchain.Environment, "INCLUDE")))
		if err != nil {
			return WindowsHostArtifact{}, err
		}
	}
	sources := []windowsMSVCSource{{Name: "fy_literals.c", Contents: literals}}
	for index, unit := range units {
		sources = append(sources, windowsMSVCSource{Name: fmt.Sprintf("fy_unit_%d.c", index), Contents: unit})
	}
	sources = append(sources, windowsMSVCSource{Name: "fy_runtime.c", Contents: runtimeSource})
	if application != nil {
		if err := application.Config.Validate(); err != nil {
			return WindowsHostArtifact{}, err
		}
		for i, input := range application.CInputs {
			sources = append(sources, windowsMSVCSource{Name: fmt.Sprintf("fy_bridge_%d.c", i), Contents: string(input.Data)})
		}
	}
	optimization := "/Od"
	if profile == OptimizedProfile {
		optimization = "/O2"
	}
	objects := make([]WindowsHostObject, 0, len(sources))
	objectNames := make([]string, 0, len(sources))
	retainedBytes := 0
	var cache *windowsPartitionCache
	var stats *PartitionBuildStats
	if capture == nil && !retainObjects && application != nil && verified == nil && len(application.PrivateFunctions) != 0 {
		cache = newWindowsPartitionCache(toolchain, profile, directory, header, units, compileTimeout)
		if cache != nil {
			defer cache.close()
			stats = &PartitionBuildStats{Workers: 1, GeneratedObjectCompiles: len(units)}
		}
	}
	type cachedUnit struct {
		source, object string
		flags          []string
		record         windowsPartitionObject
	}
	var cached []cachedUnit
	flags := []string{"/nologo", "/std:c11", "/TC", "/MT", "/Brepro", optimization}
	displayNames := make(map[string]string)
	if application != nil {
		for i, input := range application.CInputs {
			displayNames[fmt.Sprintf("fy_bridge_%d.c", i)] = input.Name
		}
	}
	compile := func(sourceName, objectName string, extra []string) ([]byte, error) {
		sourcePath, objectPath := filepath.Join(directory, sourceName), filepath.Join(directory, objectName)
		args := append(append([]string{}, flags...), "/c", sourcePath, "/Fo:"+objectPath)
		args = append(args, extra...)
		report := sourcePath + ".deps.json"
		environment := toolchain.Environment
		if verified != nil || capture != nil {
			args = append(args, "/sourceDependencies", report)
			environment = replaceWindowsEnvironment(replaceWindowsEnvironment(environment, "CL", ""), "_CL_", "")
		}
		if capture != nil {
			capture.command(args)
			if err := capture.add(ctx, "source", sourcePath); err != nil {
				return nil, err
			}
		}
		displayName := sourceName
		if original := displayNames[sourceName]; original != "" {
			displayName = original
		}
		if err := runWindowsProjectCompileCommand(ctx, toolchain.Path, environment, directory, maxProcessOutput, compileTimeout, args...); err != nil {
			return nil, buildStep("compile project source", displayName, directory, err)
		}
		if verified != nil || capture != nil {
			includes, err := readMSVCReport(report, sourcePath)
			if err == nil && verified != nil {
				err = verified.checkHeaders(directory, includes)
			}
			if err != nil {
				return nil, fmt.Errorf("compile project source %s: %w", sourceName, err)
			}
			if capture != nil {
				for _, name := range includes {
					if err := capture.add(ctx, "include", name); err != nil {
						return nil, err
					}
				}
			}
		}
		contents, err := readArtifact(objectPath)
		if err != nil {
			return nil, fmt.Errorf("read project object %s: %w", objectName, err)
		}
		if err := inspectProjectObject(contents); err != nil {
			return nil, fmt.Errorf("inspect project object %s: %w", objectName, err)
		}
		return contents, nil
	}
	if compilerHost {
		objectNames, err = compileWindowsCompilerHostProject(ctx, toolchain, directory, sources, optimization, compileTimeout,
			windowsProjectCompileWorkers(min(runtime.GOMAXPROCS(0), runtime.NumCPU())))
		if err != nil {
			return WindowsHostArtifact{}, err
		}
	} else {
		for index, source := range sources {
			if err := ctx.Err(); err != nil {
				return WindowsHostArtifact{}, buildStep("compile project source", source.Name, directory, err)
			}
			sourcePath := filepath.Join(directory, source.Name)
			if err := os.WriteFile(sourcePath, []byte(source.Contents), 0o600); err != nil {
				return WindowsHostArtifact{}, fmt.Errorf("write project source %s: %w", source.Name, err)
			}
			objectName := strings.TrimSuffix(source.Name, ".c") + ".obj"
			// Candidate partitions retain their existing consumer flags. Stable
			// single-unit target builders keep their separate /W4 /WX policy.
			var extra []string
			if application != nil {
				bridge := index >= len(units)+2
				if verified == nil {
					extra = append(extra, "/I"+application.Root)
				} else if bridge {
					input := application.CInputs[index-len(units)-2]
					extra = append(extra, "/I"+filepath.Join(verified.local, filepath.Dir(filepath.FromSlash(input.Name))), "/I"+verified.local)
				}
				if bridge {
					extra = append(extra, "/W4", "/WX")
				}
			}
			if cache != nil {
				record, ok, err := cache.materialize(ctx, source, objectName, append(append([]string{}, flags...), extra...))
				if err != nil {
					return WindowsHostArtifact{}, err
				}
				if ok {
					cached = append(cached, cachedUnit{source.Name, objectName, extra, record})
					if record.reused {
						stats.GeneratedObjectHits++
						stats.GeneratedObjectCompiles--
					}
					objectNames = append(objectNames, objectName)
					continue
				}
			} else if strings.HasPrefix(source.Name, "fy_unit_") {
				observeNativeObject(ctx, "partition", "ineligible")
			}
			contents, err := compile(source.Name, objectName, extra)
			if err != nil {
				return WindowsHostArtifact{}, err
			}
			// The link consumes the files on disk, so an image-only build can let
			// each inspected object drop before the next compile starts.
			if retainObjects {
				objects, retainedBytes, err = retainProjectObject(objects, retainedBytes, WindowsHostObject{Name: objectName, Bytes: contents})
				if err != nil {
					return WindowsHostArtifact{}, fmt.Errorf("retain project object %s: %w", objectName, err)
				}
			}
			objectNames = append(objectNames, objectName)
		}
	}
	resources, err := compileWindowsApplicationResources(ctx, toolchain, directory, compileTimeout, application, verified)
	if err != nil {
		return WindowsHostArtifact{}, err
	}
	if capture != nil {
		for _, name := range resources {
			if err := capture.add(ctx, "resource", filepath.Join(directory, name)); err != nil {
				return WindowsHostArtifact{}, err
			}
		}
	}
	objectNames = append(objectNames, resources...)
	executable := filepath.Join(directory, "program.exe")
	linkErr := linkWindowsApplication(ctx, toolchain, directory, objectNames, linkTimeout, reserve, application, capture)
	if linkErr != nil && !buildInterrupted(linkErr) && len(cached) > 0 {
		// Retry exactly once with original C. Leave concurrent cache
		// generations untouched and remove rejected ones only after recovery.
		for _, unit := range cached {
			if unit.record.reused {
				observeNativeObject(ctx, "partition", "link_rejected")
			}
			if _, err := compile(unit.source, unit.object, unit.flags); err != nil {
				return WindowsHostArtifact{}, err
			}
			stats.GeneratedObjectCompiles++
		}
		linkErr = linkWindowsApplication(ctx, toolchain, directory, objectNames, linkTimeout, reserve, application, capture)
		if linkErr == nil {
			for _, unit := range cached {
				cache.discard(unit.record)
			}
		}
	}
	if linkErr != nil {
		return WindowsHostArtifact{}, linkErr
	}
	if capture != nil && control.Final != nil && control.Final.msvc == toolchain.Path {
		control.Final.captureMSVC(toolchain, capture, application)
	}
	contents, err := readArtifact(executable)
	if err != nil {
		return WindowsHostArtifact{}, fmt.Errorf("read project image: %w", err)
	}
	if _, err := pecoff.InspectExecutableSubsystem(contents, applicationSubsystem(application)); err != nil {
		return WindowsHostArtifact{}, fmt.Errorf("inspect project image: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return WindowsHostArtifact{}, buildStep("link", "project C", directory, err)
	}
	return WindowsHostArtifact{Bytes: contents, Objects: objects, Toolchain: toolchain, Profile: profile, ConsumerMode: C11ConsumerMode, PartitionBuild: stats}, nil
}

func linkWindowsMSVCProject(toolchain WindowsHostToolchain, directory string, objectNames []string, timeout time.Duration, reserve uint64) error {
	return linkWindowsApplication(context.Background(), toolchain, directory, objectNames, timeout, reserve, nil, nil)
}
func linkWindowsApplication(ctx context.Context, toolchain WindowsHostToolchain, directory string, objectNames []string, timeout time.Duration, reserve uint64, application *windowsbuild.Project, capture *msvcCapture) error {
	// Names are fixed ASCII basenames generated by the project builder. Relative
	// response-file entries avoid quoting and CreateProcess command-line growth.
	if err := os.WriteFile(filepath.Join(directory, "fy_objects.rsp"), []byte(strings.Join(objectNames, "\n")+"\n"), 0o600); err != nil {
		return fmt.Errorf("write project object response: %w", err)
	}
	arguments := []string{"/nologo", "/MT", "@fy_objects.rsp"}
	// Private bootstrap images must compare byte-for-byte across generations;
	// timestamp bytes are reproducible inputs, never removed by the comparator.
	arguments = append(arguments, "/Fe:program.exe", "/link", "/INCREMENTAL:NO", "/Brepro")
	if application != nil {
		arguments = append(arguments, application.Libraries...)
		arguments = append(arguments, "/MANIFEST:NO")
		if application.Subsystem == "windows" {
			arguments = append(arguments, "/SUBSYSTEM:WINDOWS", "/ENTRY:mainCRTStartup")
		}
	}
	if reserve != 0 {
		arguments = append(arguments, fmt.Sprintf("/STACK:%d", reserve))
	}
	environment, limit := toolchain.Environment, maxProcessOutput
	if capture != nil {
		arguments = append(arguments, "/LINKREPROFULLPATHRSP:"+msvcLinkReport, "/VERBOSE:LIB")
		environment = replaceWindowsEnvironment(environment, "VSLANG", "1033")
		limit = 1 << 20
		capture.command(objectNames)
		capture.command(arguments)
	}
	defer startNativeStep(ctx, "link")()
	trace, err := runWindowsBuildCommand(ctx, toolchain.Path, environment, directory, limit, timeout, arguments...)
	if err == nil && capture != nil {
		err = capture.finish(ctx, objectNames, trace)
	}
	return buildStep("link", "project C", directory, err)
}

func inspectProjectObject(contents []byte) error {
	if _, err := pecoff.InspectObject(contents); err == nil {
		return nil
	}
	// Literal-only and include-only units need not have a nonempty code
	// section. Keep the existing code-object verifier unchanged, and admit
	// only bounded AMD64 COFF files with no nonempty code in this fallback.
	if err := pecoff.VerifyObjectParserBudget(contents); err != nil {
		return err
	}
	object, err := pe.NewFile(bytes.NewReader(contents))
	if err != nil {
		return err
	}
	defer object.Close()
	if object.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || object.OptionalHeader != nil || len(object.Sections) == 0 || len(object.Sections) > 96 {
		return fmt.Errorf("invalid project data-only COFF header")
	}
	for _, section := range object.Sections {
		if section.Size != 0 && (section.Characteristics&0x20 != 0 || section.Characteristics&0x20000000 != 0) {
			return fmt.Errorf("project COFF code failed structural verification")
		}
		if section.Offset != 0 && uint64(section.Offset)+uint64(section.Size) > uint64(len(contents)) {
			return fmt.Errorf("project data-only COFF section exceeds object bytes")
		}
	}
	return nil
}
