#include <stdint.h>

static volatile int64_t last_value;

int32_t board_check(int64_t *value) {
    if (last_value != 0) return 1;
    last_value = *value;
    return last_value == 42 ? 42 : 2;
}
