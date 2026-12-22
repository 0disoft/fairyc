#ifndef FAIRYC_BATCH_V3_H
#define FAIRYC_BATCH_V3_H
#include <stdint.h>
#ifdef __EMSCRIPTEN__
#include <emscripten.h>
#define FY_API EMSCRIPTEN_KEEPALIVE
#else
#define FY_API
#endif

enum { FY_OK, FY_STALE, FY_LENGTH, FY_OVERLAP, FY_ROW, FY_TRAP };
FY_API uint32_t fy_batch_open(void);
FY_API uint32_t fy_batch_close(uint32_t handle);
FY_API uint32_t fy_batch_row(uint32_t handle);
FY_API uint32_t fy_batch_reason(uint32_t handle);
FY_API uint32_t fy_batch_size(uint32_t handle);
#ifndef __EMSCRIPTEN__
uint32_t fy_batch_run(uint32_t handle, uint32_t count,
    const void *input, uint32_t bytes, void *output, uint32_t capacity);
uint32_t fy_batch_read(uint32_t handle, void *output, uint32_t bytes);
#endif
#endif
