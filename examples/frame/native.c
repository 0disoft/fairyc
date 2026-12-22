#include "batch.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#include <pthread.h>

static uint32_t input[2*FY_CAPACITY], output[2*FY_CAPACITY], ref[2*FY_CAPACITY];
static uint32_t handle;
static _Atomic uint32_t cancel;
static void *interrupt(void *arg) {
    nanosleep(&(struct timespec){0,500000}, NULL);
    atomic_store(&cancel, 1);
    return NULL;
}
#ifdef soa
#define X(i) (i)
#define V(i) (n+(i))
#else
#define X(i) (2*(i))
#define V(i) (2*(i)+1)
#endif
static void check(unsigned n) {
    for (unsigned i=0;i<n;++i) {
        input[X(i)] = i;
        input[V(i)] = i%19;
    }
    assert(!fy_batch_run(handle,n,input,n*8,ref,n*8));
    assert(!fy_frame_run(handle,n,input,n*8,output,n*8,NULL,0));
    assert(!memcmp(ref,output,n*8));
    if (n==4099) {
        uint32_t hash=2166136261u;
        for (unsigned i=0;i<n;++i) {
            assert(!output[X(i)]);
            hash=(hash^output[V(i)])*16777619u;
        }
        assert(hash == 0xe5b71fe4u);
        printf("%u workers hash=%08x\n",FY_WORKERS,hash);
    }
    if (n<10) return;
    memset(output,0xa5,n*8);
    input[V(n-1)]=UINT32_MAX;
    input[X(3)]=INT32_MAX;
    assert(fy_frame_run(handle,n,input,n*8,output,n*8,NULL,0)==FY_TRAP);
    assert(fy_batch_row(handle)==3 && fy_batch_reason(handle));
    input[X(3)]=3;
    input[V(3)]=UINT32_MAX;
    assert(fy_frame_run(handle,n,input,n*8,output,n*8,NULL,0)==FY_ROW);
    assert(fy_batch_row(handle)==3 && fy_batch_reason(handle)==6);
    input[V(3)]=3;
    input[V(n-1)]=(n-1)%19;
    assert(fy_frame_run(handle,n,input,n*8,input,n*8,NULL,0)==FY_OVERLAP);
    if (n==FY_CAPACITY) {
        pthread_t thread;
        assert(!pthread_create(&thread,NULL,interrupt,NULL));
        assert(fy_frame_run(handle,n,input,n*8,output,n*8,&cancel,0)==FY_CANCELLED);
        pthread_join(thread,NULL);
        assert(fy_frame_run(handle,n,input,n*8,output,n*8,NULL,1)==FY_TIMEOUT);
    }
    for (unsigned i=0;i<2*n;++i) assert(output[i]==0xa5a5a5a5u);
    assert(!fy_batch_read(handle,output,n*8) && !memcmp(ref,output,n*8));
}
int main(void) {
    handle=fy_batch_open();
    check(0); check(1); check(3); check(4099); check(FY_CAPACITY);
    assert(!fy_batch_close(handle));
    assert(fy_frame_run(handle,1,input,8,output,8,NULL,0)==FY_STALE);
    handle=fy_batch_open();
    check(31);
    assert(!fy_batch_close(handle));
}
