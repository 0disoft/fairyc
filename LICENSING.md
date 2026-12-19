# Fairy C licensing

The project-owned portions of Fairy C are licensed under the Apache License,
Version 2.0 ([LICENSE](LICENSE)) with the LLVM Exceptions
([LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION)), as approved by the project
owner on 2026-09-16 (Apache-2.0) and extended with `LLVM-exception` on
2026-12-20. SPDX identifier: `Apache-2.0 WITH LLVM-exception`.

This covers project-owned compiler code, runtime implementations, SDK sources,
tools, tests, examples and documentation unless a file has a different explicit
license or is identified as third-party material. Existing copyright ownership
and attribution remain with their respective holders; this declaration does not
claim ownership of third-party or contributor material beyond rights available
to the project. Third-party terms take precedence for their own material.

`LICENSE` intentionally remains the unmodified Apache-2.0 text so automated
license detectors and existing packaging checks stay compatible. The verbatim
SPDX `LLVM-exception` text lives in [LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION),
and the attribution summary lives in [NOTICE](NOTICE).

## Editor integrations

The project-owned editor adapters, TextMate grammar and generated editor
vocabulary, and Tree-sitter grammar live under `editors/` and remain licensed
under `Apache-2.0` (matching their package manifests and
`editors/vscode/LICENSE`). Nothing in this section changes the licenses of
third-party dependencies or claims copyright in third-party generated parser
support or runtime files.

## Third-party components

Preserve [NOTICE](NOTICE), [LICENSE](LICENSE),
[LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION),
[THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) and
[GO-LICENSE.txt](GO-LICENSE.txt) when distributing new compiler packages.
The TOML parser remains MIT-licensed. The Go runtime/standard library retain
their original terms; `Apache-2.0 WITH LLVM-exception` does not replace those
terms. Review additional toolchain/component notices when changing the build
or adding bundled software.

## Generated programs

Using Fairy C does not by itself license user-authored source under
`Apache-2.0 WITH LLVM-exception`. Under the LLVM Exceptions in
[LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION), project-owned runtime and SDK
portions embedded into an Object form as a result of compiling your source code
may be redistributed in that Object form without complying with Sections 4(a),
4(b), and 4(d) of Apache-2.0. Combining or linking compiled forms with
GPLv2-licensed software is also covered by the exact waiver text in
[LICENSE-LLVM-EXCEPTION](LICENSE-LLVM-EXCEPTION).

This exception applies only to project-owned portions covered by
`Apache-2.0 WITH LLVM-exception` and does not grant permission to strip
third-party notices. Compiler-only dependencies must not automatically be
described as dependencies of every generated program.

## Release status

License adoption is separate from release approval. Locally produced preview
candidate ZIPs are packaging rehearsals until the maintainer publishes an exact
artifact. Candidate naming does not add restrictions to the rights granted by
`LICENSE`, `LICENSE-LLVM-EXCEPTION`, or third-party licenses. Release identity,
supported-target checks, provenance/notice completeness and release ownership
must be recorded before publication.
