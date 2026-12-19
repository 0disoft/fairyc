#ifndef FAIRYC_ZLIB_ADAPTER_H
#define FAIRYC_ZLIB_ADAPTER_H
#include <stdint.h>
/* @ffi_out_owned_success(output) */
int32_t stream_open(int32_t scenario, void **output);
int32_t stream_decode(void *handle, int32_t scenario, int32_t *size);
/* @ffi_consume(handle) */
int32_t stream_end(void *handle);
int32_t stream_report(int32_t scenario, int32_t result);
#endif
