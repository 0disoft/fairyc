#include "fairyc_exports.h"
#include "fairyc_exports.h"
#include <stdio.h>

_Static_assert(sizeof(struct FairyWords) == 8, "words size");
_Static_assert(sizeof(struct FairySmall) == 16, "small size");
_Static_assert(offsetof(struct FairySmall, count) == 8, "small count offset");
_Static_assert(sizeof(struct FairyEnvelope) == 32, "envelope size");
_Static_assert(_Alignof(struct FairyEnvelope) == 8, "envelope alignment");
_Static_assert(offsetof(struct FairyEnvelope, payload) == 8, "envelope payload offset");
_Static_assert(offsetof(struct FairyEnvelope, delta) == 24, "envelope delta offset");

int main(void) {
    const struct FairySmall small = {{0, 0}, INT64_MIN};
    const struct FairyWords words = {UINT32_MAX, 1};
    const struct FairySmall replaced = fairy_nested_replace_words(small, words);
    if (replaced.words.low != UINT32_MAX || replaced.words.high != 1 || replaced.count != INT64_MIN) {
        return 1;
    }
    const struct FairyEnvelope original = {0, small, INT32_MIN};
    const struct FairyEnvelope result = fairy_nested_wrap(original, replaced, UINT8_MAX);
    if (result.tag != UINT8_MAX || result.payload.words.low != UINT32_MAX ||
        result.payload.words.high != 1 || result.payload.count != INT64_MIN || result.delta != INT32_MIN) {
        return 2;
    }
    puts("C ABI nested record consumer passed");
    return 0;
}
