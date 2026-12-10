package cli

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/cdriver"
	"github.com/0disoft/fairyc/internal/target"
)

type explicitTargetOptions struct {
	source            string
	additionalSources []string
	targetID          target.ID
	profile           cdriver.Profile
	output            string
}

func parseExplicitTargetOptions(command string, arguments []string) (explicitTargetOptions, error) {
	build := command == "build-target"
	if len(arguments) == 0 {
		values := "--target and --profile"
		if build {
			values = "--target, --profile, and --output"
		}
		return explicitTargetOptions{}, fmt.Errorf("experimental command %q expects one entry source file and explicit %s values", command, values)
	}
	options := explicitTargetOptions{source: arguments[0]}
	if options.source == "" || strings.HasPrefix(options.source, "-") {
		return explicitTargetOptions{}, fmt.Errorf("experimental command %q expects the source file before its flags", command)
	}
	flags := []flagDefinition{
		{Name: "--source", Kind: flagSlice},
		{Name: "--target", Kind: flagScalar},
		{Name: "--profile", Kind: flagScalar},
	}
	required := []string{"--target", "--profile"}
	if build {
		flags = append(flags, flagDefinition{Name: "--output", Kind: flagScalar})
		required = append(required, "--output")
	}
	_, err := parseCommandFlags(arguments[1:], flagSchema{
		Command: command, Experimental: true, Flags: flags, Required: required,
	}, func(flag, value string) error {
		switch flag {
		case "--source":
			return appendProgramSource(command, &options.additionalSources, value)
		case "--target":
			if target.ID(value) != target.X8664WindowsMSVC {
				return fmt.Errorf("experimental %s currently requires --target %s", command, target.X8664WindowsMSVC)
			}
			options.targetID = target.X8664WindowsMSVC
		case "--profile":
			switch value {
			case cdriver.LowProfile.Name:
				options.profile = cdriver.LowProfile
			case cdriver.OptimizedProfile.Name:
				options.profile = cdriver.OptimizedProfile
			default:
				return fmt.Errorf("experimental command %q requires --profile low or --profile optimized", command)
			}
		case "--output":
			normalized, err := validateBuildOutput(value)
			if err != nil {
				return err
			}
			if !strings.HasSuffix(strings.ToLower(normalized), ".exe") {
				return fmt.Errorf("experimental build-target Windows output must end with .exe")
			}
			options.output = normalized
		}
		return nil
	})
	if err != nil {
		return explicitTargetOptions{}, err
	}
	return options, nil
}
