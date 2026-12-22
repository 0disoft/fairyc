// Diagnostic only. The linker wraps the two host reads in the counted build.
#include "fc5.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>

static uint64_t now(void) {
    struct timespec t;
    assert(!clock_gettime(CLOCK_THREAD_CPUTIME_ID, &t));
    return (uint64_t)t.tv_sec*1000000000+t.tv_nsec;
}

#ifdef COUNT_READS
static unsigned clock_reads, stop_reads;
uint32_t __real_bc5_expired(int64_t until);
uint32_t __real_bc5_stopped(void);
uint32_t __wrap_bc5_expired(int64_t until) { clock_reads++; return __real_bc5_expired(until); }
uint32_t __wrap_bc5_stopped(void) { stop_reads++; return __real_bc5_stopped(); }
#endif

int main(void) {
    const uint8_t src[]="rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n";
    const int64_t input[]={10,-3};
    const unsigned runs=10000;
    for(unsigned sample=0;sample<31;sample++) {
        uint64_t start=now();
        size_t size=fc5_workspace_bytes(),s[4];
        void *data=malloc(size);
        fc5_workspace *w=fc5_init(data,size);
        fc5_description d;
        assert(w && !fc5_compile(w,src,sizeof src-1).data[4] && fc5_describe(w,&d));
        void *storage=malloc(d.image_bytes);
        const fc5_image *im=fc5_freeze(w,storage,d.image_bytes,s);
        assert(im && s[3]+2<=s[0]);
        size_t words=s[0]+2*s[1]+d.meta[1]-1+(s[2]+7)/8;
        uint64_t *scratch=calloc(words,sizeof *scratch);
        assert(scratch);
        memcpy(scratch+s[3],input,sizeof input);
        uint64_t ready=now();
        unsigned value=0,fuel=0,errors=0;
        for(unsigned i=0;i<runs;i++){
            fc5_event e=fc5_execute(im,(const uint8_t*)input,16,5,-1,1,0,scratch,words);
            value+=e.data[0]; fuel+=e.data[2]; errors|=e.data[4];
        }
        uint64_t done=now();
        assert(value==7*runs && fuel==5*runs && !errors);
#ifdef COUNT_READS
        assert(clock_reads==runs && stop_reads==runs);
        clock_reads=stop_reads=0;
#endif
        if(sample) printf("%llu %llu\n",(unsigned long long)(ready-start),(unsigned long long)(done-ready));
        free(scratch);free(storage);free(data);
    }
}
