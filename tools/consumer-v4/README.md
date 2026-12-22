# Linux amd64 consumer rehearsal

The producer runs `sh tools/consumer-v4/package.sh /absolute/new/path` on
a clean revision. Deliver fairyc-consumer-linux-amd64.tar.gz and convey
its SHA-256 independently. This is an unsigned development kit. It
contains the CLI, LSP, compiled boot probe, examples and checks. Never
substitute individual bindings, probes or compilers between kits.

The consumer verifies the archive against that digest, extracts into
an empty directory and runs from its root with no checkout, Go toolchain
or Git required. Use Node 26, GCC, unzip and GNU coreutils. Set NODE_PATH
to a location containing Playwright. External inputs are trusted local
tools and SDKs. Use absolute paths.

* Linux pool and diagnostics run independently. The LSP process reads
  the same source as check --json. Compare E7103 primary and related spans and the
  execution path from effects --json --trace. Recheck bad, good and bad
  overlays in one session before running the on-disk control.
* Chrome requires a graphical session, hardware WebGPU, Emscripten
  3.1.69, BROWNIE pointing at the Brownie web SDK and BROWNIE_SHA256
  pinning its build.json from a trusted source. Every served SDK asset
  must match the manifest. The browser opens briefly with experimental
  Vulkan enabled and serves only the allowlisted files on loopback.
  Two actual movement batches feed language 24 frame workers, FGP1
  instance data and WebGPU readback displayed on a canvas. Test rule
  overflow and frame rejection without publishing either failure.
* DAWN points at the Linux Dawn SDK with include and lib64. This lane
  replays the final committed packet through Vulkan. It depends on the
  browser run and cannot qualify a native game loop.
* QEMU RV64 needs Clang, ld.lld, llvm-objdump, qemu-system-riscv64
  and OPENSBI pointing at generic fw_dynamic.bin. x86 requires
  qemu-system-x86_64, xorriso, BIOS pointing at SeaBIOS and LIMINE
  pointing at the v12.12.0 binary directory. Set QEMU_DATA if needed.
  The polling sample repeats 100 times per mode. Interrupt and page
  fault probes are short checks. Timings are emulated ticks.

```sh
sha256sum --strict --check SHA256SUMS
node tools/consumer-v4/run.mjs /absolute/new/results
```

Archive report.json together with the output tree and exact kit.
Failure of a requested lane exits nonzero after recording other lanes.
A missing optional input yields not-run. A zero exit is only a local
smoke result. Do not promote the development kit based on this report.
Independent developer reproduction, physical board traces, Windows,
private model trials and full performance campaigns need separate
evidence. On regression, restore the entire last verified kit with its
matching external SDKs. Keep the failed report for comparison.

## Reviewing a candidate (4.10)

The consumer still writes `fairyc.consumer/v1`. A separate reviewer
checks a single immutable subject with [decision.mjs](decision.mjs).
The [decision schema](decision.schema.json) separates the eight local
observations from four external ones. The decision is always experimental.
A verified failed observation is still a failure. The command's exit code
indicates integrity of the records, never release authorization.

Use a trusted checkout of the verifier. For a Linux development rehearsal,
verify the archive digest received from the producer before extraction.
The 4.10 kit includes IDENTITY and REVISION in SHA256SUMS. Keep the 4.9
kit and its v1 results separate. Do not edit its manifest to qualify it.
An example with a new directory outside the kit follows.

```sh
kit=/absolute/path/to/extracted-kit
work=$(mktemp -d)
mkdir -p "$work/evidence/external"
node "$kit/tools/consumer-v4/run.mjs" "$work/evidence/local"
node tools/consumer-v4/decision.mjs --kit "$kit" "$work/evidence" --draft >"$work/review.json"
```

For a packaged release candidate, use `--release /path/to/transfer`
instead of `--kit "$kit"`. Run from the repository with linux.json and
windows.json created by [the release recorder](../release-candidate-record.mjs)
using --platform, both archives and both checksum sidecars together in
the transfer directory. The verifier combines the two original platform
records and rechecks their installation evidence. The evidence directory
in this mode contains only external/. A Linux kit cannot attest a Windows
executable. A released binary and a development binary from the same
commit have different identities.

### External observations

Each independent runner keeps one directory under external/ named
physicalBoard, independentOperator, agent or windows. Omit a directory
for a run that did not happen. Do not copy a local pass into another
lane. The platform names the compiler host, not the board. Record the
actual device model or independent environment in device.json. Include
firmware, driver and operator or model run identifiers where applicable.
Use non-sensitive identifiers. Preserve all three inputs before recording
an observation.

* device.json is a JSON object with platform and a nonempty device string.
  Use UTF-8, two-space JSON.stringify indentation, LF and one final newline.
* input.bin is the exact nonempty test input or a frozen bundle of inputs
  including the test plan and tool versions.
* run.log is the nonempty original run record, including observed binary
  hashes, test outcomes and raw samples. Never reuse a log between lanes.

After actually testing the specified subject, the operator can create
receipt.json with the following command. Use the observed lane, platform
and outcome (passed, failed or unsupported). The receipt records identities
and hashes. It does not run the test or infer its outcome.

```sh
node tools/consumer-v4/decision.mjs --kit "$kit" "$lane_dir" --observe "$lane" "$platform" "$outcome" >"$lane_dir/receipt.json"
```

### Approval boundary

Regenerate the draft after adding observations. Review the raw evidence
and the candidate, device, input and log hashes against independently
obtained expectations. A reviewer must authenticate the operator, confirm
the claimed outcome, and check the required coverage. Approve the exact
SHA-256 of the reviewed draft out of band. Never take the expected digest
from the submitting party or compute it from an unchecked new draft at
verification time. Hashes alone cannot establish operator independence.

```sh
node tools/consumer-v4/decision.mjs --kit "$kit" "$work/evidence" --verify "$APPROVED_REVIEW_SHA256" >"$work/decision.json"
```

This re-reads all evidence. Missing directories count as not-run only
in a new draft. Partial records, repeats, identity drift, modified files
and withdrawn approved results fail verification before any decision is
printed. Store the review, its approval and the raw directory with the
candidate. On failure restore the complete previous verified set including
bindings and SDKs. Keep the failed set separate for investigation.

## Portable host installation (4.11)

Use a separately trusted copy of the launcher and an independently
confirmed archive SHA-256. The launcher checks the archive, extracts
into a fresh temporary install, runs only those binaries and removes
the install on success or failure. Use a new absolute results directory.
No system PATH changes, repository checkout, Git or Go are needed by
the consumer. Keep results and the previous verified archive outside
the installation. To upgrade run the new archive in a fresh install.
To roll back rerun the previous archive with its own digest and SDKs.

On Ubuntu use the Linux prerequisites above and an executable temporary
filesystem. Set a fresh HOME and XDG cache for a clean-user rehearsal.
The consumer uses the existing login and system toolchain.

```sh
sh run-linux.sh "$archive" "$approved_sha" "$results"
```

On Windows x64 use PowerShell 7.4+, Node 26, tar.exe and an x64 Visual
Studio Developer shell with MSVC C11 and the Windows SDK. Make Playwright
available via NODE_PATH and install Chrome. Set DAWN to the unpacked
Dawn v20261218.113410 Windows Release SDK with include and lib directories.
Set DXC_BIN to the x64 folder containing dxcompiler.dll and dxil.dll
from DirectX Shader Compiler v1.10.2611. They are staged beside the
renderer during device creation and removed after the process exits.
Use the matching portable ZIP and launcher.

```powershell
./run-windows.ps1 -Archive $zip -SHA256 $approvedHash -Results $results
```

report.json records diagnostic parity, six AoS/SoA MSVC executions,
Chrome WebGPU and native D3D12 independently. A missing adapter is
not-run. A software adapter is not hardware evidence. The GPU probes
use the 64 x 64 fixture and do not certify the Brownie game loop.
There is no Windows pthread lane. Retain failure logs, first-run
manual interventions and the exact signed-off inputs for independent
review. A hosted CI run does not establish independent operator status.

Producers run package-windows.ps1 -OutputDirectory with a fresh absolute
directory on a clean Windows checkout. Frontend windows-full runs the
core, all CLI shards, four proof groups, native smoke and the portable
consumer. windows-consumer runs only the kit job. Obtain the ZIP,
checksum and report from the windows-consumer artifact. For the 4.10
review flow use the extracted Windows kit as --kit, with only external/
in the evidence directory. The operator supplies the actual report and
supporting trace as run.log under external/windows/. Report unavailable
devices separately and never approve unexecuted hardware checks.

## Independent two-sprite loop (4.15)

Use the extracted kit root. This opt-in rehearsal has its own report.
The existing consumer/v1 dawnReplay lane still replays a browser packet
and does not count as native execution.

For Linux amd64 set FAIRYC to the absolute path of the kit's bin/fairyc.
Set DAWN as above and provide an X11 display, Xlib headers and Vulkan.
BROWNIE_NATIVE must point to a trusted Brownie C 3.70.0 native ABI 5
SDK. Set BROWNIE_NATIVE_SHA256 to the independently obtained SHA-256
of its receipt.json. The runner checks the target, version, ABI, profile
and lib/libbrownie.so.5 against the receipt. At startup the binary checks
engine v1 and tick support before preparing the shared rule.

```sh
out=$(mktemp -d)
sh tools/consumer-v4/native.sh "$out/standalone"
(cd "$out/standalone" && ./game)
# For comparison also set BROWNIE and BROWNIE_SHA256 and install the
# Chrome lane prerequisites described above.
sh tools/consumer-v4/parity.sh "$out/pair"
cat "$out/pair/comparison.json"
```

The one-argument native.sh builds and verifies a native game without
Chrome, Playwright, Emscripten or the Brownie web package. Keep its
local SDK library with the executable. Use only your trusted SDK and
observe its redistribution terms. Running game without --verify presents
directly without reading pixels. The comparison script finishes native
execution first. It checks that the Linux and web SDKs identify the same
native library and compiler revision before opening Chrome.

Both hosts use scenario.mjs. Two independent snapshots produce x values
9 and 7 at Fuel 10 each. The native engine executes two requests through
bc5_engine_tick, then uses a two-worker Fairy frame. The web engine uses
grouped movement in a Worker and a Wasm frame pool. Each host fills its
own FGP1 instances. Native verification copies the submitted BGRA8
swap-chain textures before presentation and normalizes them to RGBA.
The web path reads RGBA8 into Canvas2D and checks the canvas. Compare
all 4,096 pixels per draw, both state rows, the first guest error
(row 1, code 6, offset 49, Fuel 9), the failed Fairy row (1, reason 6)
and the retained state. This fixed workload measures correctness only.

The conditional Win32/D3D12 build uses a serial Fairy batch because the
MSVC target has no pthread frame pool. It requires a matching Windows
x64 Brownie ABI 5 SDK. Linux shared objects and older Windows ABIs are
ineligible. The expected local layout is receipt.json with target
x86_64-windows-msvc and librarySha256 for bin/brownie.dll, include/
with the ABI 5 headers and lib/brownie.lib. This is an integration
requirement, not a claim that a Windows SDK has shipped. From a Developer
shell with FAIRYC, DAWN, DXC_BIN and the native SDK variables set, run
`node tools/consumer-v4/loop.mjs <fresh-directory>`. Compare with the
same scenario using `node tools/consumer-v4/loop.mjs <directory> <web.json>`.
Keep Windows execution unverified until a real SDK and device are available.
