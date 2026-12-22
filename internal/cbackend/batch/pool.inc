#include <pthread.h>
#include <time.h>

// Only the owner submits or closes. The mutex hands immutable frame data
// to the pool and joins all edits before the owner inspects result slots.
struct fy_slot { uint32_t start, end, code, row, reason; };
static struct {
    pthread_mutex_t lock;
    pthread_cond_t ready, done;
    pthread_t threads[FY_WORKERS];
    unsigned live, pending, generation, stop;
    struct fy_slot slots[FY_WORKERS];
    const _Atomic uint32_t *cancel;
    uint64_t deadline;
    uint32_t count;
    unsigned char snapshot[FY_INPUT * FY_CAPACITY];
} fy_frame = { .lock = PTHREAD_MUTEX_INITIALIZER, .ready = PTHREAD_COND_INITIALIZER,
               .done = PTHREAD_COND_INITIALIZER };

static uint64_t fy_now(void) {
    struct timespec t;
    if (clock_gettime(CLOCK_MONOTONIC, &t)) return UINT64_MAX;
    return (uint64_t)t.tv_sec * 1000000000 + t.tv_nsec;
}

static uint32_t fy_interrupted(void) {
    if (fy_frame.cancel && atomic_load(fy_frame.cancel)) return FY_CANCELLED;
    return fy_frame.deadline && fy_now() >= fy_frame.deadline ? FY_TIMEOUT : FY_OK;
}

static void fy_chunk(struct fy_slot *s) {
    unsigned char *dst = fy_buffers[fy_front ^ 1u];
#ifdef FY_BATCH_TRAPS
    if (setjmp(fy_escape)) {
        s->code = FY_TRAP;
        s->reason = fy_category;
        return;
    }
#endif
    for (uint32_t i = s->start; i < s->end; ) {
        if (!((i - s->start) % 64) && (s->code = fy_interrupted())) return;
        s->row = i;
#ifdef FY_VECTOR_ROWS
        if (i + 4 <= s->end) {
            fy_four(fy_frame.snapshot, dst, i, fy_frame.count);
            i += 4;
            continue;
        }
#endif
        s->reason = fy_row(fy_frame.snapshot, dst, i++, fy_frame.count);
        if (s->reason) { s->code = FY_ROW; return; }
    }
}

static void *fy_thread(void *slot) {
    unsigned seen = 0;
    pthread_mutex_lock(&fy_frame.lock);
    for (;;) {
        while (!fy_frame.stop && seen == fy_frame.generation)
            pthread_cond_wait(&fy_frame.ready, &fy_frame.lock);
        if (fy_frame.stop) break;
        seen = fy_frame.generation;
        pthread_mutex_unlock(&fy_frame.lock);
        fy_chunk(slot);
        pthread_mutex_lock(&fy_frame.lock);
        if (!--fy_frame.pending) pthread_cond_signal(&fy_frame.done);
    }
    pthread_mutex_unlock(&fy_frame.lock);
    return NULL;
}

static void fy_shutdown(void) {
    pthread_mutex_lock(&fy_frame.lock);
    fy_frame.stop = 1;
    pthread_cond_broadcast(&fy_frame.ready);
    pthread_mutex_unlock(&fy_frame.lock);
    while (fy_frame.live) pthread_join(fy_frame.threads[--fy_frame.live], NULL);
    fy_frame.stop = fy_frame.generation = 0;
}

#ifdef FY_FRAME_PROFILE
struct fy_frame_times fy_frame_last;
#define FY_MARK(field) do { uint64_t end = fy_now(); fy_frame_last.field = end - stamp; stamp = end; } while (0)
#else
#define FY_MARK(field) ((void)0)
#endif

uint32_t fy_frame_run(uint32_t h, uint32_t n, const void *input, uint32_t bytes,
                      void *output, uint32_t capacity, const _Atomic uint32_t *cancel,
                      uint32_t timeout_ms) {
    if (n <= 1 && !cancel && !timeout_ms)
        return fy_batch_run(h,n,input,bytes,output,capacity);
    uint32_t rc = fy_spans(h,n,input,bytes,output,capacity);
    if (rc || !n) return rc;
    fy_frame.cancel = cancel;
    fy_frame.count = n;
    fy_frame.deadline = 0;
    if (timeout_ms) {
        uint64_t now = fy_now();
        if (now == UINT64_MAX) return FY_WORKER;
        fy_frame.deadline = now + (uint64_t)timeout_ms * 1000000;
    }
    if ((rc = fy_interrupted())) return rc;
#ifdef FY_FRAME_PROFILE
    uint64_t stamp = fy_now();
#endif
    memcpy(fy_frame.snapshot, input, bytes);
    FY_MARK(snapshot_ns);
#ifdef FY_PADDED_OUTPUT
    memset(fy_buffers[fy_front ^ 1u], 0, capacity);
#endif
    for (unsigned i = 0; i < FY_WORKERS; ++i)
        fy_frame.slots[i] = (struct fy_slot){ .start = n * fy_cuts[i] / 8,
                                            .end = n * fy_cuts[i+1] / 8 };
    if (!fy_frame.live) for (unsigned next = 1; next < FY_WORKERS; ++next) {
        unsigned i = next - 1;
        if (pthread_create(&fy_frame.threads[i], NULL, fy_thread, &fy_frame.slots[i+1])) {
            fy_shutdown();
            return FY_WORKER;
        }
        ++fy_frame.live;
    }
    pthread_mutex_lock(&fy_frame.lock);
    fy_frame.pending = fy_frame.live;
    ++fy_frame.generation;
    pthread_cond_broadcast(&fy_frame.ready);
    pthread_mutex_unlock(&fy_frame.lock);
    FY_MARK(dispatch_ns);
    fy_chunk(&fy_frame.slots[0]);
    FY_MARK(caller_ns);
    pthread_mutex_lock(&fy_frame.lock);
    while (fy_frame.pending) pthread_cond_wait(&fy_frame.done, &fy_frame.lock);
    pthread_mutex_unlock(&fy_frame.lock);
    FY_MARK(join_ns);
    if ((rc = fy_interrupted())) return rc;
    for (unsigned i = 0; i < FY_WORKERS; ++i) {
        struct fy_slot s = fy_frame.slots[i];
        if (s.code) {
            if (s.code == FY_ROW || s.code == FY_TRAP) {
                fy_failed = s.row;
                fy_reason = s.reason;
            }
            return s.code;
        }
    }
    fy_size = capacity;
    fy_front ^= 1u;
#ifdef FY_FRAME_PROFILE
    stamp = fy_now();
#endif
    memcpy(output, fy_buffers[fy_front], capacity);
    FY_MARK(copy_ns);
    return FY_OK;
}
