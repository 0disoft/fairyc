# 0606 — Win32 starter language and native handle ownership

Decision for the v3.30 development cycle: retain `fairyc-language/21` for
`fairyc new --template win32`. The default console template remains on 23.
Existing projects require no edits. Changing only the language field breaks
the generated project.

## Evidence

[The generator](../../tools/win32starter/main.go) combines the desktop
template with the Win32 jobs and UI modules. [The embedded starter](../../internal/projectscaffold/win32.go)
replaces the manifest using [manifestBytes](../../internal/projectscaffold/scaffold.go).
Changing the [input receipt](../../internal/projectscaffold/assets/win32.inputs.json)
alone cannot change either the syntax or the resource contracts.

On Ubuntu with v3.29.0, a generated project passed `fairyc check` and all
four semantic tests. A manifest-only change to 23 rejected the explicit
module in application.fy. The 21 to 22 migration check stopped at that
file because the normalized syntax differed. A separate name-first draft
with explicit resource moves still failed the [language 23 boundary checks](../../internal/semantic/boundary.go).
The following reduced case isolates the cleanup failure independently
of the syntax converter. In an empty directory, run the following commands.

```sh
fairyc new probe --uid example.probe --template v3
cd probe
cat >src/reader.fy <<'FY'
@ffi_unchecked
@effects(filesystem) extern C job_reader_drop(context: *void)
@effects(filesystem) export resource Reader {
    handle: *void
    drop { unsafe{job_reader_drop(self.handle)} }
}
FY
fairyc check
```

Expected rejection includes `$drop$Reader reaches job_reader_drop: unchecked`.
An unsafe block permits the call but cannot prove resource cleanup.
The same issue affects Guard and Writer. Separately, the public
[window opener](../../templates/win32_desktop/src/ui.fy) and
[child lookup](../../modules/win32_ui/src/native_ui.fy) return raw pointers.
A child control depends on its parent and must not acquire independent
destruction rights.

## Conditions for switching

1. Review C ownership before declaring contracts. [Reader](../../modules/win32_jobs/native/reader.c)
   signals cancellation and releases the caller's reference without joining
   the worker. Guard closes its own file. [Writer](../../modules/win32_jobs/native/writer.c)
   requests completion and releases its reference. Prove each caller
   reference is consumed exactly once on success, failure and cancellation.
2. Wrap window ownership and bound control access to its lifetime. Cover
   initialization failure and normal exit in [application.fy](../../templates/win32_desktop/src/application.fy).
   Keep unchecked calls out of public safe functions and drop paths.
3. Port sources and tests together. Preserve the shared module snapshots
   used by Fairy Hash. Update both manifest writers and regenerate the ZIP
   and receipt with `go generate ./internal/projectscaffold`. Verify the
   extracted license, language and sources against their canonical inputs.
4. Require clean scaffold tests, generated-project check, locked tests,
   Windows x64 MSVC build, native verification and packaging before switching.
   If those gates fail, retain the complete language 21 bundle and writers
   together. Never downgrade an existing user's manifest automatically.
