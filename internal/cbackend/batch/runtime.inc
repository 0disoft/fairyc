
// One serialized owner per linked instance. Only the front is observable.
static unsigned char fy_buffers[2][FY_OUTPUT * FY_CAPACITY];
static uint32_t fy_epoch, fy_owner, fy_front, fy_size, fy_failed, fy_reason;

uint32_t fy_batch_open(void) {
    if (fy_owner || fy_epoch == UINT32_MAX) return 0;
    fy_failed = UINT32_MAX;
    fy_reason = fy_size = 0;
    fy_owner = ++fy_epoch;
    return fy_owner;
}
#ifdef FY_FRAME_POOL
static void fy_shutdown(void);
#endif
uint32_t fy_batch_close(uint32_t h) {
    if (!h || h != fy_owner) return FY_STALE;
#ifdef FY_FRAME_POOL
    fy_shutdown();
#endif
    fy_owner = 0;
    return FY_OK;
}
uint32_t fy_batch_row(uint32_t h) { return h && h == fy_owner ? fy_failed : UINT32_MAX; }
uint32_t fy_batch_reason(uint32_t h) { return h && h == fy_owner ? fy_reason : 0; }
uint32_t fy_batch_size(uint32_t h) { return h && h == fy_owner ? fy_size : 0; }

static uint32_t fy_validate(uint32_t h, uint32_t n, uint32_t bytes, uint32_t capacity) {
    if (!h || h != fy_owner) return FY_STALE;
    fy_failed = UINT32_MAX;
    fy_reason = 0;
    if (n > FY_CAPACITY || bytes != n * FY_INPUT || capacity != n * FY_OUTPUT)
        return FY_LENGTH;
    return FY_OK;
}

// Internal scratch path. The caller validated the spans and owns both buffers.
static uint32_t fy_compute(const unsigned char *src, uint32_t n) {
    uint32_t back = fy_front ^ 1u;
#ifdef FY_PADDED_OUTPUT
    memset(fy_buffers[back], 0, n * FY_OUTPUT);
#endif
#ifdef FY_BATCH_TRAPS
    static uint32_t active;
    if (setjmp(fy_escape)) {
        fy_failed = active;
        fy_reason = fy_category;
        return FY_TRAP;
    }
#endif
    uint32_t i = 0;
#ifdef FY_VECTOR_ROWS
    if (n == 1) {
        // The verified row always returns status zero. Keep the ordinary
        // scalar rounding steps but specialize all column offsets.
        fy_row(src, fy_buffers[back], 0, 1);
        fy_size = FY_OUTPUT;
        fy_front = back;
        return FY_OK;
    }
    for (; i + 4 <= n; i += 4) fy_four(src, fy_buffers[back], i, n);
#endif
    for (; i < n; ++i) {
#ifdef FY_BATCH_TRAPS
        active = i;
#endif
        uint32_t reason = fy_row(src, fy_buffers[back], i, n);
        if (reason) {
            fy_failed = i;
            fy_reason = reason;
            return FY_ROW;
        }
    }
    fy_size = n * FY_OUTPUT;
    fy_front = back;
    return FY_OK;
}

#ifndef __EMSCRIPTEN__
uint32_t fy_batch_read(uint32_t h, void *output, uint32_t bytes) {
    if (!h || h != fy_owner) return FY_STALE;
    if (bytes != fy_size || (bytes && !output)) return FY_LENGTH;
    if (bytes) memcpy(output, fy_buffers[fy_front], bytes);
    return FY_OK;
}
static uint32_t fy_spans(uint32_t h, uint32_t n, const void *input, uint32_t bytes,
                      void *output, uint32_t capacity) {
    uint32_t rc = fy_validate(h, n, bytes, capacity);
    if (rc || !n) return rc;
    if (!input || !output) return FY_LENGTH;
    uintptr_t a = (uintptr_t)input, b = (uintptr_t)output;
    if (a <= b ? b - a < bytes : a - b < capacity) return FY_OVERLAP;
    return FY_OK;
}
uint32_t fy_batch_run(uint32_t h, uint32_t n, const void *input, uint32_t bytes,
                      void *output, uint32_t capacity) {
    uint32_t rc = fy_spans(h,n,input,bytes,output,capacity);
    if (rc || !n) return rc;
    rc = fy_compute(input, n);
    return rc ? rc : fy_batch_read(h, output, capacity);
}
#else
#include <emscripten/heap.h>
FY_API uint32_t fy_batch_grow(uint32_t h) {
    size_t current = emscripten_get_heap_size();
    if (!h || h != fy_owner || current >= 33554432u) return 0;
    return emscripten_resize_heap(current + 65536u) != 0;
}
static unsigned char fy_input[FY_INPUT * FY_CAPACITY];
EM_JS(void, fy_in, (unsigned char *dst), {
    HEAPU8.set(Module['batchInput'], dst);
});
EM_JS(void, fy_out, (const unsigned char *src, uint32_t bytes), {
    Module['batchOutput'].set(HEAPU8.subarray(src, src + bytes));
});
FY_API uint32_t fy_batch_read(uint32_t h, uint32_t bytes) {
    if (!h || h != fy_owner) return FY_STALE;
    if (bytes != fy_size) return FY_LENGTH;
    if (bytes) fy_out(fy_buffers[fy_front], bytes);
    return FY_OK;
}
FY_API uint32_t fy_batch_run(uint32_t h, uint32_t n, uint32_t bytes, uint32_t capacity) {
    uint32_t rc = fy_validate(h, n, bytes, capacity);
    if (rc || !n) return rc;
    fy_in(fy_input);
    rc = fy_compute(fy_input, n);
    return rc ? rc : fy_batch_read(h, capacity);
}
#endif
