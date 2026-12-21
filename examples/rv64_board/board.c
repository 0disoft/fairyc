#include <stddef.h>
#include <stdint.h>

size_t board_count(void) { return sizeof(int64_t); }

int32_t board_check(int64_t *value) {
    return *value == 42 ? 42 : 1;
}
