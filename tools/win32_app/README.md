# Win32 app build tooling

Shared Go code lives in `internal/desktopapp`. It validates project identity, prepares RC resources, inspects Windows PE data, and builds and checks unsigned portable packages. Fairy Hash adds application-specific checks before publishing its ZIP and SHA-256 sidecar. From examples/win32_hash run `go run ./check release --compiler <fairyc.exe>`. Checksums detect changed bytes and do not authenticate a publisher.

Create a standalone app from any directory using the Go Stage 0 CLI:

```powershell
fairyc new my-tool --uid example.my-tool --template win32
cd my-tool
fairyc check
fairyc test --locked --file tests/domain.fy
fairyc build --locked --release
fairyc package --locked --json
```

Creation works without native build tools. On Windows x64 with MSVC/SDK, the
compiler-generated project builds and packages through `fairyc.desktop.json`
using the built-in Go implementation.
Edit `app.toml` after creation for custom branding. The default console starter
is unchanged; `--template console` selects it explicitly. Existing destinations
are refused. The generated project's files are embedded in `fairyc`, so the
compiler EXE can be copied alone; it needs no repository checkout at runtime.

The source template is `templates/win32_desktop/`. The generator bundles the
a snapshot of the existing minimal-example IME transport,
an editable app configuration, the default multi-resolution icon and license.
It also bundles `modules/win32_jobs`: copied-buffer async reader/writer transport,
Fairy job/progress/cancel policy and a pure policy test. The GUI file-read example
and `--scan FILE [--cancel-after BYTES]` CLI share that controller. The standalone
verifier runs 26 CLI cases including 9 read and 12 save cases. See the generated README for lifecycle,
retirement bounds and writer commit responsibilities. No Fairy callback runs on
a foreign worker thread; product chunk processing stays on the Fairy caller.
It refuses existing destinations and publishes only after settings/resources
are prepared. Generated projects own their snapshots; this is not an updater.
The CLI bundle is refreshed from these same canonical inputs with
`go generate ./internal/projectscaffold`.
Source/default/archive checksum tests reject stale bundle contents. The
repository helper is still available; it is not called by `fairyc new`.

To validate creation, an independent native build, extracted CLI/resources and
overwrite/invalid-setting rejection without interacting with the desktop:

```powershell
go run ./tools/verifydesktop --standalone --compiler C:\tools\fairyc.exe
go run ./tools/verifydesktop --embedded --compiler C:\tools\fairyc.exe
go run ./tools/verifydesktop --compiler C:\tools\fairyc.exe
```

No GUI, Narrator, clipboard, mouse, keyboard or monitor automation is run. New
native UI wiring needs a separate manual check; CLI receipts do not certify it.
The CLI verifier copies only the compiler to an external temporary directory,
creates with empty PATH, verifies invalid/existing-target rejection and console
compatibility, then checks/builds/packages the generated app with normal build
tools. The package CLI verifier also tests packaging with no Python or helpers
available to the compiler, then independently verifies the extracted app.
Canonical Hash worker snapshots are checked/refreshed using
`go run ./tools/win32sync --check` / `go run ./tools/win32sync`.

Shared `modules/win32_ui` sources are copied into generated apps alongside jobs.
`native_ui.fy` offers reusable control primitives; `window_metrics.fy` supplies
DPI scaling/capped centering/navigation. The native UI core shares window/child,
text, focus, DPI, icons and accessibility transport with Hash. Application-specific
IDs, layout/event/paint/IME/drop behavior remain local. GUI behavior is compiled
only; headless probes do not certify physical focus/DPI or screenreader speech.
