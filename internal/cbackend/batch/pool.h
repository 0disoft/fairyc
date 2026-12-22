#ifndef FY_FRAME_H
#define FY_FRAME_H
#include <stdatomic.h>
enum { FY_CANCELLED = 6, FY_TIMEOUT, FY_WORKER };
uint32_t fy_frame_run(uint32_t handle, uint32_t count, const void *input, uint32_t bytes,
    void *output, uint32_t capacity, const _Atomic uint32_t *cancel, uint32_t timeout_ms);

#ifdef FY_FRAME_PROFILE
struct fy_frame_times { uint64_t snapshot_ns, dispatch_ns, caller_ns, join_ns, copy_ns; };
extern struct fy_frame_times fy_frame_last;
#endif
#endif
