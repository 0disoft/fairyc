# ADR 0563 – Built-in Win32 packaging for new starters

- Accepted on 2026-12-11
- Extends [ADR 0554](0554-win32-package-cli.md)

New compiler-generated Win32 starters include a root `fairy.desktop.json` with
`{"schema":"fairyc.desktop-tools/v1"}`. It selects built-in resource preparation
and portable ZIP packaging in `fairyc build` and `fairyc package`. Markerless
projects continue to use the project-owned Python helpers. An invalid marker
fails preflight. The standalone Python generator continues to create the
legacy layout.

The built-in path prepares `native/app.rc` from `app.toml` and `fairy.toml` and
checks the release image and its PE resources without starting it. Its ZIP
contains the built EXE, instructions, license and member checksums. The command
reopens the ZIP bytes and validates every member before replacing the local
archive and SHA-256 sidecar. MSVC and the Windows SDK remain required.

The flags, output paths, exit categories and `fairyc.package-report/v1` remain
the same. The built-in path validates the image and archive. Projects can run
the bundled Python checks separately to exercise the example's headless CLI
or use the markerless workflow when a project relies on custom helpers.
