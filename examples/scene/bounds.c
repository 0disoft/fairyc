// Exercise the actual emitted AoS kernel with closed frustum boundaries.
#include "batch.h"
#include <assert.h>
#include <math.h>
#include <string.h>

_Static_assert(FY_INPUT==16 && FY_OUTPUT==8,"unexpected cull3 layout");

int main(void) {
    const float points[][4]={
        {-1.25f,0,0,.25f},{1.25f,0,0,.25f},
        {0,-1.25f,0,.25f},{0,1.25f,0,.25f},
        {0,0,-.25f,.25f},{0,0,1.25f,.25f},
        {-1.251f,0,0,.25f},{1.251f,0,0,.25f},
        {0,-1.251f,0,.25f},{0,1.251f,0,.25f},
        {0,0,-.251f,.25f},{0,0,1.251f,.25f}
    };
    uint32_t output[12][2],last[12][2];
    uint32_t id=fy_batch_open();
    assert(id && !fy_batch_run(id,12,points,sizeof points,output,sizeof output));
    for(int i=0;i<12;i++) assert(!output[i][0] && output[i][1]==(i<6));
    float invalid[2][4]={{0,0,0,0},{0,0,0,-1}};
    for(int i=0;i<=4;i++) {
        if(i) {
            memset(invalid[1],0,sizeof invalid[1]);
            invalid[1][i-1]=NAN;
        }
        assert(fy_batch_run(id,2,invalid,sizeof invalid,last,16)==FY_ROW);
        assert(fy_batch_row(id)==1 && fy_batch_reason(id)==7);
        assert(!fy_batch_read(id,last,sizeof last) && !memcmp(output,last,sizeof output));
    }
    assert(!fy_batch_close(id));
}
