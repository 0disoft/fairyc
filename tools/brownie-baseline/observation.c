// Link-time instrumentation of the real VM imports. No generated C parsing.
#include "fc5.h"
#include <assert.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>

static unsigned clocks, stops, timeout, cancel;
uint32_t __wrap_bc5_expired(int64_t until) {
    assert(until==123 && clocks==stops);
    return ++clocks==timeout;
}
uint32_t __wrap_bc5_stopped(void) {
    assert(clocks==stops+1);
    return ++stops==cancel;
}

static fc5_event run(const char *source,size_t n,size_t fuel,unsigned deadline,unsigned revoke) {
    uint8_t input[8192]={0};
    assert(n<=sizeof input);
    size_t bytes=fc5_workspace_bytes(),s[4];
    void *workspace=malloc(bytes);
    fc5_workspace *w=fc5_init(workspace,bytes);
    assert(w && !fc5_compile(w,(const uint8_t *)source,strlen(source)).data[4]);
    fc5_description d;
    assert(fc5_describe(w,&d));
    void *data=malloc(d.image_bytes);
    const fc5_image *im=fc5_freeze(w,data,d.image_bytes,s);
    assert(im);
    size_t words=s[0]+2*s[1]+d.meta[1]-1+(s[2]+7)/8;
    uint64_t *scratch=calloc(words,sizeof *scratch);
    assert(scratch);
    clocks=stops=0;
    timeout=deadline;
    cancel=revoke;
    fc5_event e=fc5_execute(im,input,n,fuel,123,1,0,scratch,words);
    printf("%u %u",clocks,stops);
    for(unsigned i=0;i<6;i++) printf(" %u",e.data[i]);
    puts("");
    free(scratch);
    free(data);
    free(workspace);
    return e;
}

static void interrupted(const char *src,size_t n,unsigned at) {
    fc5_event a=run(src,n,1000000,0,at);
    assert(clocks==at && stops==at && a.data[4]==30 && a.data[2]>0);
    fc5_event b=run(src,n,1000000,at,at);
    assert(clocks==at && stops==at-1 && !memcmp(a.data,b.data,sizeof a.data));
}

int main(void) {
    const char *short_rule="rule next(x: i64): i64 { return x + 1 }";
    fc5_event e=run(short_rule,8,1,1,1);
    assert(!clocks && !stops && e.data[4]==8 && !e.data[2]);
    e=run(short_rule,8,2,1,1);
    assert(clocks==1 && !stops && e.data[4]==30 && e.data[2]==2);
    e=run(short_rule,8,2,0,0);
    assert(clocks==1 && stops==1 && e.data[4]==8 && e.data[2]==2);
    e=run("rule f(x: i32, y: i32): i32 { fail Blocked }",16,5,0,0);
    assert(e.data[4]==40 && clocks==1 && stops==1);
    char deep[4096]="fn f0(x: i64): i64 { return x + 1 }\n";
    for(unsigned i=1;i<=20;i++) {
        size_t used=strlen(deep);
        int k=snprintf(deep+used,sizeof deep-used,"fn f%u(x: i64): i64 { return f%u(x) }\n",i,i-1);
        assert(k>0 && (size_t)k<sizeof deep-used);
    }
    strcat(deep,"rule call(x: i64): i64 { return f20(x) }");
    interrupted(deep,8,2);
    const char *sum="rule s(x: bytes): i32 { return sum(i32,x) }";
    const char *records="layout P { a: u8\nv: u16be } rule s(x: bytes): i64 { return sum(i64, records[P](x).v) }";
    interrupted(sum,8192,33);
    interrupted(records,8190,34);
    e=run(records,8190,1000000,0,0);
    assert(!e.data[4] && clocks==34 && stops==34);
}
