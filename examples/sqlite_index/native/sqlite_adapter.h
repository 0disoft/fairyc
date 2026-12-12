#ifndef FAIRYC_INDEX_ADAPTER_H
#define FAIRYC_INDEX_ADAPTER_H
#include <stdint.h>
#include <stddef.h>
int32_t index_open(void **output);
int32_t index_close(void *handle);
int32_t index_prepare(void *database, void **output);
int32_t index_put(void *statement, const uint8_t *path, size_t length, size_t lines, size_t matches);
int32_t index_finalize(void *statement);
int32_t index_commit(void *database);
int32_t index_visit(void *statement, const uint8_t *path, size_t length);
int64_t index_total(void *database, int32_t matches);
int32_t index_query(const uint8_t *query, size_t length, int32_t compressed);
#endif
