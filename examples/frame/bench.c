#include "batch.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <unistd.h>

#if defined(NDEBUG) || FY_WORKERS != 4
#error "Calibration requires assertions and four workers"
#endif

static uint32_t handle;
static unsigned char input[FY_INPUT*FY_CAPACITY];
static unsigned char ref[FY_OUTPUT*FY_CAPACITY], output[FY_OUTPUT*FY_CAPACITY];

static uint64_t now(void) {
    struct timespec t;
    assert(!clock_gettime(CLOCK_MONOTONIC, &t));
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static uint32_t run(unsigned n, int parallel, void *out) {
    return parallel ? fy_frame_run(handle,n,input,n*FY_INPUT,out,n*FY_OUTPUT,NULL,0)
                    : fy_batch_run(handle,n,input,n*FY_INPUT,out,n*FY_OUTPUT);
}

static void init(unsigned n) {
    for (unsigned i=0; i<n*FY_INPUT/4; i++) {
        if (FY_INPUT == 8) {
            uint32_t v = i%2 ? (i/2)%19 : i/2;
            memcpy(input+4*i,&v,4);
        } else {
            float v=(float)(i%37)/41;
            memcpy(input+4*i,&v,4);
        }
    }
}

static uint32_t fingerprint(unsigned n, const unsigned char *out) {
    uint32_t hash=2166136261u;
    for (unsigned i=0;i<n*FY_OUTPUT;i++) hash=(hash^out[i])*16777619u;
    return hash;
}

static uint32_t verify(unsigned n) {
    init(n);
    assert(!run(n,0,ref) && !run(n,1,output));
    assert(!memcmp(ref,output,n*FY_OUTPUT));
    if (FY_INPUT==8 && n>3) {
        unsigned char saved[8];
        memcpy(saved,input+24,8);
        memset(input+8*n-4,255,4);
        for (unsigned trap=0;trap<2;trap++) {
            uint32_t pair[]={trap ? INT32_MAX : 0, trap ? 1 : UINT32_MAX};
            memcpy(input+24,pair,8);
            uint32_t rc=run(n,0,output), reason=fy_batch_reason(handle);
            assert(rc==(trap ? FY_TRAP : FY_ROW) && fy_batch_row(handle)==3 && reason);
            assert(run(n,1,output)==rc && fy_batch_row(handle)==3 && fy_batch_reason(handle)==reason);
        }
        memcpy(input+24,saved,8);
        uint32_t last=(n-1)%19;
        memcpy(input+8*n-4,&last,4);
    }
    return fingerprint(n,ref);
}

static void bench(unsigned n) {
    uint32_t hash=verify(n);
    int samples=n==1 ? 50000 : 200;
    printf("%u %u %d\n",n,hash,samples);
    for (int i=-10;i<samples;i++) {
        uint64_t times[2];
        for (int k=0;k<2;k++) {
            int j=(i+k)&1;
            uint64_t start=now();
            uint32_t rc=run(n,j,output);
            times[j]=now()-start;
            assert(!rc);
        }
        if (i<0) continue;
        printf("%lu %lu",(unsigned long)times[0],(unsigned long)times[1]);
#ifdef FY_FRAME_PROFILE
        struct fy_frame_times t=fy_frame_last;
        printf(" %lu %lu %lu %lu %lu",t.snapshot_ns,t.dispatch_ns,t.caller_ns,t.join_ns,t.copy_ns);
#endif
        putchar('\n');
    }
    assert(!memcmp(ref,output,n*FY_OUTPUT));
}

int main(int argc, char **argv) {
    handle=fy_batch_open();
    assert(handle);
    if (argc==3) {
        unsigned n=strtoul(argv[1],NULL,10);
        assert(n && n<=FY_CAPACITY);
        init(n);
        assert(!run(n,!strcmp(argv[2],"parallel"),output));
        printf("%u\n",fingerprint(n,output));
    } else {
        printf("%ld\n",(long)getpid());
        bench(1);
        bench(64);
        bench(1024);
        bench(4099);
        bench(FY_CAPACITY);
    }
    assert(!fy_batch_close(handle));
}
