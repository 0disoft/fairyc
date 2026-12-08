#include "fairyc_exports.h"
#include <stdio.h>
#include <string.h>

_Static_assert(sizeof(struct FairyWords) == 8, "words size");
_Static_assert(_Alignof(struct FairyWords) == 2, "words alignment");
_Static_assert(offsetof(struct FairyWords, marker) == 6, "marker offset");
_Static_assert(sizeof(struct FairyReadings) == 16, "readings size");
_Static_assert(_Alignof(struct FairyReadings) == 4, "readings alignment");
_Static_assert(offsetof(struct FairyReadings, flags) == 12, "flags offset");
_Static_assert(sizeof(struct FairyBatch) == 28, "batch size");
_Static_assert(_Alignof(struct FairyBatch) == 4, "batch alignment");
_Static_assert(offsetof(struct FairyBatch, words) == 16, "words offset");
_Static_assert(offsetof(struct FairyBatch, version) == 24, "version offset");

int main(void) {
    struct FairyWords words = {{0, UINT16_MAX, UINT16_C(4660)}, UINT16_C(81)};
    struct FairyReadings readings = {{INT32_MIN, 0, INT32_MAX}, UINT8_C(9)};
    const struct FairyWords updated_words = fairy_words_replace_marker(words, UINT16_MAX);
    const struct FairyReadings updated_readings = fairy_readings_replace_flags(readings, UINT8_MAX);
    if (memcmp(updated_words.words, words.words, sizeof words.words) || updated_words.marker != UINT16_MAX ||
        memcmp(updated_readings.values, readings.values, sizeof readings.values) || updated_readings.flags != UINT8_MAX ||
        words.marker != UINT16_C(81) || readings.flags != UINT8_C(9)) {
        return 1;
    }
    const struct FairyBatch batch = fairy_integer_arrays_wrap(readings, words, UINT8_C(42));
    if (memcmp(batch.words.words, words.words, sizeof words.words) ||
        memcmp(batch.readings.values, readings.values, sizeof readings.values) ||
        batch.words.marker != words.marker || batch.readings.flags != readings.flags || batch.version != UINT8_C(42)) {
        return 2;
    }
    puts("C ABI integer array consumer passed");
    return 0;
}
