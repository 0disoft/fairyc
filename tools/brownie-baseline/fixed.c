// The reviewed C codec only defines division for a nonzero divisor.
#include "cell_codec.h"
#include "fairyc_exports.h"
#include <assert.h>
#include <inttypes.h>
#include <stdio.h>

int main(void) {
    const uint64_t values[]={0,1,2,3,UINT32_MAX,UINT64_C(1)<<32,
        (UINT64_C(1)<<53)+1,INT64_MAX,UINT64_C(1)<<63,(UINT64_C(1)<<63)+1,UINT64_MAX};
    int64_t (*const codec[])(int64_t,int64_t)={bc5_add,bc5_sub,bc5_mul,bc5_div,bc5_rem};
    for(size_t i=0;i<sizeof values/sizeof *values;i++) {
        for(size_t j=0;j<sizeof values/sizeof *values;j++) {
            uint64_t x=values[i], y=values[j];
            for(uint32_t op=0;op<5;op++) {
                uint32_t status=fairy_status(op,x,y);
                uint64_t n=fairy_calculate(op,x,y);
                if(op<3 || y) assert(n==(uint64_t)codec[op](bc5_bits(x),bc5_bits(y)));
                else assert(status==2 && n==0);
                printf("%u %" PRIu64 " %" PRIu64 " %" PRIu64 " %u\n",op,x,y,n,status);
            }
        }
    }
}
