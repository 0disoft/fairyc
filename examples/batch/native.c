#include "batch.h"
#include <assert.h>
#include <string.h>

static uint32_t input[65536 * 4], output[65536 * 3], snapshot[65536 * 3];

static unsigned slot(unsigned n, unsigned i, unsigned field, unsigned width) {
#if CULL
    if (width == 4 && SOA) return (field / 2) * n * 2 + i * 2 + field % 2;
#endif
    return SOA ? field * n + i : i * width + field;
}

int main(void) {
    uint32_t h = fy_batch_open();
    assert(h && !fy_batch_open());
    assert(fy_batch_run(h, 0, NULL, 0, NULL, 0) == FY_OK);
    assert(fy_batch_run(h, 65537, input, 65537*FY_INPUT, output, 65537*FY_OUTPUT) == FY_LENGTH);
    assert(fy_batch_run(h, 1, input, 15, output, FY_OUTPUT) == FY_LENGTH);
    assert(fy_batch_run(h, 1, input, 16, input+1, FY_OUTPUT) == FY_OVERLAP);
    const unsigned counts[] = {1, 3, 1000, 65536};
    for (unsigned k=0; k<4; k++) {
        unsigned n=counts[k], bytes=n*FY_OUTPUT;
        for (unsigned i=0; i<n; i++) {
#if CULL
            float row[] = {i%2 ? 641.f : 640.f, 10.f, 650.f, 20.f};
#else
            int32_t row[] = {(int32_t)i+10, 3, -3, 2};
#endif
            for (unsigned j=0; j<4; j++) memcpy(input+slot(n,i,j,4),row+j,4);
        }
        assert(fy_batch_run(h,n,input,16*n,output,bytes)==FY_OK);
        for (unsigned i=0; i<n; i++) {
            assert(output[slot(n,i,0,FY_OUTPUT/4)]==0);
#if CULL
            assert(output[slot(n,i,1,2)]==1-i%2);
#else
            assert(output[slot(n,i,1,3)]==i+7 && output[slot(n,i,2,3)]==5);
#endif
        }
        memcpy(snapshot,output,bytes);
        memset(output,0xab,bytes);
        input[slot(n,n/2,0,4)] = INT32_MAX;
#if !CULL
        input[slot(n,n/2,2,4)] = 1;
#endif
        assert(fy_batch_run(h,n,input,16*n,output,bytes)==(TRAP ? FY_TRAP : FY_ROW));
        assert(fy_batch_row(h)==n/2 && fy_batch_reason(h)==(TRAP ? 2 : CULL ? 7 : 6));
        for (unsigned j=0; j<bytes/4; j++) assert(output[j]==0xabababab);
        assert(fy_batch_run(h,0,NULL,0,NULL,0)==FY_OK);
        assert(fy_batch_read(h,output,bytes)==FY_OK && !memcmp(snapshot,output,bytes));
    }
    assert(fy_batch_close(h)==FY_OK);
    uint32_t next=fy_batch_open();
    assert(next && next!=h && fy_batch_size(next)==0);
    assert(fy_batch_run(h,0,NULL,0,NULL,0)==FY_STALE);
    assert(fy_batch_close(next)==FY_OK);
    return 0;
}
