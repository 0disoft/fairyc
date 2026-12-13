package ast

import (
	"runtime"
	"slices"

	"github.com/0disoft/fairyc/internal/syntax"
	"github.com/0disoft/fairyc/internal/target"
)

func hostProfile() target.Spec {
	arch := map[string]string{"amd64": "x86_64", "arm64": "aarch64", "riscv64": "riscv64"}[runtime.GOARCH]
	env := map[string]string{"windows": "msvc", "linux": "gnu", "darwin": "apple"}[runtime.GOOS]
	id := target.ID(arch + "-" + runtime.GOOS + "-" + env)
	if runtime.GOOS == "darwin" {
		id = target.AArch64AppleDarwin
	}
	return target.Spec{ID: id, Architecture: arch, OperatingSystem: runtime.GOOS, Environment: env}
}

// LowerForTarget preserves the lossless syntax snapshot for another target.
// Each selection owns its node table. Original child slices remain immutable.
func LowerForTarget(tree *syntax.Tree, spec target.Spec) (*Module, error) {
	selected := *tree
	selected.Nodes = slices.Clone(tree.Nodes)
	for i := range selected.Nodes {
		n := &selected.Nodes[i]
		if n.Kind != syntax.KindBlock {
			continue
		}
		var statements []syntax.NodeID
		for j, child := range n.Children {
			branch, ok := selected.Node(child)
			if !ok || branch.Kind != syntax.KindWhen {
				if statements != nil {
					statements = append(statements, child)
				}
				continue
			}
			if statements == nil {
				statements = make([]syntax.NodeID, j, len(n.Children))
				copy(statements, n.Children[:j])
			}
			actual := spec.Architecture
			switch branch.Text {
			case "has":
				actual = map[string]string{"x86_64": "sse2", "aarch64": "neon", "riscv64": "rv64gc"}[spec.Architecture]
			case "os":
				actual = spec.OperatingSystem
			case "env":
				actual = spec.Environment
			}
			arm := 0
			if actual != branch.Cooked {
				arm = 1
			}
			if arm < len(branch.Children) {
				body, _ := selected.Node(branch.Children[arm])
				statements = append(statements, body.Children...)
			}
		}
		if statements != nil {
			n.Children = statements
		}
	}
	module, err := lowerSelected(&selected)
	if err == nil {
		module.TargetSyntax = tree
		module.TargetID = string(spec.ID)
	}
	return module, err
}
