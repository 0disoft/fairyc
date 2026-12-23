// Separate process per library. Measure wall time for a complete in-process
// compile/approve/execute/drop transaction and isolate preparation.
#define _POSIX_C_SOURCE 200809L
#include "brownie_v5.h"
#include <assert.h>
#include <dlfcn.h>
#include <stdio.h>
#include <string.h>
#include <sys/resource.h>
#include <time.h>

static long long now(void) {
    struct timespec t;
    assert(!clock_gettime(CLOCK_MONOTONIC, &t));
    return t.tv_sec * 1000000000LL + t.tv_nsec;
}

int main(int argc, char **argv) {
    assert(argc == 2);
    void *lib = dlopen(argv[1], RTLD_NOW | RTLD_LOCAL);
    assert(lib);
    uint32_t (*get)(uint32_t,size_t,bc5_api*) = dlsym(lib, "bc_get_api_v5");
    bc5_api api;
    assert(get && !get(5, sizeof api, &api));
    const uint8_t source[] = "rule inc(x: i64): i64 { return x+1 }";
    const uint64_t x = 41;
    long long samples[104][2];
#ifdef FC_PHASES
    long long phases[104][4];
#endif
    for (int i=0; i<104; ++i) {
        bc5_image *image;
        bc5_descriptor desc;
        bc5_result result;
        bc5_plan *plan;
        bc5_approval grant = {.generation=1, .limits={BC5_FUEL_MAX,5000,8}};
        long long start = now();
        assert(!api.compile(source,sizeof source-1,&image,&desc,&result));
#ifdef FC_PHASES
        long long compiled = now();
#endif
        memcpy(grant.digest,desc.digest,64);
        assert(!api.approve(image,&grant,&plan));
        samples[i][0] = now()-start;
        assert(!api.execute(plan,&grant.limits,(const uint8_t *)&x,sizeof x,&result));
#ifdef FC_PHASES
        long long executed = now();
#endif
        assert(result.outcome==BC5_RETURN && result.value==42);
        api.drop_plan(plan);
        api.drop_image(image);
        samples[i][1] = now()-start;
#ifdef FC_PHASES
        phases[i][0] = compiled-start;
        phases[i][1] = samples[i][0]-phases[i][0];
        phases[i][2] = executed-start-samples[i][0];
        phases[i][3] = samples[i][1]-(executed-start);
#endif
    }
#ifdef FC_PHASES
    for (int i=4; i<104; ++i) printf("%lld %lld %lld %lld\n",phases[i][0],phases[i][1],phases[i][2],phases[i][3]);
#else
    struct rusage usage;
    assert(!getrusage(RUSAGE_SELF,&usage));
    for (int i=4; i<104; ++i) printf("%lld %lld %ld\n",samples[i][0],samples[i][1],usage.ru_maxrss);
#endif
    assert(!dlclose(lib));
}
