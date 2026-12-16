#include <stdint.h>

static uint8_t bytes[132];

uint8_t *data(void) {
    for (int i = 0; i < 132; i++) bytes[i] = i + 120;
    return bytes;
}

int32_t verify(uintptr_t lanes) {
    for (int i = 0; i < 131; i++)
        if (bytes[i] != (i >= 126 ? 255 : i + 129 + (i % 2 == 0))) return 1;
    return bytes[131] == 251 && lanes ? 42 : 2;
}
