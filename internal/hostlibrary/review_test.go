package hostlibrary

import "testing"

func TestHostReviewSeparatesEffectsAndRemovedSymbols(t *testing.T) {
	old := Review{Functions: []Signature{
		{Symbol: "a", Effects: []string{"host:before", "alloc"}, At: Location{File: "before.fy"}},
		{Symbol: "b", At: Location{File: "b.fy"}},
	}}
	current := Review{Functions: []Signature{{Symbol: "a", Effects: []string{"host:after"}, At: Location{File: "after.fy"}}}}
	current.compare(&old)
	if len(current.ABI) != 1 || current.ABI[0].Kind != "removed" || current.ABI[0].Symbol != "b" || current.ABI[0].At.File != "b.fy" {
		t.Fatal(current.ABI)
	}
	if len(current.Effects) != 3 || current.Effects[0].Effect != "host:after" || current.Effects[0].Kind != "added" || current.Effects[0].At.File != "after.fy" || current.Effects[1].Effect != "host:before" || current.Effects[1].Kind != "removed" || current.Effects[1].At.File != "before.fy" || current.Effects[2].Effect != "alloc" || current.Effects[2].Kind != "removed" {
		t.Fatal(current.Effects)
	}
}
