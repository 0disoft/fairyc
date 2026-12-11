# ADR 0571 – Linux AMD64 shared CMake bundles

Extend [ADR 0566](0566-linux-amd64-shared-library-preview.md) with an
opt-in CMake target for the same C11 ABI v1 boundary. Share the existing
consumer target checks and naming rules with static packages. Publish
the verified SONAME and expose the dependency and symbol lists as target
properties. The consuming application owns its deployment layout.

Use a separate v2 shared receipt for the six-member ZIP. The verifier
regenerates both CMake members from the verified ELF and public interface
and compares exact bytes offline. Keep that rendering stable for v2.
The original four-member shared receipt and static schemas remain unchanged.
