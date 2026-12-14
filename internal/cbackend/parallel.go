package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/hir"
	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/parallel"
)

const parallelSupport = `
#include <pthread.h>
#include <stdlib.h>
#include <string.h>
typedef struct { void (*run)(void *); void *arg; } fy_job;
typedef struct { fy_job *jobs; unsigned count; unsigned next; } fy_queue;
/* A partitioned executable shares one admission lock and one team. */
typedef struct {
    pthread_mutex_t gate, lock;
    pthread_cond_t ready, done;
    pthread_t threads[3];
    fy_queue *queue;
    unsigned long long generation;
    unsigned count, remaining, initialized, stop;
} fy_pool_state;
__attribute__((weak,visibility("hidden"))) fy_pool_state fy_pool = {
    .gate=PTHREAD_MUTEX_INITIALIZER, .lock=PTHREAD_MUTEX_INITIALIZER,
    .ready=PTHREAD_COND_INITIALIZER, .done=PTHREAD_COND_INITIALIZER
};
static void *fy_worker(void *arg) {
    fy_queue *q = (fy_queue *)arg;
    for (;;) {
        unsigned i = __atomic_fetch_add(&q->next, 1u, __ATOMIC_RELAXED);
        if (i >= q->count) break;
        q->jobs[i].run(q->jobs[i].arg);
    }
    return NULL;
}
static void *fy_pool_worker(void *unused) {
    (void)unused;
    unsigned long long seen = 0;
    pthread_mutex_lock(&fy_pool.lock);
    for (;;) {
        while (!fy_pool.stop && seen == fy_pool.generation)
            pthread_cond_wait(&fy_pool.ready,&fy_pool.lock);
        if (fy_pool.stop) break;
        seen = fy_pool.generation;
        fy_queue *q = fy_pool.queue;
        pthread_mutex_unlock(&fy_pool.lock);
        fy_worker(q);
        pthread_mutex_lock(&fy_pool.lock);
        if (!--fy_pool.remaining) pthread_cond_signal(&fy_pool.done);
    }
    pthread_mutex_unlock(&fy_pool.lock);
    return NULL;
}
static void fy_pool_stop(void) {
    pthread_mutex_lock(&fy_pool.lock);
    fy_pool.stop = 1;
    pthread_cond_broadcast(&fy_pool.ready);
    pthread_mutex_unlock(&fy_pool.lock);
    while (fy_pool.count) pthread_join(fy_pool.threads[--fy_pool.count],NULL);
}
static inline void fy_join(fy_job *jobs, unsigned count) {
    fy_queue q = {jobs,count,0};
    const char *policy = getenv("FAIRYC_PARALLEL");
    if (count < 2 || (policy && !strcmp(policy,"serial")) || pthread_mutex_trylock(&fy_pool.gate)) {
        fy_worker(&q);
        return;
    }
    if (policy && !strcmp(policy,"pool")) {
        pthread_mutex_lock(&fy_pool.lock);
        if (!fy_pool.initialized) {
            fy_pool.initialized = 1;
            if (!atexit(fy_pool_stop)) {
                while (fy_pool.count < 3 && !pthread_create(&fy_pool.threads[fy_pool.count],NULL,fy_pool_worker,NULL))
                    ++fy_pool.count;
            }
        }
        fy_pool.queue = &q;
        fy_pool.remaining = fy_pool.count;
        ++fy_pool.generation;
        pthread_cond_broadcast(&fy_pool.ready);
        pthread_mutex_unlock(&fy_pool.lock);
        fy_worker(&q);
        pthread_mutex_lock(&fy_pool.lock);
        while (fy_pool.remaining) pthread_cond_wait(&fy_pool.done,&fy_pool.lock);
        fy_pool.queue = NULL;
        pthread_mutex_unlock(&fy_pool.lock);
    } else {
        pthread_t workers[3];
        unsigned n = 0;
        while (n < 3 && n+1 < count && !pthread_create(&workers[n],NULL,fy_worker,&q)) ++n;
        fy_worker(&q);
        while (n) if (pthread_join(workers[--n],NULL)) abort();
    }
    pthread_mutex_unlock(&fy_pool.gate);
}
`

func (e *emitter) parallelAdapters(out *strings.Builder, index int) (string, error) {
	var locals strings.Builder
	if !mir.HasParallel(&e.analysis.functions[index]) {
		return "", nil
	}
	fmt.Fprintf(&locals, "    fy_job fy_tasks[%d]; unsigned fy_count = 0;\n", parallel.MaxJobs)
	for _, block := range e.analysis.functions[index].Blocks {
		for _, op := range block.Operations {
			if !mir.IsAtomicJob(op) {
				continue
			}
			typ, err := e.analysis.cValueType(op.OwnerType)
			if err != nil {
				return "", err
			}
			result, err := e.analysis.cValueType(op.Type)
			if err != nil {
				return "", err
			}
			var args [3]string
			args[0] = "(*(" + typ + " *)p)"
			for i, v := range op.Operands[1:] {
				args[i+1], err = cOperand(v)
				if err != nil {
					return "", err
				}
			}
			fmt.Fprintf(out, "static inline void fy_atomic_task_%d_%d(void *p) { %s fy_l_%d;\n", index, op.DestinationLocal, result, op.DestinationLocal)
			if err := emitHardware(out, op, args); err != nil {
				return "", err
			}
			fmt.Fprintf(out, "    (void)fy_l_%d;\n}\n", op.DestinationLocal)
		}
		t := block.Terminator
		if t.Kind != mir.TerminatorCall || t.Parallel == nil {
			continue
		}
		callee, ok := e.analysis.bySymbol[t.Callee]
		if !ok || len(t.Arguments) != len(e.analysis.functions[callee].ParameterTypes) {
			return "", fmt.Errorf("invalid parallel target")
		}
		worker := e.analysis.functions[callee]
		name := fmt.Sprintf("fy_task_%d_%d", index, block.ID)
		fmt.Fprint(out, "typedef struct { ")
		var args []string
		for i, param := range worker.ParameterTypes {
			typ, err := e.analysis.cValueType(param)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(out, "%s a%d; ", typ, i)
			args = append(args, fmt.Sprintf("a->a%d", i))
		}
		assign := ""
		if worker.ResultType != hir.TypeVoid {
			typ, err := e.analysis.cValueType(worker.ResultType)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(out, "%s *result; ", typ)
			assign = "*a->result = "
		}
		fmt.Fprintf(out, "} %s_args;\nstatic inline void %s(void *p) { %s_args *a = p; %sfy_fn_%d(%s); }\n", name, name, name, assign, callee, strings.Join(args, ", "))
		fmt.Fprintf(&locals, "    %s_args fy_arg_%d;\n", name, block.ID)
	}
	return locals.String(), nil
}

func (e *emitter) enqueue(out *strings.Builder, index int, id mir.BlockID, t mir.Terminator, next mir.BlockID) error {
	for i, v := range t.Arguments {
		value, err := cOperand(v)
		if err != nil {
			return err
		}
		field := fmt.Sprintf("fy_arg_%d.a%d", id, i)
		fmt.Fprintf(out, "    %s = %s;\n", field, value)
		if a := t.Parallel.Args[i]; a.Range {
			if a.Split != 0 {
				cut := e.analysis.functions[index].Parameters[a.Split-1]
				fmt.Fprintf(out, "    if (!fy_l_%d || fy_l_%d >= %s.length) %s;\n", cut, cut, field, e.trapCall("FY_TRAP_BOUNDS", t.Span))
				if a.Right {
					fmt.Fprintf(out, "    %s.data += fy_l_%d; %s.length -= fy_l_%d;\n", field, cut, field, cut)
				} else {
					fmt.Fprintf(out, "    %s.length = fy_l_%d;\n", field, cut)
				}
			} else {
				if a.Slice {
					fmt.Fprintf(out, "    if (UINT64_C(%d) > %s.length) %s;\n", a.End, field, e.trapCall("FY_TRAP_BOUNDS", t.Span))
				}
				fmt.Fprintf(out, "    %s.data += %d; %s.length = %d;\n", field, a.Start, field, a.End-a.Start)
			}
		}
	}
	if t.DestinationLocal != mir.NoLocal {
		fmt.Fprintf(out, "    fy_arg_%d.result = &fy_l_%d;\n", id, t.DestinationLocal)
	}
	fmt.Fprintf(out, "    fy_tasks[fy_count++] = (fy_job){fy_task_%d_%d, &fy_arg_%d};\n", index, id, id)
	if t.Parallel.Position.Join {
		out.WriteString("    fy_join(fy_tasks, fy_count); fy_count = 0;\n")
	}
	fmt.Fprintf(out, "    goto fy_b_%d;\n", next)
	return nil
}
