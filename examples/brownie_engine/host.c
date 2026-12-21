#include "engine.c"
#include <string.h>

enum { OK, ARGUMENT, LIMIT, COMPILE, DENIED, REVOKED, DEADLINE };
enum { LOW, HIGH, USED, OFFSET, ERROR, DETAIL };
typedef struct {
    __typeof__(engine_instruction()) code[4096];
    __typeof__(engine_function()) functions[128];
    int64_t pool[4096];
    uintptr_t sites[4096], sizes[4], count, nf, constants;
    uint32_t fuel, bound;
} Plan;

static Plan slots[2];
static uint32_t generation, polls, event[6];
static uint8_t source[65536];
static uintptr_t length;
static int64_t values[4096];
static uintptr_t bases[4096], lengths[4096], frames[128];
static uint8_t flags[4096];

// A synchronous, fuel-bounded instance. Poll units are logical, not wall time.
uint32_t bc5_expired(int64_t until) { return ++polls >= (uint64_t)until; }
uint32_t bc5_stopped(void) { return generation == 0; }
int64_t bc5_lane16(const uint8_t *p, uintptr_t i, uintptr_t op, uintptr_t arg) { __builtin_trap(); }
int64_t bc5_lane32(const uint8_t *p, uintptr_t i, uintptr_t op, uintptr_t arg) { __builtin_trap(); }

uint32_t fairy_begin(void) { length = 0; return sizeof source; }
uint32_t fairy_push(uint32_t byte) {
    if (byte > 255 || length >= sizeof source) return 0;
    source[length++] = byte;
    return length;
}
static int matches(uintptr_t start, uintptr_t end, const char *name) {
    return start <= end && end <= length && end-start == strlen(name)
        && !memcmp(source+start, name, end-start);
}
#define IMAGE(p) (fy_struct_slice){(p)->code,(p)->count}, (fy_i64_slice){(p)->pool,(p)->constants}, \
    (fy_usize_slice){(p)->sites,(p)->count}, (fy_struct_slice){(p)->functions,(p)->nf}

uint32_t fairy_prepare(uint32_t fuel) {
    memset(event,0,sizeof event);
    if (!length || !fuel || fuel>16000000 || generation==UINT32_MAX) return ARGUMENT;
    static __typeof__(engine_empty()) workspace;
    workspace = engine_empty();
    __auto_type compiled = engine_compile(&workspace,source,length);
    memcpy(event, compiled.data, sizeof event);
    if (event[ERROR]) return COMPILE;
    Plan *p = &slots[(generation+1)&1];
    uintptr_t meta[30]={0};
    uint8_t digest[64];
    p->constants = engine_describe(&workspace,(fy_mut_usize_slice){meta,30},(fy_mut_byte_slice){digest,64});
    p->count=meta[0]; p->nf=meta[1];
    if (!p->count || p->count>4096 || p->constants>p->count || !p->nf || p->nf>128) return LIMIT;
    if (meta[2]!=2 || meta[3]!=1 || meta[6]!=1 || meta[9]!=1 ||
        !matches(meta[4],meta[5],"move_x") || !matches(meta[7],meta[8],"x") ||
        !matches(meta[10],meta[11],"dx")) return ARGUMENT;
    if (!engine_freeze(&workspace,(fy_mut_struct_slice){p->code,p->count},
        (fy_mut_i64_slice){p->pool,p->constants},(fy_mut_usize_slice){p->sites,p->count},
        (fy_mut_struct_slice){p->functions,p->nf},(fy_mut_usize_slice){p->sizes,4})) return LIMIT;
    if (p->sizes[0]>4096 || p->sizes[1]>4096 || p->sizes[2]>4096 ||
        p->sizes[3]>p->sizes[0] || p->sizes[0]-p->sizes[3]<2) return LIMIT;
    __auto_type proof = engine_prove(IMAGE(p),16,(fy_mut_usize_slice){0,0},(fy_i64_slice){0,0});
    p->bound=proof.data[0];
    if (!p->bound || p->bound>fuel) return DENIED;
    p->fuel=fuel;
    generation++;
    return OK;
}
uint32_t fairy_generation(void) { return generation; }
uint32_t fairy_bound(void) { return generation ? slots[generation&1].bound : 0; }
uint32_t fairy_event(uint32_t i) { if(i>=6) __builtin_trap(); return event[i]; }
uint32_t fairy_tick(uint32_t expected, int32_t x, int32_t dx) {
    memset(event,0,sizeof event);
    if (!generation || expected != generation) return REVOKED;
    const Plan *p=&slots[generation&1];
    int64_t input[2]={x,dx};
    values[p->sizes[3]]=x;
    values[p->sizes[3]+1]=dx;
    polls=0;
    __auto_type result=engine_execute(IMAGE(p),(const uint8_t*)input,16,p->fuel,(int64_t)p->fuel+1,1,0,
        (fy_mut_i64_slice){values,p->sizes[0]},(fy_mut_usize_slice){bases,p->sizes[1]},
        (fy_mut_usize_slice){lengths,p->sizes[1]},(fy_mut_byte_slice){flags,p->sizes[2]},
        (fy_mut_usize_slice){frames,p->nf-1});
    memcpy(event,result.data,sizeof event);
    if (event[USED]>p->bound) return DENIED;
    return event[ERROR]==30 ? DEADLINE : OK;
}
int64_t fairy_roundtrip(int64_t x) {
    return bc5_cell_from_words(bc5_cell_low(x),bc5_cell_high(x));
}
