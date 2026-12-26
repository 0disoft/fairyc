#include <stdint.h>
#include "config.h"

int32_t offset(int32_t x) {
    if (x > INT32_MAX - DELTA) return -1;
    return x + DELTA;
}
