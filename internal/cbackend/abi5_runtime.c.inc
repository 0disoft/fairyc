
/* The VM owns signed overflow diagnostics. Helpers operate on raw bits. */
static int64_t fy_cell_bits(uint64_t bits) {
    return bc5_cell_from_words((uint32_t)bits, (uint32_t)(bits >> 32));
}
int64_t bc5_sub(int64_t a, int64_t b) {
    return fy_cell_bits((uint64_t)a - (uint64_t)b);
}
int64_t bc5_mul(int64_t a, int64_t b) {
    return fy_cell_bits((uint64_t)a * (uint64_t)b);
}
int64_t bc5_div(int64_t a, int64_t b) {
    if (!b) __builtin_trap();
    return fy_cell_bits((uint64_t)a / (uint64_t)b);
}
int64_t bc5_rem(int64_t a, int64_t b) {
    if (!b) __builtin_trap();
    return fy_cell_bits((uint64_t)a % (uint64_t)b);
}
int64_t bc5_extend(int64_t x, uint32_t width, uint32_t sign) {
    if (!width || width > 64) __builtin_trap();
    uint64_t mask = UINT64_MAX >> (64 - width);
    uint64_t value = (uint64_t)x & mask;
    if (sign && (value & (UINT64_C(1) << (width - 1)))) value |= ~mask;
    return fy_cell_bits(value);
}
uint32_t bc5_bounded_word(uintptr_t value) {
#if UINTPTR_MAX > UINT32_MAX
    if (value > UINT32_MAX) __builtin_trap();
#endif
    return (uint32_t)value;
}
uint32_t bc5_width(void) { return 1; }
