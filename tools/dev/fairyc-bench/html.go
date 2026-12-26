package main

import (
	"fmt"
	"html/template"
	"os"
	"strings"
)

type reportRow struct {
	Language, Profile, Workload, Status, Reason                                               string
	Repetition                                                                                int
	Cold, NoOp, Private, Public, Final, Project, Shared, Clean, Binary, Growth, Amplification string
	Files                                                                                     int
	Verified                                                                                  int
}
type reportView struct {
	Logo              template.URL
	Icons             map[string]template.HTML
	SummaryWorkload   string
	Date              string
	SummaryRows       []summaryRow
	HasTemp           bool
	ShowModules       bool
	HasDependencies   bool
	Receipt           Receipt
	Locale            string
	Locales           []reportLocale
	Commit            string
	Rows              []reportRow
	Footprint, Growth template.HTML
	Passed, Failed    int
}

type reportLocale struct{ Code, Name, URL string }

func renderHTML(r Receipt, path, locale string, locales []string) error {
	t := translator(locale)
	v := reportView{Receipt: r, Locale: locale, Date: strings.Split(r.Started, "T")[0], Commit: shortCommit(r), Footprint: template.HTML(footprintChart(r, locale).svg()), Growth: template.HTML(growthChart(r, locale).svg())}
	v.Logo, v.Icons = reportBrand()
	v.SummaryWorkload, v.SummaryRows = reportSummary(r, locale)
	workload, _, _ := summaryGroups(r)
	v.ShowModules = workload == "many-modules"
	for _, row := range v.SummaryRows {
		v.HasTemp = v.HasTemp || row.TempWidth > 0
	}
	for _, code := range locales {
		v.Locales = append(v.Locales, reportLocale{code, localeNames[code], artifactName("report.html", code)})
	}
	for _, c := range r.Cases {
		v.HasDependencies = v.HasDependencies || c.Workload == "rust-dependencies"
		row := reportRow{Language: c.Language, Profile: c.Profile, Workload: c.Workload, Repetition: c.Repetition, Status: c.Status, Reason: c.Reason, Cold: "-", NoOp: "-", Private: "-", Public: "-", Final: "-", Project: "-", Shared: "-", Clean: "-", Binary: "-", Growth: "-", Amplification: "-"}
		if c.Status == "passed" {
			v.Passed++
			cold := findSample(c, "cold", 0)
			last := finalSample(c)
			row.Cold = fmt.Sprintf("%.1f", cold.WallMS)
			row.NoOp = fmt.Sprintf("%.1f", findSample(c, "no-op", 0).WallMS)
			row.Final = bytesLabel(float64(last.Footprint.Total))
			row.Project = bytesLabel(float64(last.Footprint.Total - last.Footprint.SharedCache - last.Footprint.Temporary))
			row.Shared = bytesLabel(float64(last.Footprint.SharedCache))
			row.Binary = bytesLabel(float64(last.Footprint.Binary))
			row.Clean = bytesLabel(float64(findSample(c, "clean", 0).Footprint.Total))
			row.Growth = bytesLabel(float64(last.Footprint.Total - cold.Footprint.Total))
			row.Files = last.Footprint.Files
			row.Amplification = fmt.Sprintf("%.1fx", float64(last.Footprint.Total)/float64(max(int64(1), last.SourceBytes)))
			private, public := []float64{}, []float64{}
			for _, s := range c.Samples {
				if s.Verified {
					row.Verified++
				}
				if s.Stage == "edit" {
					if s.Change == "public-interface" {
						public = append(public, s.WallMS)
					} else {
						private = append(private, s.WallMS)
					}
				}
			}
			if len(private) > 0 {
				row.Private = fmt.Sprintf("%.1f", median(private))
			}
			if len(public) > 0 {
				row.Public = fmt.Sprintf("%.1f", median(public))
			}
		} else {
			v.Failed++
		}
		v.Rows = append(v.Rows, row)
	}
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	tmpl, err := template.New("report").Funcs(template.FuncMap{"t": t, "artifact": func(name string) string { return artifactName(name, locale) }}).Parse(reportTemplate)
	if err != nil {
		file.Close()
		return err
	}
	err = tmpl.Execute(file, v)
	closeErr := file.Close()
	if err != nil {
		return err
	}
	return closeErr
}

const reportTemplate = `<!doctype html>
<html lang="{{.Locale}}"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>{{t "Build footprint"}}</title>
<style>
:root{color-scheme:light;--ink:#172f39;--muted:#506775;--rule:#dae5e8;--mint:#07867e;--blue:#4e75c8;--amber:#b47125;font:16px/1.5 system-ui,"Noto Sans KR",sans-serif;color:var(--ink);font-variant-numeric:tabular-nums}
*{box-sizing:border-box}
body{margin:0}
button,select{font:inherit;color:inherit;cursor:pointer;border:0}
a{color:#076f69;text-decoration:none}
:focus-visible{outline:3px solid #3071bf;outline-offset:2px}
[hidden]{display:none!important}
.visually-hidden{position:absolute;width:1px;height:1px;overflow:hidden;clip-path:inset(50%);white-space:nowrap}
.main{height:100vh;height:100dvh;overflow:auto}
.content,.topbar{width:min(1200px,92%);margin:auto}
.topbar,.toolbar,.heading,.filters,.filters label,.export-button,.meta,.tabs{display:flex;align-items:center;flex-wrap:wrap}
.topbar,.heading{justify-content:space-between;gap:12px}
.topbar{min-height:80px;padding:12px 0;border-bottom:1px solid var(--rule)}
.brand-logo{display:block;width:136px;height:50px;object-fit:contain;object-position:left}
.toolbar{gap:12px;margin-left:auto;font-size:.9rem}
select,.export-button{min-height:40px;padding:0 14px;border-radius:7px;background:#eff4f5;font-weight:550}
select:hover{background:#e4edef}
.export-wrap{position:relative}
.export-button{gap:9px;background:#10655f;color:white}
.export-button:hover,.export-button[aria-expanded=true]{background:#094f4b}
.export-icon svg{display:block;width:17px;height:17px}
.export-menu{position:absolute;right:0;top:calc(100% + 6px);width:190px;padding:8px;z-index:6;background:white;box-shadow:0 4px 26px #18394326;border-radius:10px}
.export-scope,.export-menu a{display:block;padding:8px 12px}
.export-scope{color:var(--muted);font-size:.82rem}
.export-menu a:hover{background:#edf7f5}
.menu-rule{border-top:1px solid var(--rule)}
.heading{margin:34px 0 24px;align-items:baseline}
h1,h2,h3,p{margin:0}
h1{font-size:clamp(1.7rem,3.2vw,2.55rem);letter-spacing:-.04em;line-height:1.22}
.meta,.footnote,.filters,.run-status{font-size:.91rem;color:var(--muted)}
.meta{gap:4px 18px;margin-top:10px}
.run-status{color:#09675f;font-weight:600}
.has-failure,.failure{color:#9b3424}
.failure{background:#fff4ed;border-left:4px solid #bf5232;padding:14px 18px;overflow-wrap:anywhere}
.failure ul{margin:6px 0 0;padding-left:18px}
.tabs{position:sticky;top:0;z-index:4;gap:0 clamp(16px,3vw,44px);background:white;box-shadow:inset 0 -1px var(--rule)}
.nav-item{background:none;padding:13px 1px;color:var(--muted);font-weight:550}
.nav-item:hover{color:var(--ink)}
.nav-item[aria-selected=true]{color:#00675f;box-shadow:inset 0 -3px var(--mint);font-weight:700}
.panel{margin:28px 0 64px;min-width:0}
.panel h2{font-size:1.35rem;letter-spacing:-.02em}
.panel h3{margin:26px 0 8px;font-size:1.05rem}
.footnote{line-height:1.65;margin-bottom:20px;word-break:keep-all;overflow-wrap:anywhere}
.summary-table thead th.plot{text-align:left}
.footnote{margin-top:5px}
.scroll,.chart{overflow:auto;max-width:100%}
.chart svg{display:block;min-width:740px;width:100%;height:auto}
table{width:100%;border-spacing:0;font-size:.88rem}
th,td{padding:11px 13px;text-align:left;white-space:nowrap;border-bottom:1px solid var(--rule)}
th{background:#f0f5f6;font-weight:600}
td.reason{white-space:normal;min-width:18rem;overflow-wrap:anywhere}
.summary-table th,.summary-table td{white-space:normal;overflow-wrap:anywhere;vertical-align:middle}
.summary-table thead th{font-size:.87rem;color:#415d68;padding-block:14px}
.summary-table tr>:not(:first-child){text-align:right}
.summary-table tbody th,.summary-table td{background:white;padding-block:22px;font-size:1rem}
.summary-table tbody th{width:19%}
.summary-table .plot{width:32%}
.summary-table td:not(.plot){white-space:nowrap}
.summary-table .total{color:#09665e;font-weight:700;font-size:1.1rem}
.swatch{display:inline-block;width:.7em;height:.7em;margin-right:6px;border-radius:2px}
.project{background:var(--mint)}.shared{background:var(--blue)}.temp{background:var(--amber)}
.track{display:flex;height:16px;background:#ecf1f3;border-radius:3px;overflow:hidden}
.track span{flex:none}
tbody tr:hover>:is(th,td){background:#f5faf9}
.filters{gap:12px 24px;margin:20px 0}
.filters label{gap:9px;max-width:100%}
.filters select{min-width:0;color:var(--ink)}
#panel-measurements .scroll{max-height:65dvh}
#measurements{isolation:isolate}
#measurements th{position:sticky;top:0;z-index:2}
#measurements td:nth-child(n+6):not(.reason){text-align:right}
#measurements :is(th,td):first-child{position:sticky;left:0;z-index:1}
#measurements td:nth-child(-n+3){background:#f7fafa}
#measurements th:nth-child(-n+3){z-index:3}
@media(min-width:900px){
 #measurements :is(th,td):nth-child(2){position:sticky;left:var(--pin-profile,0px)}
 #measurements :is(th,td):nth-child(3){position:sticky;left:var(--pin-workload,0px);box-shadow:1px 0 var(--rule)}
}
pre{white-space:pre-wrap;overflow-wrap:anywhere;background:#f5f8f8;padding:16px;font-size:.84rem}
.notes{max-width:76ch;padding-left:22px;line-height:1.7}
.notes li{margin:14px 0}
@media(max-width:840px){
 .tabs{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:0}
 .nav-item{font-size:.87rem;padding:11px 2px;overflow-wrap:anywhere}
 .heading{margin:22px 0 12px}
 .meta{gap:3px 12px}
 .panel{margin-top:20px}
 .summary-table,.summary-table tbody{display:block}
 .summary-table thead{position:absolute;clip-path:inset(50%);width:1px;height:1px;overflow:hidden}
 .summary-table tbody tr{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px 12px;border-top:1px solid var(--rule);padding:16px 0;align-items:center}
 .summary-table tbody tr>*{padding:0;border:0;width:auto;background:none}
 .summary-table tbody th{font-size:1rem}
 .summary-table .plot{grid-area:2/1/3/-1;width:100%}
 .track{height:10px}
 .summary-table .part{display:flex;align-items:baseline;justify-content:space-between;gap:4px;grid-column:1/-1;font-size:.86rem;color:var(--muted)}
 .part .compact{white-space:normal;text-align:left}
 .summary-table .total{grid-area:1/2}
}
@media(min-width:841px){.compact{display:none}}
@media(max-width:520px){
 .topbar{min-height:64px;gap:6px}
 .brand-logo{width:94px;height:38px}
 .toolbar{font-size:.82rem;gap:6px}
 select,.export-button{padding:0 9px}
 .export-icon{display:none}
 .meta,.footnote,.run-status{font-size:.83rem}
 .filters label{width:100%;justify-content:space-between}
 .filters select{width:60%}
}
@media(max-height:460px){.tabs{position:static}}
</style></head><body>
<main class="main">
<header class="topbar"><a class="brand" href="#summary" aria-label="Fairy C"><img class="brand-logo" src="{{.Logo}}" alt="Fairy C"></a>
<div class="toolbar">
{{if gt (len .Locales) 1}}<label class="locale-picker"><span class="visually-hidden">{{t "Language"}}</span><select id="locale" aria-label="{{t "Language"}}" onchange="location.href=this.value+location.hash">{{range .Locales}}<option value="{{.URL}}" {{if eq .Code $.Locale}}selected{{end}}>{{.Name}}</option>{{end}}</select></label>{{end}}
<div class="export-wrap" id="export-wrap"><button type="button" class="export-button" id="export-button" aria-expanded="false" aria-controls="export-menu"><span class="export-icon" aria-hidden="true">{{index .Icons "download"}}</span><span>{{t "Export"}}</span></button><div class="export-menu" id="export-menu" role="menu" hidden><div id="chart-exports"><div class="export-scope" id="export-chart-name">{{t "Summary"}}</div><a href="{{artifact "summary.svg"}}" data-export="svg" role="menuitem">SVG</a><a href="{{artifact "summary.png"}}" data-export="png" role="menuitem">PNG</a><div class="menu-rule"></div></div><a href="receipt.json" role="menuitem">JSON</a></div></div>
</div></header>
<div class="content">
<div class="heading"><div><h1>{{t "Build footprint"}}</h1>
<p class="meta"><span>{{.Date}}</span><span>{{.Receipt.Host.OS}}/{{.Receipt.Host.Arch}}</span><span>{{t "%d source edits" .Receipt.Options.Edits}}</span><span>{{t "Runs: %d" .Receipt.Options.Repetitions}}</span></p></div>
<p class="run-status{{if .Failed}} has-failure{{end}}">{{t "Passed: %d" .Passed}}{{if .Failed}} · {{t "failed or unavailable"}} {{.Failed}}{{end}}</p></div>
<nav class="tabs" role="tablist" aria-orientation="horizontal" aria-label="{{t "Build footprint"}}">
<button type="button" class="nav-item" id="tab-summary" role="tab" aria-controls="panel-summary" aria-selected="true" tabindex="0" data-panel="panel-summary"><span class="nav-label">{{t "Summary"}}</span></button>
<button type="button" class="nav-item" id="tab-footprint" role="tab" aria-controls="panel-footprint" aria-selected="false" tabindex="-1" data-panel="panel-footprint"><span class="nav-label">{{t "Footprint"}}</span></button>
<button type="button" class="nav-item" id="tab-growth" role="tab" aria-controls="panel-growth" aria-selected="false" tabindex="-1" data-panel="panel-growth"><span class="nav-label">{{t "Growth"}}</span></button>
<button type="button" class="nav-item" id="tab-measurements" role="tab" aria-controls="panel-measurements" aria-selected="false" tabindex="-1" data-panel="panel-measurements"><span class="nav-label">{{t "Measurements"}}</span></button>
<button type="button" class="nav-item" id="tab-toolchains" role="tab" aria-controls="panel-toolchains" aria-selected="false" tabindex="-1" data-panel="panel-toolchains"><span class="nav-label">{{t "Toolchains"}}</span></button>
<button type="button" class="nav-item" id="tab-notes" role="tab" aria-controls="panel-notes" aria-selected="false" tabindex="-1" data-panel="panel-notes"><span class="nav-label">{{t "Notes"}}</span></button>
</nav>

{{if .Failed}}<section class="failure"><strong>{{.Failed}} {{t "failed or unavailable"}}</strong><ul>{{range .Rows}}{{if ne .Status "passed"}}<li><strong>{{.Language}} / {{.Profile}} / {{.Workload}}</strong> — {{t .Status}}: {{.Reason}}</li>{{end}}{{end}}</ul></section>{{end}}
<section id="panel-summary" role="tabpanel" tabindex="0" aria-labelledby="tab-summary" class="panel summary-panel">
<h2>{{if .ShowModules}}{{t "%d modules" .Receipt.Options.Modules}}{{else}}{{.SummaryWorkload}}{{end}}</h2>
<p class="footnote"><strong class="compact">{{t "Mean retained size"}} · </strong>{{t "Logical file sizes. Toolchains and peak usage excluded. Debug defaults differ."}}</p>
{{if .SummaryRows}}
<table class="summary-table" aria-labelledby="tab-summary">
<thead><tr><th scope="col">{{t "Language"}} / {{t "Profile"}}</th>
<th scope="col" class="plot">{{t "Mean retained size"}}</th>
<th scope="col"><span class="swatch project"></span>{{t "Project outputs/cache"}}</th><th scope="col"><span class="swatch shared"></span>{{t "Shared cache"}}</th>{{if .HasTemp}}<th scope="col"><span class="swatch temp"></span>{{t "Retained temp"}}</th>{{end}}
<th scope="col">{{t "End total"}}</th></tr></thead>
<tbody>{{range .SummaryRows}}<tr>
<th scope="row">{{.Label}}</th>
<td class="plot" aria-hidden="true"><div class="track"><span class="project" style="width:{{.ProjectWidth}}%"></span><span class="shared" style="width:{{.SharedWidth}}%"></span><span class="temp" style="width:{{.TempWidth}}%"></span></div></td>
<td class="part"><span class="compact" aria-hidden="true"><span class="swatch project"></span>{{t "Project outputs/cache"}}</span>{{.Project}}</td><td class="part"><span class="compact" aria-hidden="true"><span class="swatch shared"></span>{{t "Shared cache"}}</span>{{.Shared}}</td>{{if $.HasTemp}}<td class="part"><span class="compact" aria-hidden="true"><span class="swatch temp"></span>{{t "Retained temp"}}</span>{{.Temp}}</td>{{end}}
<td class="total">{{.Total}}</td>
</tr>{{end}}</tbody></table>
{{else}}<p>{{t "No passed measurements"}}</p>{{end}}
</section>
<section id="panel-footprint" role="tabpanel" tabindex="0" aria-labelledby="tab-footprint" class="panel chart" hidden>{{.Footprint}}</section>
<section id="panel-growth" role="tabpanel" tabindex="0" aria-labelledby="tab-growth" class="panel chart" hidden>{{.Growth}}</section>
<section id="panel-measurements" role="tabpanel" tabindex="0" aria-labelledby="tab-measurements" class="panel" hidden><h2>{{t "Measurements"}}</h2><p class="meta">{{t "Times in milliseconds. Totals are logical bytes."}}</p>
<div class="filters"><label>{{t "Language"}} <select id="language"><option value="">{{t "All"}}</option>{{range .Receipt.Options.Languages}}<option value="{{.}}">{{t .}}</option>{{end}}</select></label><label>{{t "Profile"}} <select id="profile"><option value="">{{t "All"}}</option>{{range .Receipt.Options.Profiles}}<option value="{{.}}">{{t .}}</option>{{end}}</select></label><label>{{t "Workload"}} <select id="workload"><option value="">{{t "All"}}</option>{{range .Receipt.Options.Workloads}}<option value="{{.}}">{{t .}}</option>{{end}}</select></label></div>
<p id="empty" role="status" hidden>{{t "No matching measurements"}}</p><div class="scroll"><table id="measurements"><thead><tr><th>{{t "Language"}}</th><th>{{t "Profile"}}</th><th>{{t "Workload"}}</th><th>{{t "Run"}}</th><th>{{t "Status"}}</th><th>{{t "Cold ms"}}</th><th>{{t "No-op ms"}}</th><th>{{t "Private edit ms"}}</th><th>{{t "Public edit ms"}}</th><th>{{t "End total"}}</th><th>{{t "Project outputs/cache"}}</th><th>{{t "Shared cache"}}</th><th>{{t "Growth"}}</th><th>{{t "Binary"}}</th><th>{{t "Total/source"}}</th><th>{{t "Files"}}</th><th>{{t "After clean"}}</th><th>{{t "Verified builds"}}</th><th>{{t "Reason"}}</th></tr></thead><tbody>
{{range .Rows}}<tr data-language="{{.Language}}" data-profile="{{.Profile}}" data-workload="{{.Workload}}"><td>{{.Language}}</td><td>{{t .Profile}}</td><td>{{t .Workload}}</td><td>{{.Repetition}}</td><td>{{t .Status}}</td><td>{{.Cold}}</td><td>{{.NoOp}}</td><td>{{.Private}}</td><td>{{.Public}}</td><td>{{.Final}}</td><td>{{.Project}}</td><td>{{.Shared}}</td><td>{{.Growth}}</td><td>{{.Binary}}</td><td>{{.Amplification}}</td><td>{{.Files}}</td><td>{{.Clean}}</td><td>{{.Verified}}</td><td class="reason">{{.Reason}}</td></tr>{{end}}</tbody></table></div></section>
<section id="panel-toolchains" role="tabpanel" tabindex="0" aria-labelledby="tab-toolchains" class="panel" hidden><h2>{{t "Toolchains"}}</h2>{{range .Receipt.Toolchains}}<h3>{{.Language}} — {{t .Status}}</h3><pre>{{.Version}}
{{.Backend}}
{{t "Executable"}}: {{.Executable}} ({{.ExecutableBytes}} {{t "bytes; not total install size"}})
SHA-256: {{.ExecutableHash}}
{{.Reason}}</pre>{{end}}
<h3>{{t "Installed toolchain files"}}</h3><p class="meta">{{t "Separate from build footprint. Shared installations appear once."}}</p><div class="scroll"><table><thead><tr><th>{{t "Installation"}}</th><th>{{t "Used by"}}</th><th>{{t "Logical bytes"}}</th><th>{{t "Files"}}</th><th>{{t "Status"}}</th><th>{{t "Scope"}}</th></tr></thead><tbody>{{range .Receipt.Installations}}<tr><td>{{.Name}}</td><td>{{.UsedBy}}</td><td>{{.Bytes}}</td><td>{{.Files}}</td><td>{{t .Status}} {{.Reason}}</td><td class="reason">{{.Scope}}</td></tr>{{end}}</tbody></table></div></section>
<section id="panel-notes" role="tabpanel" tabindex="0" aria-labelledby="tab-notes" class="panel" hidden><h2>{{t "Notes"}}</h2><ul class="notes"><li>{{t "Retained logical bytes include project outputs, caches, and the shared experiment cache. Toolchain installs and transient peak disk use are excluded."}}</li><li>{{if .HasDependencies}}{{t "Rust-only dependency workload. Downloads finish before timing; retained Cargo registry files are included in Shared cache."}}{{else}}{{t "The fixtures are small and synthetic, with no third-party dependencies."}}{{end}}</li><li>{{t "Development defaults differ by toolchain. Rust small-dev uses line-tables-only debug data and disables incremental builds."}}</li><li>{{t "Footprint bars are arithmetic means across repetitions; growth points are medians at each edit."}}</li></ul></section>
</div>
</main>
<script>
const tabs = Array.from(document.querySelectorAll('.tabs button'));
const panels = Array.from(document.querySelectorAll('.panel'));
const measurements = document.getElementById('measurements');
const identityHeaders = Array.from(measurements.tHead.rows[0].cells).slice(0, 3);
function pinMeasurementColumns() {
  const widths = identityHeaders.map(cell => cell.getBoundingClientRect().width);
  if (!widths[0]) return;
  measurements.style.setProperty('--pin-profile', widths[0] + 'px');
  measurements.style.setProperty('--pin-workload', (widths[0] + widths[1]) + 'px');
}
const identityResize = new ResizeObserver(pinMeasurementColumns);
for (const cell of identityHeaders) identityResize.observe(cell);
const exportWrap = document.getElementById('export-wrap');
const exportButton = document.getElementById('export-button');
const exportMenu = document.getElementById('export-menu');
const chartExports = document.getElementById('chart-exports');
const chartExportName = document.getElementById('export-chart-name');
const chartFiles = {
  summary: {svg: '{{artifact "summary.svg"}}', png: '{{artifact "summary.png"}}'},
  footprint: {svg: '{{artifact "footprint.svg"}}', png: '{{artifact "footprint.png"}}'},
  growth: {svg: '{{artifact "growth.svg"}}', png: '{{artifact "growth.png"}}'}
};
const chartLabels = {};
for (const tab of tabs) chartLabels[tab.dataset.panel.slice(6)] = tab.querySelector('.nav-label').textContent;
function panelName(value) {
  const name = value.replace(/^#/, '');
  return tabs.some(tab => tab.dataset.panel === 'panel-' + name) ? name : 'summary';
}
function updateExport(name) {
  const files = chartFiles[name];
  chartExports.hidden = !files;
  if (files) {
    chartExportName.textContent = chartLabels[name] || '';
    for (const link of chartExports.querySelectorAll('[data-export]')) link.href = files[link.dataset.export];
  }
}
function selectPanel(name, focus) {
  for (const tab of tabs) {
    const selected = tab.dataset.panel === 'panel-' + name;
    tab.setAttribute('aria-selected', selected ? 'true' : 'false');
    tab.tabIndex = selected ? 0 : -1;
    if (selected && focus) tab.focus();
  }
  for (const panel of panels) panel.hidden = panel.id !== 'panel-' + name;
  if (name === 'measurements') pinMeasurementColumns();
  document.querySelector('.main').scrollTop = 0;
  updateExport(name);
}
function activate(name, focus) {
  selectPanel(name, focus);
  if (location.hash !== '#' + name) location.hash = name;
}
function applyHash() {
  selectPanel(panelName(location.hash), false);
}
function setExportOpen(open) {
  exportMenu.hidden = !open;
  exportButton.setAttribute('aria-expanded', open ? 'true' : 'false');
}
tabs.forEach((tab, index) => {
  tab.addEventListener('click', () => activate(tab.dataset.panel.slice(6), false));
  tab.addEventListener('keydown', event => {
    let next = index;
    if (event.key === 'ArrowUp' || event.key === 'ArrowLeft') next = (index - 1 + tabs.length) % tabs.length;
    else if (event.key === 'ArrowDown' || event.key === 'ArrowRight') next = (index + 1) % tabs.length;
    else if (event.key === 'Home') next = 0;
    else if (event.key === 'End') next = tabs.length - 1;
    else return;
    event.preventDefault();
    activate(tabs[next].dataset.panel.slice(6), true);
  });
});
exportButton.addEventListener('click', event => {
  event.stopPropagation();
  setExportOpen(exportMenu.hidden);
});
document.addEventListener('click', event => {
  if (!exportWrap.contains(event.target)) setExportOpen(false);
});
document.addEventListener('keydown', event => {
  if (event.key === 'Escape' && !exportMenu.hidden) {
    setExportOpen(false);
    exportButton.focus();
  }
});
exportMenu.addEventListener('click', event => {
  if (event.target.closest('a')) setExportOpen(false);
});
window.addEventListener('hashchange', applyHash);
applyHash();
const filters = Array.from(document.querySelectorAll('.filters select'));
function filterMeasurements() {
  for (const row of measurements.tBodies[0].rows) {
    row.hidden = filters.some(el => el.value && row.dataset[el.id] !== el.value);
  }
  document.getElementById('empty').hidden = !!measurements.querySelector('tbody tr:not([hidden])');
}
for (const el of filters) el.addEventListener('change', filterMeasurements);
filterMeasurements();
</script>
</body></html>`
