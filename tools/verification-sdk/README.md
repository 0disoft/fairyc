# Fairy C native verification SDK

This developer kit replays the reviewed Brownie C 3.70.0 engine on
x86_64-linux-gnu. Use a trusted Linux host with Node 26, GCC (gcc and cc),
glibc development headers and GNU binutils. Allow several minutes for two
native compilations. The consumer needs no Go, Git, source checkout,
network access, installed Fairy compiler or fairyc-brownie executable.

Obtain the archive and manifest SHA-256 values through a trusted channel.
Check the **archive before extraction** because the verifier is inside it.
A checksum file from the same untrusted download cannot establish trust.
In a fresh directory with the archive and both trusted values set, run

```sh
printf '%s  verification-sdk.tar.gz\n' "$ARCHIVE_SHA256" | sha256sum --strict -c - &&
tar -xzf verification-sdk.tar.gz &&
node verification-sdk/tools/verification-sdk/verify.mjs "$MANIFEST_SHA256" ./run
```

Use an empty, private parent and a new run path outside the extracted
directory. Keep the kit unchanged during execution. The verifier checks
the manifest and file inventory, migrates a copy from language 21 to 24,
checks the two reviewed allocation effects, prepares the local release
lock and builds a locked shared library. It checks the ten versioned
exports, signed ranges, cell encodings, 6,150 native events and 33 public
tick vectors. A failure exits nonzero. Discard the failed work directory
and use a fresh path to retry.

Inspect run/effects.json, run/fairy.lock, run/build/libbrownie.so.5,
run/events and the final run/verification.json. The report records hashes
and native observations only. It grants no acceptance, performance,
reference, browser or independent operator status. This profile still
uses a reviewed ABI 5 bridge and pinned input descriptors. It cannot
build arbitrary host projects or substitute for the full review kit.

Fairy C license files are at the root. Brownie C notices and licenses
are under brownie/. The staged Brownie host.c and lanes.h contain Fairy C
changes from native-host.patch and native-lanes.patch. The migration
writes changes only in the run directory.
