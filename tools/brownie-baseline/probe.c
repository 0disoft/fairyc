// Linux AMD64 consumer of the public ABI only. One request per tick.
#include "brownie_engine_v1.h"
#include <stdint.h>
#include <stdio.h>
#include <string.h>

enum { EVENT = BC5_T_REQUEST_SIZE, REPORT = EVENT + BC5_E_SIZE,
       START = REPORT + BC5_T_REPORT_SIZE };
static uint8_t arena[START + 3 * 65536];

static uint32_t word(unsigned offset) {
    uint32_t result;
    memcpy(&result, arena + offset, sizeof result);
    return result;
}

int main(void) {
    uint32_t prev = 0, header[5];
    for (unsigned i = 0; i < 33; ++i) {
        if (fread(header, sizeof header, 1, stdin) != 1) return 1;
        uint32_t src = header[0], sig = header[1], len = header[2];
        uint32_t fuel = header[3], limit = header[4];
        if (src > 65536 || sig > 65536 || len > 65536) return 2;
        uint32_t input = START + src + sig, size = input + len;
        if (fread(arena + START, 1, size - START, stdin) != size - START) return 3;
        if (bc5_engine_prepare(prev, arena, size, START, src, START + src, sig,
                               fuel, 1000, limit, EVENT)) return 4;
        uint32_t handle = word(EVENT);
        if (!handle || handle == prev) return 5;
        if (prev && bc5_engine_execute(prev, arena, size, input, len, EVENT) != BC5_DENIED)
            return 6;
        prev = handle;
        uint32_t request[] = {handle, input, len, fuel};
        memcpy(arena, request, sizeof request);
        memset(arena + EVENT, 0xa5, BC5_E_SIZE);
        if (bc5_engine_tick(arena, size, 0, 1, fuel, EVENT, REPORT)) return 7;
        uint32_t state = word(REPORT + BC5_T_STATE);
        if (state != BC5_T_COMMITTED) {
            for (unsigned j = EVENT; j < REPORT; ++j)
                if (arena[j] != 0xa5) return 8;
        }
        unsigned at = state == BC5_T_COMMITTED ? EVENT : REPORT + BC5_T_EVENT;
        if (state != BC5_T_HOST && word(at + BC5_E_HANDLE) != handle) return 9;
        if (fwrite(arena + EVENT, 1, START - EVENT, stdout) != START - EVENT) return 10;
    }
    return bc5_engine_release(prev) || fgetc(stdin) != EOF;
}
