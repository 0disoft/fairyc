#include "brownie_v5.h"
#include <assert.h>
#include <stdio.h>

int main(void) {
    bc5_stream_v1 stream;
    unsigned status = bc5_query_extension(BC5_EXT_STREAM, 1, sizeof stream, &stream);
    assert(status == BC5_OK || status == BC5_ARGUMENT);
    puts(status == BC5_OK ? "available" : "unsupported");
}
