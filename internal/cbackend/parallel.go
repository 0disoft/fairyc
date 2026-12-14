package cbackend

import (
	"fmt"
	"strings"

	"github.com/0disoft/fairyc/internal/mir"
	"github.com/0disoft/fairyc/internal/parallel"
)

const parallelSupport = `
#include <pthread.h>
#include <stdlib.h>
typedef struct { void (*run)(void *); void *arg; } fy_job;
typedef struct { fy_job *jobs; unsigned count; unsigned next; } fy_queue;
static _Thread_local unsigned fy_worker_depth;
static void *fy_worker(void *arg) {
    fy_queue *q = (fy_queue *)arg;
    ++fy_worker_depth;
    for (;;) {
        unsigned i = __atomic_fetch_add(&q->next, 1u, __ATOMIC_RELAXED);
        if (i >= q->count) break;
        q->jobs[i].run(q->jobs[i].arg);
    }
    --fy_worker_depth;
    return NULL;
}
static inline void fy_join(fy_job *jobs, unsigned count) {
    fy_queue q = {jobs,count,0};
    pthread_t workers[3];
    unsigned n = 0;
    if (!fy_worker_depth) {
        while (n < 3 && n+1 < count && !pthread_create(&workers[n],NULL,fy_worker,&q)) ++n;
    }
    fy_worker(&q);
    while (n) if (pthread_join(workers[--n],NULL)) abort();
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
			value, err := cOperand(op.Operands[1])
			if err != nil {
				return "", err
			}
			_, order, _ := strings.Cut(op.Operator, ".")
			fmt.Fprintf(out, "static inline void fy_atomic_task_%d_%d(void *p) { (void)__atomic_fetch_add((%s *)p, %s, __ATOMIC_%s); }\n", index, op.DestinationLocal, typ, value, strings.ToUpper(order))
		}
		t := block.Terminator
		if t.Kind != mir.TerminatorCall || t.Parallel == nil {
			continue
		}
		callee, ok := e.analysis.bySymbol[t.Callee]
		if !ok || len(t.Arguments) != 1 || len(e.analysis.functions[callee].ParameterTypes) != 1 {
			return "", fmt.Errorf("invalid parallel target")
		}
		typ, err := e.analysis.cValueType(e.analysis.functions[callee].ParameterTypes[0])
		if err != nil {
			return "", err
		}
		fmt.Fprintf(out, "static inline void fy_task_%d_%d(void *p) { fy_fn_%d(*(%s *)p); }\n", index, block.ID, callee, typ)
		fmt.Fprintf(&locals, "    %s fy_arg_%d;\n", typ, block.ID)
	}
	return locals.String(), nil
}
func (e *emitter) enqueue(out *strings.Builder, index int, id mir.BlockID, t mir.Terminator, next mir.BlockID) error {
	value, err := cOperand(t.Arguments[0])
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "    fy_arg_%d = %s;\n    fy_tasks[fy_count++] = (fy_job){fy_task_%d_%d, &fy_arg_%d};\n", id, value, index, id, id)
	if t.Parallel.Position.Join {
		out.WriteString("    fy_join(fy_tasks, fy_count); fy_count = 0;\n")
	}
	fmt.Fprintf(out, "    goto fy_b_%d;\n", next)
	return nil
}
