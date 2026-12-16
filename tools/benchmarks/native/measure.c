#define _POSIX_C_SOURCE 200809L
#include <inttypes.h>
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

/* These disjoint arrays live for the process lifetime. Fairy borrows the
   addresses but never retains or frees them. N is divisible by four. */
enum { N = 262144 };
static int32_t src[N], dst[N];
static float values[N];
static uint8_t text[N];
static size_t expected_index;
static int32_t current = -1;
static uint64_t start;

int32_t *inputs(void) {
    uint32_t state = 4711;
    for (size_t i = 0; i < N; ++i) {
        state = state * 1664525u + 1013904223u;
        src[i] = state >> 24;
        values[i] = (float)src[i];
        text[i] = (uint8_t)(32 + src[i] % 95);
    }
    const char *position = getenv("FAIRYC_SEARCH_POSITION");
    if (!position || !strcmp(position, "last")) expected_index = N-1;
    else if (!strcmp(position, "first")) expected_index = 0;
    else if (!strcmp(position, "middle")) expected_index = N/2;
    else if (!strcmp(position, "absent")) expected_index = N;
    else abort();
    if (expected_index < N) text[expected_index] = 10;
    return src;
}
int32_t *outputs(void) { return dst; }
float *floats(void) { return values; }
uint8_t *text_buffer(void) { return text; }
uintptr_t length(void) { return N; }

static uint64_t now(void) {
    struct timespec ts;
    if (clock_gettime(CLOCK_MONOTONIC, &ts)) abort();
    return (uint64_t)ts.tv_sec * 1000000000u + ts.tv_nsec;
}

void begin_case(int32_t id) {
    if (id != current + 1 || id > 6) abort();
    current = id;
    if (id == 2 || id == 5) memset(dst, 0xff, sizeof(dst));
    start = now();
}

void end_case(int32_t result) {
    uint64_t elapsed = now() - start;
    int32_t expected = 0;
    for (size_t i = 0; i < N; ++i) {
        int32_t x = src[i];
        switch (current) {
        case 0: expected += 3 * x + 1; break;
        case 1: if (values[i] != x * 2.5f) abort(); break;
        case 2: if (dst[i] != x) abort(); break;
        case 3: expected = (int32_t)expected_index; break;
        case 4: expected += x; break;
        case 5: if (dst[i] != 255 - x) abort(); break;
        case 6: expected += x < 85 ? 3 : x < 170 ? -1 : 1; break;
        default: abort();
        }
    }
    if (result != expected || !elapsed) abort();
    printf("%d %d %" PRIu64 "\n", current, N, elapsed);
    if (current == 6 && getenv("FAIRYC_BENCH_MEMORY")) {
        FILE *status = fopen("/proc/self/status", "r");
        if (!status) abort();
        char line[256];
        unsigned long kib = 0;
        while (fgets(line, sizeof line, status))
            if (sscanf(line, "VmHWM: %lu kB", &kib) == 1) break;
        fclose(status);
        if (!kib) abort();
        fprintf(stderr, "%lu\n", kib);
    }
}

void end_search(uintptr_t offset) {
    if (offset > N) abort();
    end_case((int32_t)offset);
}
