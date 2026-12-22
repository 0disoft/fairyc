// Link one ordinary bundle and one with renamed exports. Both retain
// length, overlap, status and publication checks.
#define _POSIX_C_SOURCE 200809L
#include "batch.h"
#include <assert.h>
#include <stdio.h>
#include <string.h>
#include <time.h>

uint32_t vector_open(void);
uint32_t vector_close(uint32_t);
uint32_t vector_run(uint32_t,uint32_t,const void*,uint32_t,void*,uint32_t);
static uint32_t input[FY_CAPACITY*FY_INPUT/4];
static uint32_t out[2][FY_CAPACITY*FY_OUTPUT/4];
static uint32_t handles[2];

static void run(int side, uint32_t n) {
    uint32_t rc = (side ? vector_run : fy_batch_run)(
        handles[side], n, input, n*FY_INPUT, out[side], n*FY_OUTPUT);
    assert(rc == FY_OK);
}

static int nan_bits(uint32_t x) { return (x & 0x7fffffff) > 0x7f800000; }
static void verify(uint32_t n, int special) {
    const uint32_t edge[] = {0,0x80000000,1,0x7f800000,0xff800000,0x7fc12345,0x7f7fffff};
    for (unsigned i=0;i<n*FY_INPUT/4;i++) {
        float x=((int)(i%59)-29)*0.013f;
        memcpy(&input[i], &x, 4);
        if (special) input[i]=edge[i%7];
    }
    if (FY_INPUT==40 && n) {
        // The exact product plus -1 differs from rounded product plus -1.
        input[3*n]=0xbf800000;
        input[6*n]=0x3f800001;
        input[9*n]=0x3f7fffff;
    }
    run(0,n);
    run(1,n);
    if (n && FY_INPUT==40) assert(out[0][4*n]==0);
    for (unsigned i=0;i<n*FY_OUTPUT/4;i++) {
        uint32_t a=out[0][i], b=out[1][i];
        if (i<n) assert(!a && !b);
        assert(a==b || (nan_bits(a)&&nan_bits(b)));
    }
}

static uint64_t ns(void) {
    struct timespec t;
    assert(clock_gettime(CLOCK_MONOTONIC,&t)==0);
    return (uint64_t)t.tv_sec*1000000000+t.tv_nsec;
}

static void measure(uint32_t n,unsigned repetitions) {
    verify(n,0);
    for (int sample=0;sample<70;sample++) {
        double values[2];
        for (int k=0;k<2;k++) {
            int side=k^(sample&1);
            uint64_t start=ns();
            for (unsigned i=0;i<repetitions;i++) run(side,n);
            values[side]=(double)(ns()-start)/repetitions;
        }
        if (sample>=20) printf("%u,%.3f,%.3f\n",n,values[0],values[1]);
    }
}

int main(void) {
    handles[0]=fy_batch_open();
    handles[1]=vector_open();
    assert(handles[0] && handles[1]);
    unsigned counts[]={0,1,2,3,4,5,6,7,8,15,16,17,1000,65535,65536};
    for(unsigned i=0;i<sizeof(counts)/sizeof(counts[0]);i++){
        verify(counts[i],0);
        verify(counts[i],1);
    }
    measure(1,100000);
    measure(1000,500);
    assert(!fy_batch_close(handles[0]) && !vector_close(handles[1]));
}
