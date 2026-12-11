# ADR 0565 – Native rebuild observation and whole-unit reuse

- Accepted on 2026-12-11

`fairyc build --timings` writes a versioned stderr record after publication
or after the build's failure diagnostics. Failure records identify the stage
and reason. The command contract defines the fields. Tool time is summed
across subprocess calls, including retries. Each host reports a combined
compile/link invocation as one stage when its driver performs both jobs.

The runtime, whole-unit and partition caches share the object-record layout,
validation dispatch, and conditional removal of rejected records. GCC, Clang
and MSVC retain their input identity and object validation in the native
driver. Observations contain cache outcomes and durations.

The Linux AMD64 optimized single-unit path admits generated input of at least
128 KiB when using the system GCC lane. It uses the existing bounded whole-unit
store policy (two records and 4 MiB total). The source, exact preprocessed
snapshot, effective environment, flags and compiler identity enter the key.
A hit restores a validated relocatable object. A miss compiles the snapshot
used to compute the key. The build links every time and retries a rejected
cached object with a fresh compile, subject to the existing cancellation rule.

The same cache key and store apply when explicit compile or link timeouts
are set. The explicit path compiles the runtime object for each build and
starts a separate link deadline when linking begins. Development builds,
small Linux units, and builds with Clang or custom GCC environments retain
their existing compilation policies. Windows retains its existing MSVC
whole-unit and partition policies.
See the [local build and edit baseline](../benchmarks/build-edit-baseline.md)
for the comparison procedure.
