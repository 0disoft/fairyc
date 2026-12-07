#include "fairyc_exports.h"
#include "fairyc_exports.h"
#include <stdio.h>
#include <string.h>

_Static_assert(sizeof(struct FairyShortID) == 4, "short ID size");
_Static_assert(sizeof(struct FairyDigest) == 36, "digest size");
_Static_assert(offsetof(struct FairyDigest, generation) == 32, "generation offset");
_Static_assert(sizeof(struct FairyDigestEnvelope) == 40, "envelope size");
_Static_assert(_Alignof(struct FairyDigestEnvelope) == 4, "envelope alignment");
_Static_assert(offsetof(struct FairyDigestEnvelope, format) == 36, "format offset");

int main(void) {
    const struct FairyShortID original = {{0, UINT8_MAX, 19}, 11};
    const struct FairyShortID small = fairy_bytes_replace_kind(original, 75);
    if (memcmp(small.bytes, original.bytes, sizeof original.bytes) || small.kind != 75 || original.kind != 11) {
        return 1;
    }
    struct FairyDigest large = {{0}, UINT32_MAX};
    for (unsigned int i = 0; i < sizeof large.bytes; ++i) {
        large.bytes[i] = (uint8_t)(i * 17U);
    }
    const struct FairyDigestEnvelope result = fairy_bytes_wrap(large, UINT8_MAX);
    if (memcmp(result.digest.bytes, large.bytes, sizeof large.bytes) ||
        result.digest.generation != UINT32_MAX || result.format != UINT8_MAX) {
        return 2;
    }
    large.bytes[0] = 23;
    if (result.digest.bytes[0] != 0) {
        return 3;
    }
    puts("C ABI byte array consumer passed");
    return 0;
}
