package main

import (
	"encoding/xml"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fixtureReceipt() Receipt {
	base := Sample{Stage: "cold", Change: "none", Verified: true, Expected: "ok\n", Actual: "ok\n", WallMS: 1, Footprint: Footprint{Binary: 10, Intermediate: 5, Total: 15, Files: 2}}
	noop := base
	noop.Stage = "no-op"
	return Receipt{Schema: receiptSchema, Started: "2026-10-20T00:00:00Z", Finished: "2026-10-20T00:01:00Z", Commit: "test-fixture", Options: RunSettings{Languages: []string{"fairy"}, Profiles: []string{"dev"}, Workloads: []string{"tokenizer"}, Modules: 16, Repetitions: 1}, Cases: []Case{{ID: "test", Language: "fairy", Profile: "dev", Workload: "tokenizer", Repetition: 1, Status: "passed", Samples: []Sample{base, noop, {Stage: "clean", Change: "none", Footprint: Footprint{}}}}}}
}

func TestReportArtifactsAndEscaping(t *testing.T) {
	r := fixtureReceipt()
	r.Toolchains = []Toolchain{{Language: "fairy", Version: "<script>alert('x')</script>"}}
	r.Options.Languages = append(r.Options.Languages, "zig")
	r.Cases = append(r.Cases, Case{ID: "failure", Language: "zig", Profile: "dev", Workload: "tokenizer", Repetition: 1, Status: "unavailable", Reason: "<script>alert('x')</script>"})
	root := t.TempDir()
	if err := render(r, root); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"footprint", "growth", "summary"} {
		b, err := os.ReadFile(filepath.Join(root, name+".svg"))
		if err != nil {
			t.Fatal(err)
		}
		decoder := xml.NewDecoder(strings.NewReader(string(b)))
		for {
			_, err := decoder.Token()
			if err == io.EOF {
				break
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		if strings.Contains(string(b), "<script>") {
			t.Fatal("SVG text injection")
		}
		f, err := os.Open(filepath.Join(root, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
		if img.Bounds().Dx() != 2240 || img.Bounds().Dy() < 300 {
			t.Fatal("incorrect PNG dimensions")
		}
	}
	b, err := os.ReadFile(filepath.Join(root, "report.html"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(b), "<script>alert") || !strings.Contains(string(b), "&lt;script&gt;") {
		t.Fatal("HTML injection or missing failure reason")
	}
	if !strings.Contains(string(b), "data-language=") || !strings.Contains(string(b), "addEventListener") {
		t.Fatal("report filters missing")
	}
	if strings.Count(string(b), `<title id="chart-`) != 2 || strings.Count(string(b), `<desc id="chart-`) != 2 {
		t.Fatal("inline SVG titles must have distinct IDs")
	}
	if !strings.Contains(string(b), `data:image/png;base64,`) || strings.Contains(string(b), "ZgotmplZ") {
		t.Fatal("report branding must be embedded and safe for offline use")
	}
	for _, code := range supportedLocales {
		html, err := os.ReadFile(filepath.Join(root, artifactName("report.html", code)))
		if err != nil {
			t.Fatal(err)
		}
		for _, text := range []string{`lang="` + code + `"`, translator(code)("Build footprint"), `href="` + artifactName("summary.png", code) + `"`, `id="locale"`} {
			if !strings.Contains(string(html), text) {
				t.Errorf("%s: missing localized report content: %s", code, text)
			}
		}
		if strings.Contains(string(html), "<details") || strings.Count(string(html), `role="tab"`) != 6 || strings.Count(string(html), `role="tabpanel"`) != 6 {
			t.Errorf("%s: report must use six menu panels without disclosures", code)
		}
		for _, chart := range []string{"footprint.svg", "growth.svg"} {
			svg, err := os.ReadFile(filepath.Join(root, artifactName(chart, code)))
			if err != nil || len(svg) == 0 || !strings.Contains(string(html), string(svg)) {
				t.Fatalf("%s: embedded %s differs from export: %v", code, chart, err)
			}
		}
		for _, name := range []string{"summary.svg", "summary.png", "footprint.svg", "footprint.png", "growth.svg", "growth.png"} {
			if info, err := os.Stat(filepath.Join(root, artifactName(name, code))); err != nil || info.Size() == 0 {
				t.Fatalf("%s: missing artifact %s", code, name)
			}
		}
	}
}

func TestRejectMisleadingReceipts(t *testing.T) {
	r := fixtureReceipt()
	r.Cases[0].Samples[0].Footprint.Total = 999
	if err := validateReceipt(r); err == nil {
		t.Fatal("accepted bucket total mismatch")
	}
	r = fixtureReceipt()
	r.Cases[0].Samples[0].Actual = "wrong\n"
	if err := validateReceipt(r); err == nil {
		t.Fatal("accepted unverified output")
	}
	r = fixtureReceipt()
	r.Cases[0].Samples[1].Stage = "cold"
	if err := validateReceipt(r); err == nil {
		t.Fatal("accepted mislabeled no-op")
	}
	r = fixtureReceipt()
	r.Cases[0].Samples = r.Cases[0].Samples[:2]
	if err := validateReceipt(r); err == nil {
		t.Fatal("accepted missing clean")
	}
}

func TestSingleLocaleRender(t *testing.T) {
	root := t.TempDir()
	receipt := filepath.Join(root, "receipt.json")
	r := fixtureReceipt()
	r.Options.Workloads = []string{"file-search"}
	r.Cases[0].Workload = "file-search"
	if err := writeJSON(receipt, r); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(root, "report")
	if err := renderCLI([]string{"--input", receipt, "--output", output, "--locale", "ko"}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(output, "report.ko.html"))
	if err != nil || !strings.Contains(string(b), `<html lang="ko">`) || !strings.Contains(string(b), translator("ko")("Build footprint")) || strings.Contains(string(b), `id="locale"`) {
		t.Fatal("single-locale report must not link to missing language variants")
	}
	if !strings.Contains(string(b), translator("ko")("file-search")) || strings.Contains(string(b), "16 "+translator("ko")("modules")) {
		t.Fatal("file-search report must identify its workload without unrelated module counts")
	}
	if _, err := os.Stat(filepath.Join(output, "summary.png")); !os.IsNotExist(err) {
		t.Fatal("single-locale render unexpectedly generated English")
	}
	invalid := filepath.Join(root, "invalid")
	if err := renderCLI([]string{"--input", receipt, "--output", invalid, "--locale", "de"}); err == nil {
		t.Fatal("unsupported locale was accepted")
	}
	if _, err := os.Stat(invalid); !os.IsNotExist(err) {
		t.Fatal("unsupported locale created output")
	}
}

func TestRenderRejectsNoncanonicalMatrixEntries(t *testing.T) {
	for _, name := range []string{"c,rust", " c", "dev,release", "tokenizer,file-search"} {
		r := fixtureReceipt()
		switch name {
		case "dev,release":
			r.Options.Profiles[0], r.Cases[0].Profile = name, name
		case "tokenizer,file-search":
			r.Options.Workloads[0], r.Cases[0].Workload = name, name
		default:
			r.Options.Languages[0], r.Cases[0].Language = name, name
		}
		output := filepath.Join(t.TempDir(), "report")
		if err := renderLocales(r, output, []string{"en"}); err == nil {
			t.Fatalf("accepted %q", name)
		}
		if _, err := os.Stat(output); !os.IsNotExist(err) {
			t.Fatalf("created output for %q: %v", name, err)
		}
	}
}

func TestReceiptEditClassification(t *testing.T) {
	r := fixtureReceipt()
	r.Options.Edits = 6
	c := &r.Cases[0]
	clean := c.Samples[2]
	clean.Edit = r.Options.Edits
	c.Samples = c.Samples[:2]
	for i, kind := range []string{"private", "private", "private", "private", "public-interface", "private"} {
		sample := c.Samples[0]
		sample.Stage, sample.Edit, sample.Change = "edit", i+1, kind
		c.Samples = append(c.Samples, sample)
	}
	c.Samples = append(c.Samples, clean)
	if err := validateReceipt(r); err != nil {
		t.Fatal(err)
	}
	for edit, wrong := range map[int]string{4: "public-interface", 5: "private", 6: ""} {
		sample := &c.Samples[edit+1]
		original := sample.Change
		sample.Change = wrong
		if err := validateReceipt(r); err == nil {
			t.Fatalf("accepted edit %d as %q", edit, wrong)
		}
		sample.Change = original
	}
}

func TestReceiptInputLimit(t *testing.T) {
	const document = `{"commit":"abc"}`
	for _, tc := range []struct {
		input string
		limit int
		valid bool
	}{
		{document, len(document), true},
		{document + " \r\n", len(document) + 3, true},
		{document, len(document) - 1, false},
		{document + " ", len(document), false},
		{document + " \n{}", len(document) + 2, false},
		{document + " {}", len(document) + 3, false},
		{`{"unknown":1}`, 100, false},
	} {
		var r Receipt
		err := decodeReceipt(strings.NewReader(tc.input), int64(tc.limit), &r)
		if (err == nil) != tc.valid || tc.valid && r.Commit != "abc" {
			t.Fatalf("input %q, limit %d: commit %q, err %v", tc.input, tc.limit, r.Commit, err)
		}
	}
}

func TestGrowthChartUsesColdAndEditMedians(t *testing.T) {
	r := fixtureReceipt()
	base := r.Cases[0]
	r.Options.Repetitions = 2
	r.Options.Edits = 2
	r.Cases = nil
	for i, totals := range [][4]int64{{1, 90, 6, 3}, {3, 80, 2, 9}} {
		c := base
		c.ID = []string{"first", "second"}[i]
		c.Repetition = i + 1
		c.Samples = nil
		for j, total := range totals {
			sample := base.Samples[0]
			sample.Footprint = Footprint{Binary: total << 20, Total: total << 20}
			if j == 1 {
				sample.Stage = "no-op"
			}
			if j > 1 {
				sample.Stage, sample.Change, sample.Edit = "edit", "private", j-1
			}
			c.Samples = append(c.Samples, sample)
		}
		clean := base.Samples[2]
		clean.Edit = 2
		c.Samples = append(c.Samples, clean)
		r.Cases = append(r.Cases, c)
	}
	if err := validateReceipt(r); err != nil {
		t.Fatal(err)
	}
	for _, shape := range growthChart(r).Shapes {
		if shape.Kind == "line" && shape.Color == lineColors[0] {
			// The maximum is 6 MiB. The no-op samples do not contribute to the scale.
			if len(shape.Points) != 3 {
				t.Fatal(shape.Points)
			}
			top := shape.Points[2].Y
			for i, v := range []float64{2, 4, 6} {
				if delta := shape.Points[i].Y - top - (1-v/6)*220; delta < -1e-8 || delta > 1e-8 {
					t.Fatal(shape.Points)
				}
			}
			return
		}
	}
	t.Fatal("missing growth line")
}
