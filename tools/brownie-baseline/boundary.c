// Consumer contract probe. The host supplies clock and lane imports.
#include "fc5.h"
#include <assert.h>
#include <stdlib.h>
#include <string.h>

int main(void) {
    size_t size=fc5_workspace_bytes();
    uint8_t *mem=malloc(size+1);
    assert(mem && !(size%fc5_workspace_alignment()));
    assert(!fc5_init(mem,size-1) && !fc5_init(mem+1,size));
    fc5_workspace *w=fc5_init(mem,size);
    fc5_description d;
    assert(w && !fc5_describe(w,&d));
    const uint8_t src[]="rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n";
    assert(!fc5_compile(w,src,sizeof src-1).data[4]);
    assert(fc5_describe(w,&d) && d.meta[2]==2);
    assert(fc5_compile(w,src,sizeof src-1).data[4]==10);
    uint8_t *data=malloc(d.image_bytes+1);
    size_t s[4]={0};
    assert(data && !(d.image_bytes%fc5_image_alignment()));
    assert(!fc5_freeze(w,data,d.image_bytes-1,s));
    assert(!fc5_freeze(w,data+1,d.image_bytes,s));
    const fc5_image *im=fc5_freeze(w,data,d.image_bytes,s);
    assert(im);
    free(mem);
    fc5_proof proof;
    size_t bad=42;
    assert(!fc5_analyze(im,16,&bad,1,NULL,0,&proof) && bad==42);
    assert(fc5_analyze(im,16,NULL,0,NULL,0,&proof));
    const size_t words=s[0]+2*s[1]+d.meta[1]-1+(s[2]+7)/8;
    uint64_t *scratch=calloc(words,sizeof *scratch);
    assert(scratch && s[3]+2<=s[0]);
    const int64_t cases[][2]={{10,-3},{INT32_MAX,1}};
    const uint32_t expected[][6]={{7,0,5,0,0,0},{0,0,4,49,6,0}};
    for (unsigned i=0;i<2;i++) {
        memcpy(scratch+s[3],cases[i],16);
        const uint8_t *in=(const uint8_t *)cases[i];
        assert(fc5_execute(im,in,16,5,-1,1,0,scratch,words-1).data[4]==10);
        fc5_event result=fc5_execute(im,in,16,5,-1,1,0,scratch,words);
        assert(!memcmp(result.data,expected[i],sizeof result.data));
    }
    assert(!fc5_layouts(src,sizeof src-1,&bad,1) && bad==42);
    free(scratch);
    free(data);
}
