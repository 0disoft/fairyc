// Run the frozen consumer unchanged, then compare additional guarded inputs.
#define main brownie_bulk_suite
#include "abi5_bulk.c"
#undef main
#include <sys/mman.h>
#include <unistd.h>

extern int64_t fairy_lane16(const uint8_t *, uintptr_t, uintptr_t, uintptr_t);
extern int64_t __real_bc5_lane16(const uint8_t *, uintptr_t, uintptr_t, uintptr_t);
extern uint32_t __real_bc5_stopped(void);
extern uint32_t __real_bc5_width(void);
static unsigned polls, stop_at, calls[10];
static int candidate = 1, scalar_only;

uint32_t __wrap_bc5_width(void) {
    return scalar_only ? 1 : __real_bc5_width();
}

uint32_t __wrap_bc5_stopped(void) {
    ++polls;
    return polls == stop_at || __real_bc5_stopped();
}

int64_t __wrap_bc5_lane16(const uint8_t *p, uintptr_t pos, uintptr_t mode, uintptr_t arg) {
    if (mode == 0 || mode == 3 || mode == 5 || mode == 6 || mode == 7 || mode == 9) {
        ++calls[mode];
        if (candidate) return fairy_lane16(p, pos, mode, arg);
    }
    return __real_bc5_lane16(p, pos, mode, arg);
}

static void compare(bc5_plan *plan, bc5_limits *limits, uint8_t *row, size_t n) {
    bc5_result ref, got;
    polls = 0;
    assert(!bc5_execute_mode(1, plan, limits, row, n, &ref));
    unsigned expected = polls;
    for (unsigned k = 0; k < 4; ++k) {
        unsigned width = k == 0 ? 16 : k == 1 ? 32 : 0;
        if (width > __real_bc5_width()) continue;
        scalar_only = k == 3;
        polls = 0;
        assert(!bc5_execute_mode(width, plan, limits, row, n, &got));
        same(ref, got);
        assert(polls == expected);
        scalar_only = 0;
    }
}

static void bench(const char *name, bc5_plan *plan, bc5_limits *limits, uint8_t *row) {
    bc5_result ref, got;
    assert(!bc5_execute_mode(1, plan, limits, row, 65536, &ref) && !ref.outcome);
    const unsigned widths[] = {1,16,16,32};
    const char *paths[] = {"scalar","c16","fairy16","c32"};
    for (unsigned round = 0; round < 7; ++round) {
        for (unsigned j = 0; j < 4; ++j) {
            unsigned i = (round+j)%4;
            if (widths[i] > __real_bc5_width()) continue;
            candidate = i == 2;
            struct timespec a,b;
            assert(!clock_gettime(CLOCK_THREAD_CPUTIME_ID, &a));
            for (unsigned r = 0; r < 20; ++r)
                assert(!bc5_execute_mode(widths[i], plan, limits, row, 65536, &got));
            assert(!clock_gettime(CLOCK_THREAD_CPUTIME_ID, &b));
            same(ref,got);
            printf("sample,%s,%s,%u,%.0f\n",name,paths[i],round,
                ((b.tv_sec-a.tv_sec)*1e9+b.tv_nsec-a.tv_nsec)/20);
        }
    }
    candidate = 1;
}

static void exercise(const char *name, const char *source, uint8_t *end, size_t stride) {
    bc5_image *image;
    bc5_descriptor desc;
    bc5_result result;
    assert(!api.compile((const uint8_t *)source,strlen(source),&image,&desc,&result));
    bc5_approval grant = {.generation=1,.limits={BC5_FUEL_MAX,5000,BC5_INPUT_MAX}};
    memcpy(grant.digest,desc.digest,64);
    bc5_plan *plan;
    assert(!api.approve(image,&grant,&plan));
    const size_t sizes[] = {0,1,15,16,17,31,32,33,255,256,257,65536,1048576};
    for (size_t j=0;j<sizeof sizes/sizeof *sizes;j++) {
        size_t n = sizes[j];
        compare(plan,&grant.limits,end-n,n);
        if (n%stride) compare(plan,&grant.limits,end-n+n%stride,n-n%stride);
    }
    // Only the final byte matches. A short-circuit must not hide later polls.
    size_t n = 1024-1024%stride;
    for (stop_at=1;stop_at<=5;stop_at++) {
        for (unsigned k=0;k<4;k++) {
            if (modes[k]>__real_bc5_width()) continue;
            polls = 0;
            memset(calls,0,sizeof calls);
            assert(bc5_execute_mode(modes[k],plan,&grant.limits,end-n,n,&result)==BC5_DEADLINE);
            assert(polls==stop_at);
            if (modes[k]==16) {
                unsigned blocks = stop_at>2 && stride!=3 ? (stop_at-2)*16 : 0;
                assert(calls[0]+calls[3]+calls[5]+calls[6]+calls[7]+calls[9]==blocks);
            }
        }
    }
    stop_at = 0;
    if (65536%stride==0) bench(name,plan,&grant.limits,end-65536);
    api.drop_plan(plan);
    api.drop_image(image);
}

static void direct(uint8_t *end) {
    uint8_t *p = end-16;
    for (unsigned mask=0;mask<65536;mask++) {
        for (unsigned i=0;i<16;i++) p[i]=(mask>>i)&1;
        assert(fairy_lane16(p,0,3,1)==mask);
        assert(fairy_lane16(p,0,7,1)==__builtin_popcount(mask));
    }
    for (unsigned offset=0;offset<=4;offset++) {
        for (unsigned j=0;j<256;j++) {
            for (unsigned i=0;i<16;i++) p[i]=(uint8_t)(73*i+j);
            assert(fairy_lane16(p,0,9,offset)==__real_bc5_lane16(p,0,9,offset));
        }
    }
    puts("PASS all 65536 masks and biased i32le offsets 0..4");
}

int main(int argc, char **argv) {
    brownie_bulk_suite(argc,argv);
    assert(calls[0] && calls[3] && calls[5] && calls[6] && calls[7] && calls[9]);
    size_t page = sysconf(_SC_PAGESIZE);
    uint8_t *base = mmap(NULL,BC5_INPUT_MAX+page,PROT_READ|PROT_WRITE,MAP_PRIVATE|MAP_ANONYMOUS,-1,0);
    assert(base!=MAP_FAILED);
    uint8_t *end = base + BC5_INPUT_MAX;
    assert(!mprotect(end,page,PROT_NONE));
    direct(end);
    for (size_t i=0;i<BC5_INPUT_MAX;i++) base[i]=1+i%255;
    end[-1]=0;
    exercise("sum","rule s(x: bytes): i64 { return sum(i64,x) }",end,1);
    exercise("find","rule s(x: bytes): index { return find(x,0) }",end,1);
    exercise("count","rule s(x: bytes): index { return count(x,0) }",end,1);
    exercise("u16le","layout P { v: u16le } rule s(x: bytes): i64 { return sum(i64,records[P](x).v) }",end,2);
    exercise("u16be4","layout P { a: u8\nv: u16be\nb: u8 } rule s(x: bytes): i64 { return sum(i64,records[P](x).v) }",end,4);
    exercise("i32le8","layout P { a: u16le\nv: i32le\nb: u16be } rule s(x: bytes): i64 { return sum(i64,records[P](x).v) }",end,8);
    exercise("u16le3","layout P { a: u8\nv: u16le } rule s(x: bytes): i64 { return sum(i64,records[P](x).v) }",end,3);
    assert(!munmap(base,BC5_INPUT_MAX+page));
    puts("PASS guarded tails, scalar fallback, results, fuel and stop polls");
}
