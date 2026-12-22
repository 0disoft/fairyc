// Deliver both signals on the first VM clock read, after host admission.
#define _GNU_SOURCE
#include "brownie_v5.h"
#include <assert.h>
#include <string.h>
#include <sys/syscall.h>
#include <time.h>
#include <unistd.h>

static bc5_api api;
static bc5_image *image;
static unsigned reads, armed;
int clock_gettime(clockid_t id, struct timespec *out) {
    if (!armed || id!=CLOCK_BOOTTIME) return syscall(SYS_clock_gettime,id,out);
    *out=(struct timespec){.tv_sec=100};
    if (++reads==2) {
        assert(!api.revoke(image,1));
        out->tv_sec=102;
    }
    return 0;
}

int main(void) {
    const uint8_t src[]="rule next(x: i64): i64 { return x + 1 }";
    const uint8_t input[8]={0};
    bc5_result event;
    bc5_descriptor d;
    bc5_plan *plan;
    bc5_approval grant={.generation=1,.limits={100,1000,8}};
    assert(!bc_get_api_v5(5,sizeof api,&api));
    assert(!api.compile(src,sizeof src-1,&image,&d,&event));
    memcpy(grant.digest,d.digest,64);
    assert(!api.approve(image,&grant,&plan));
    memset(&event,0xa5,sizeof event);
    uint8_t before[sizeof event];
    memcpy(before,&event,sizeof event);
    armed=1;
    assert(api.execute(plan,&grant.limits,input,sizeof input,&event)==BC5_REVOKED);
    assert(reads==2 && !memcmp(before,&event,sizeof event));
    armed=0;
    api.drop_plan(plan);
    api.drop_image(image);
}
