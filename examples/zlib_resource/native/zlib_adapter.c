#include "zlib_adapter.h"
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <zlib.h>

/* One live stream per scenario. The observer never initiates cleanup. */
static z_stream *live;
static int acquired, ended, failed;

static voidpf reject_allocation(voidpf opaque, uInt items, uInt size) {
    (void)opaque;
    (void)items;
    (void)size;
    return Z_NULL;
}

int32_t stream_open(int32_t scenario, void **output) {
    *output = NULL;
    if (live) return Z_STREAM_ERROR;
    z_stream *stream = calloc(1, sizeof *stream);
    if (!stream) return Z_MEM_ERROR;
    if (scenario == 1) stream->zalloc = reject_allocation;
    int rc = inflateInit(stream);
    if (rc != Z_OK) {
        if (scenario != 1 || rc != Z_MEM_ERROR) failed = 1;
        free(stream);
        return rc;
    }
    ++acquired;
    live = stream;
    *output = stream;
    return Z_OK;
}

int32_t stream_decode(void *handle, int32_t scenario, int32_t *size) {
    if (!live || live != handle) return Z_STREAM_ERROR;
    static const Bytef message[] = "Fairy C";
    Bytef compressed[128], decoded[128];
    uLongf length = sizeof compressed;
    if (compress2(compressed, &length, message, sizeof message, 1) != Z_OK)
        return Z_STREAM_ERROR;
    if (scenario == 2) compressed[0] = 0;
    live->next_in = compressed;
    live->avail_in = (uInt)length;
    live->next_out = decoded;
    live->avail_out = sizeof decoded;
    int rc = inflate(live, Z_FINISH);
    live->next_in = Z_NULL;
    live->next_out = Z_NULL;
    if (scenario == 2 && rc != Z_DATA_ERROR) failed = 1;
    if (rc != Z_STREAM_END) return rc == Z_OK ? Z_BUF_ERROR : rc;
    if (live->total_out != sizeof message || memcmp(decoded, message, sizeof message))
        return Z_DATA_ERROR;
    *size = (int32_t)live->total_out - 1;
    return Z_OK;
}

int32_t stream_end(void *handle) {
    if (!live || live != handle) {
        failed = 1;
        return Z_STREAM_ERROR;
    }
    ++ended;
    int rc = inflateEnd(live);
    if (rc != Z_OK) failed = 1;
    free(live);
    live = NULL;
    return rc;
}

int32_t stream_report(int32_t scenario, int32_t result) {
    static const char *names[] = {"success", "init-error", "data-error", "early-return", "explicit-close"};
    static const int expected[] = {7, -10, -20, -30, 7};
    if (scenario < 0 || scenario >= 5) return 1;
    if (live || acquired != (scenario != 1) || ended != acquired || result != expected[scenario])
        failed = 1;
    printf("%s result=%d acquired=%d ended=%d %s\n", names[scenario], (int)result,
           acquired, ended, failed ? "failed" : "ok");
    acquired = ended = 0;
    return failed;
}
