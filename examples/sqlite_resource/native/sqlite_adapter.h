#ifndef FAIRYC_SQLITE_ADAPTER_H
#define FAIRYC_SQLITE_ADAPTER_H
#include <stdint.h>
/* @ffi_out_owned(output) */
int32_t demo_open(int32_t scenario, void **output);
/* @ffi_consume_success(handle) */
int32_t demo_close(void *handle);
/* @ffi_parent(demo_open) @ffi_borrow(database) @ffi_out_owned_success(output) */
int32_t demo_prepare(void *database, int32_t scenario, void **output);
int32_t demo_step(void *statement, int32_t *output);
/* @ffi_consume(statement) */
int32_t demo_finalize(void *statement);
int32_t demo_closed(void);
int32_t demo_report(int32_t scenario, int32_t outcome);
#endif
