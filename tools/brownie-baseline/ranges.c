// Signed ranges crossing zero and unaligned, full-width cell rows.
#include "brownie_v5.h"
#include <assert.h>
#include <string.h>

int main(void) {
    bc5_api api;
    bc5_analysis_v3 analysis;
    assert(!bc_get_api_v5(5,sizeof api,&api));
    assert(!bc5_query_extension(BC5_EXT_ANALYSIS,3,sizeof analysis,&analysis));
    const uint8_t rule[]="rule id(x: i64): i64 { return x }";
    bc5_image *im;
    bc5_descriptor d;
    bc5_result e;
    assert(!api.compile(rule,sizeof rule-1,&im,&d,&e));
    bc5_approval grant={.generation=1,.limits={BC5_FUEL_MAX,5000,8}};
    memcpy(grant.digest,d.digest,64);
    const int64_t bounds[][2]={{-2,3},{INT64_MIN,-1},{0,INT64_MAX},{INT64_MIN,INT64_MAX}};
    const int64_t inputs[]={INT64_MIN,-3,-2,-1,0,3,4,INT64_MAX};
    for(size_t i=0;i<sizeof bounds/sizeof *bounds;i++){
        bc5_plan *plan;
        bc5_range range={0,(uint64_t)bounds[i][0],(uint64_t)bounds[i][1]};
        assert(!analysis.approve_ranges(im,&grant,&range,1,&plan));
        for(size_t j=0;j<sizeof inputs/sizeof *inputs;j++){
            _Alignas(8) uint8_t row[9];
            memcpy(row+1,&inputs[j],8);
            uint32_t status=api.execute(plan,&grant.limits,row+1,8,&e);
            if(inputs[j]<bounds[i][0] || inputs[j]>bounds[i][1])assert(status==BC5_DENIED);
            else assert(!status && e.outcome==BC5_RETURN && e.value==inputs[j]);
        }
        api.drop_plan(plan);
    }
    api.drop_image(im);
}
