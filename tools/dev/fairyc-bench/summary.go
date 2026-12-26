package main

type summaryRow struct {
	Label, Project, Shared, Temp, Total  string
	ProjectWidth, SharedWidth, TempWidth float64
}

func summaryGroups(r Receipt) (string, []series, bool) {
	workload := r.Options.Workloads[0]
	for _, name := range r.Options.Workloads {
		if name == "many-modules" {
			workload = name
		}
	}
	filtered := r
	filtered.Options.Workloads = []string{workload}
	filtered.Cases = nil
	for _, c := range r.Cases {
		if c.Workload == workload && (c.Profile == "dev" || c.Profile == "small-dev") {
			filtered.Cases = append(filtered.Cases, c)
		}
	}
	development := len(filtered.Cases) > 0
	if !development {
		filtered.Cases = r.Cases
	}
	return workload, seriesFor(filtered, workload), development
}

type footprintSummary struct {
	language, profile, label   string
	project, shared, temporary float64
	chartTotal                 float64
}

func summarizeFootprints(groups []series) ([]footprintSummary, float64) {
	maximum := 1.0
	summaries := make([]footprintSummary, 0, len(groups))
	for _, g := range groups {
		var total, project, shared, temporary float64
		for _, c := range g.Cases {
			f := finalSample(c).Footprint
			total += float64(f.Total)
			project += float64(f.Total - f.SharedCache - f.Temporary)
			shared += float64(f.SharedCache)
			temporary += float64(f.Temporary)
		}
		n := float64(len(g.Cases))
		maximum = max(maximum, total/n)
		label := map[string]string{"fairy": "Fairy C", "zig": "Zig", "rust": "Rust", "c": "C"}[g.Language]
		// Charts divide the combined sum. HTML adds the individual means.
		summaries = append(summaries, footprintSummary{
			language: g.Language, profile: g.Profile, label: label,
			project: project / n, shared: shared / n, temporary: temporary / n,
			chartTotal: (project + shared + temporary) / n,
		})
	}
	return summaries, maximum
}

func reportSummary(r Receipt, locale string) (string, []summaryRow) {
	t := translator(locale)
	workload, groups, _ := summaryGroups(r)
	summaries, maximum := summarizeFootprints(groups)
	var rows []summaryRow
	for _, item := range summaries {
		project, shared, temporary := item.project, item.shared, item.temporary
		label := item.label
		if item.language == "rust" || item.profile != "dev" {
			label += " / " + t(item.profile)
		}
		rows = append(rows, summaryRow{Label: label, Project: bytesLabel(project), Shared: bytesLabel(shared), Temp: bytesLabel(temporary), Total: bytesLabel(project + shared + temporary), ProjectWidth: project / maximum * 100, SharedWidth: shared / maximum * 100, TempWidth: temporary / maximum * 100})
	}
	return t(workload), rows
}
