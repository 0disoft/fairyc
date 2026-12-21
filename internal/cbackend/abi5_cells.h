#ifndef FAIRYC_ABI5_CELLS_H
#define FAIRYC_ABI5_CELLS_H

#include <stdint.h>
#include <string.h>

#ifndef FY_CELL
#define FY_CELL static inline
#endif

_Static_assert(sizeof(int64_t) == 8 && sizeof(uint32_t) == 4, "ABI 5 cell widths");

FY_CELL uint32_t bc5_cell_low(int64_t cell) {
    return (uint32_t)cell;
}
FY_CELL uint32_t bc5_cell_high(int64_t cell) {
    return (uint32_t)((uint64_t)cell >> 32);
}
FY_CELL int64_t bc5_cell_from_words(uint32_t low, uint32_t high) {
    uint64_t bits = low | ((uint64_t)high << 32);
    int64_t cell;
    memcpy(&cell, &bits, sizeof cell);
    return cell;
}
/* Raw modulo addition only. The VM owns signed and unsigned overflow policy. */
FY_CELL int64_t bc5_add(int64_t a, int64_t b) {
    uint64_t bits = (uint64_t)a + (uint64_t)b;
    return bc5_cell_from_words((uint32_t)bits, (uint32_t)(bits >> 32));
}
#endif
