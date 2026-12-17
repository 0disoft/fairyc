package main

import "testing"

func TestArtifactBytes(t *testing.T) {
	for kind, want := range map[string]string{
		"cleanup":  "b22533c40d07a5311556f3fd6d98aac95836e70332e8dd330e4a43fc7cd78149",
		"metadata": "e3b3dee54dfa317c043c18ab1dff6bbe74439f42dd6f4ad111de315023fa123b",
		"source":   "b2056ad173df9f45483038c4b78aeeef12c959ac227aa43d905b8e9434913f70",
		"state":    "5d7d46f013d9c8c182c5391b013e5748b533aa5dd70d8a7c3b685563116e2965",
		"identity": "2bfbd8448498fee25a5ac6f3d1431b7ee884d564b5af595a301c2210d8744345",
	} {
		var b wire
		if kind == "identity" {
			b = identity()
		} else {
			b, _ = encode(kind, "")
		}
		if digest(b) != want {
			t.Errorf("%s fixture changed", kind)
		}
	}
}
