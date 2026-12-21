# Fairy C v3.29.0 on Ubuntu AMD64 · 2026-12-22 KST

After edit 20, both current runs retained **498,119 bytes (486.4 KiB)**.
The executable accounts for 35,832 bytes and the shared cache for 462,287.
The [November result](../fairy-20261103/README.md) of 143,837 bytes used
Windows and MSVC. To compare revisions, we rebuilt that older commit on the
same Ubuntu machine as the current compiler.

## Native results

Each link opens the original receipt. Times are process wall milliseconds
for the build command alone, including driver startup. Each row uses a
fresh workspace and empty experiment caches. OS page caches were left intact.

| Run order | Cold | No change | Median of 20 edits | Edit 20 bytes | After clean bytes |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 [November source](before.json) | 263.592 | 177.325 | 268.165 | 37,833 | 7,377 |
| 2 [Current](after.json) | 744.424 | 111.538 | 651.141 | 498,119 | 462,287 |
| 3 [Current repeat](repeat-after.json) | 948.337 | 111.064 | 530.899 | 498,119 | 462,287 |
| 4 [November repeat](repeat-before.json) | 501.307 | 397.200 | 572.300 | 37,833 | 7,377 |

All 88 executions matched the expected output. Every fifth edit changes a
public interface. Other edits change a private function. Each row ends with
a clean operation that runs no executable. The maximum retained total in
each row equaled the edit 20 total. These are logical bytes after commands.
Peak disk use and installed toolchains are outside the measurement.

### Changes exceeding 10%

- **Storage** grew by 460,286 bytes (+1,216.6%). The executable grew from
  30,456 to 35,832 bytes (+17.7%). Shared cache growth accounts for 454,910
  bytes of the delta. The older build kept one runtime file. After clean,
  both current runs kept 21 files (243,181 bytes) of
  [final build evidence](../../../internal/cdriver/final_build.go) and 58
  [partition cache](../../../internal/cdriver/linux_partition_cache.go)
  files (219,106 bytes). The current total grew from 130,981 bytes at cold
  start as distinct revisions populated these stores. Compiler installation
  size separately rose from 23,945,477 to 35,190,846 bytes (+47.0%).
- **Cold latency** rose 182.4% and 89.2% against the corresponding old run.
  Cold builds populate both stores. The receipts do not isolate their CPU
  cost from compilation, linking or contention. Treat this as a repeatable
  cold-path regression signal pending phase profiling.
- **No-change latency** fell 37.1% and 72.0%. **Edit latency** rose 142.8%
  in the first comparison and fell 7.2% in the reverse comparison. Other
  workloads were active, with one-minute load averages of 9.90–11.19 on
  12 logical CPUs during the reverse pair. The edit result is inconclusive.
  Two sequences per revision cannot establish a stable latency distribution.

## Wasm compile and link cache

[Raw observations](wasm.jsonl) include all 124 invocations, ZIP hashes and
cache diagnostics. Pair zero contains one uncached build and the initial
cache miss per profile. The remaining 30 pairs alternate order. Every hit
made one SDK version probe, zero compile/link calls and one Node check.
All ZIPs for each profile matched byte for byte.

| Workspace | Fill ms | Uncached median ms | Hit median ms | Reduction | Hit count | Entry bytes |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| browser_scalar | 4,042.5 | 1,649.0 | 554.1 | 66.4% | 30/30 | 16,293 |
| brownie_runtime | 3,283.6 | 1,594.2 | 481.3 | 69.8% | 30/30 | 30,521 |

Warm reuse was 60/60. Including initial fills, 60/62 cache requests hit
(96.8%). The 62 cache-disabled controls are excluded. These rates apply to
unchanged inputs. Compared with the [prior local measurements](../../abi/wasm32-emscripten.md#local-measurement),
scalar hit latency rose from 408 to 554 ms (+35.8%) and uncached latency
rose from 1,266 to 1,649 ms (+30.2%). Both first fills also exceeded the
prior single observations by more than 10%. This is a timing signal under
different load conditions. Cache entries stayed the same size and no warm
link was repeated. The runtime hit median moved from 470 to 481 ms (+2.4%).

## Reproduction

Ubuntu 26.04.1 LTS, Intel Core i5-12450H, Go 1.27.1, GCC 15.2.0,
Node 26.15.1 and frozen Emscripten 3.1.69. Use clean checkouts of
`71d34364cfa1c1cfe33b8bdc262484332ba44535` and
`198530d270eaffbfbd6483c7bfb5dc6316b842d4`. The latter has the released
v3.29.0 compiler sources and a repaired benchmark manifest. Its generator
uses the bundled SDK revision (21) instead of the historical revision (20).
The workload uses the same input and 18 Fairy files in both versions.

Run in each checkout in table order with a different empty output path.

```sh
export GOMAXPROCS=5 GOMEMLIMIT=1800MiB GOFLAGS=-p=2 CGO_ENABLED=0
out=$(mktemp -d)/run
go run -mod=readonly ./tools/dev/fairyc-bench run --output "$out" \
  --languages fairy --profiles dev --workloads many-modules \
  --modules 16 --edits 20 --repetitions 1 --timeout 3m
cat "$out/receipt.json"
find "$out"/cases/*/state/shared/fairyc -type f -printf '%P %s\n'
```

For Wasm, save [the measurement script](wasm.mjs) outside the clean checkout.
From the current checkout after the first current native run, use the same
compiler with a [supported frozen SDK layout](../../abi/wasm32-emscripten.md).
The script creates a private cache and copies only the two example manifests
and source trees. It removes each output before the timed invocation, checks
ZIP equality after timing, and deletes its temporary workspace on exit.

```sh
node /path/to/wasm.mjs "$out/tooling/fairyc" > "$out/wasm.jsonl"
```
