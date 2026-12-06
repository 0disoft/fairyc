#include "fairyc_exports.h"
#include "fairyc_exports.h"
#include <stdio.h>

_Static_assert(sizeof(struct FairyPair) == 8, "pair size");
_Static_assert(_Alignof(struct FairyPair) == 4, "pair alignment");
_Static_assert(offsetof(struct FairyPair, second) == 4, "pair second");
_Static_assert(sizeof(struct FairyWordPair) == 16, "word pair size");
_Static_assert(_Alignof(struct FairyWordPair) == 8, "word pair alignment");
_Static_assert(offsetof(struct FairyWordPair, unsigned_word) == 8, "word pair second");
_Static_assert(sizeof(struct FairyPacket) == 24, "packet size");
_Static_assert(_Alignof(struct FairyPacket) == 8, "packet alignment");
_Static_assert(offsetof(struct FairyPacket, bits) == 8, "packet bits");
_Static_assert(offsetof(struct FairyPacket, delta) == 16, "packet delta");

int main(void) {
    const struct FairyPair pair = {UINT32_MAX, 0};
    const struct FairyPair swapped = fairy_record_swap(pair);
    if (swapped.first != 0 || swapped.second != UINT32_MAX) {
        return 1;
    }
    const struct FairyWordPair words = fairy_record_words(INT64_MIN, UINT64_MAX);
    if (words.signed_word != INT64_MIN || words.unsigned_word != UINT64_MAX ||
        fairy_record_signed_value(words) != INT64_MIN) {
        return 2;
    }
    const struct FairyPacket input = {0, 0, INT32_MIN};
    const struct FairyPacket output = fairy_record_update(input, words, UINT8_MAX);
    if (output.tag != UINT8_MAX || output.bits != UINT64_MAX || output.delta != INT32_MIN) {
        return 3;
    }
    if (fairy_record_identity(INT32_MAX) != INT32_MAX) {
        return 4;
    }
    puts("C ABI record consumer passed");
    return 0;
}
