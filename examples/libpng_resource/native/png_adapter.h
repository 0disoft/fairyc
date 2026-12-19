#ifndef FAIRYC_PNG_ADAPTER_H
#define FAIRYC_PNG_ADAPTER_H
#include <stdint.h>
/* @ffi_out_owned_success(output) */
int32_t image_open(int32_t scenario, void **output);
/* @ffi_borrow(handle) */
int32_t image_width(void *handle);
/* @ffi_consume(handle) */
int32_t image_close(void *handle);
int32_t image_report(int32_t scenario, int32_t result);
#endif
