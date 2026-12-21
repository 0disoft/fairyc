#include <inttypes.h>
#include <stdio.h>

int main(void) {
    const int64_t cells[] = {0, -1, UINT32_MAX, INT64_C(1) << 32,
        (INT64_C(1) << 53) + 1, INT64_MIN, INT64_MAX, -INT64_C(0x76543210fedcba99)};
    for (size_t i = 0; i < sizeof cells / sizeof cells[0]; i++) {
        int64_t x = cells[i];
        int64_t y = bc5_cell_from_words(bc5_cell_low(x), bc5_cell_high(x));
        if (x != y) return 1;
        printf("%" PRId64 "\n", y);
    }
    return 0;
}
