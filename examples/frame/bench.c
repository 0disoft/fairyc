#include "batch.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <pthread.h>

static uint32_t handle;
static float input[FY_INPUT/4*FY_CAPACITY];
static unsigned char ref[FY_OUTPUT*FY_CAPACITY], output[FY_OUTPUT*FY_CAPACITY];
static uint64_t now(void) {
    struct timespec t;
    clock_gettime(CLOCK_MONOTONIC, &t);
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}
static int compare(const void *a, const void *b) {
    uint64_t x = *(const uint64_t *)a, y = *(const uint64_t *)b;
    return (x > y) - (x < y);
}
static void bench(unsigned n, unsigned samples, unsigned percentile) {
    uint64_t times[2][samples];
    for (int i = -10; i < (int)samples; ++i) {
        for (int k = 0; k < 2; ++k) {
            int j = (i+k)&1;
            uint64_t start = now();
            unsigned rc = j ? fy_frame_run(handle,n,input,n*FY_INPUT,output,n*FY_OUTPUT,NULL,0)
                            : fy_batch_run(handle,n,input,n*FY_INPUT,output,n*FY_OUTPUT);
            uint64_t elapsed = now()-start;
            assert(!rc);
            if (i>=0) times[j][i] = elapsed;
        }
    }
    for (int j=0;j<2;++j) qsort(times[j],samples,sizeof(uint64_t),compare);
    int idx = samples * percentile / 100 - 1;
    printf("%u rows p%u serial=%lu frame=%lu ns\n",n,percentile,
           (unsigned long)times[0][idx],(unsigned long)times[1][idx]);
}
int main(void) {
    handle=fy_batch_open();
    for (unsigned i=0;i<sizeof(input)/sizeof(float);++i) {
        float f=(float)(i%37)/41;
        if (FY_INPUT == 8) {
            uint32_t value=i%37;
            memcpy(input+i,&value,4);
        } else input[i]=f;
    }
    unsigned n=FY_CAPACITY-3;
    assert(!fy_batch_run(handle,n,input,n*FY_INPUT,ref,n*FY_OUTPUT));
    assert(!fy_frame_run(handle,n,input,n*FY_INPUT,output,n*FY_OUTPUT,NULL,0));
    assert(!memcmp(ref,output,n*FY_OUTPUT));
    bench(1,50000,99);
    bench(FY_CAPACITY,100,50);
    assert(!fy_batch_close(handle));
}
