package llvmbackend

import "github.com/0disoft/fairyc/internal/mir"

// The caller has excluded zero counts, null ranges and forbidden overlap.
// Volatile byte accesses keep LLVM from folding loops back into libc calls.
// They do not grant MMIO or synchronization semantics to the source API.
func (b *builder) bareMemory(o mir.Operation, dst, src, n string) {
	switch o.Operator {
	case "mem_zero", "mem_set":
		b.fillBareBytes(dst, src, n)
	case "mem_copy", "mem_move":
		b.unit.Declarations["fy_bare_move"] = bareMove
		b.line("  call void @fy_bare_move(ptr %s, ptr %s, i64 %s)", dst, src, n)
	case "mem_compare":
		b.unit.Declarations["fy_bare_compare"] = bareCompare
		b.store(o.DestinationLocal, b.temp("call i32 @fy_bare_compare(ptr %s, ptr %s, i64 %s)", dst, src, n))
	}
}

const bareFill = `define internal void @fy_bare_fill(ptr %dst, i8 %value, i64 %n) noredzone nounwind {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %loop ]
  %p = getelementptr i8, ptr %dst, i64 %i
  store volatile i8 %value, ptr %p, align 1
  %next = add i64 %i, 1
  %done = icmp eq i64 %next, %n
  br i1 %done, label %end, label %loop
end:
  ret void
}`

const bareMove = `define internal void @fy_bare_move(ptr %dst, ptr %src, i64 %n) noredzone nounwind {
entry:
  %backwards = icmp ugt ptr %dst, %src
  %last = sub i64 %n, 1
  %first = select i1 %backwards, i64 %last, i64 0
  %step = select i1 %backwards, i64 -1, i64 1
  br label %loop
loop:
  %i = phi i64 [ %first, %entry ], [ %next, %loop ]
  %remaining = phi i64 [ %n, %entry ], [ %left, %loop ]
  %from = getelementptr i8, ptr %src, i64 %i
  %to = getelementptr i8, ptr %dst, i64 %i
  %value = load volatile i8, ptr %from, align 1
  store volatile i8 %value, ptr %to, align 1
  %next = add i64 %i, %step
  %left = sub i64 %remaining, 1
  %done = icmp eq i64 %left, 0
  br i1 %done, label %end, label %loop
end:
  ret void
}`

const bareCompare = `define internal i32 @fy_bare_compare(ptr %a, ptr %b, i64 %n) noredzone nounwind {
entry:
  br label %loop
loop:
  %i = phi i64 [ 0, %entry ], [ %next, %equal ]
  %p = getelementptr i8, ptr %a, i64 %i
  %q = getelementptr i8, ptr %b, i64 %i
  %x = load volatile i8, ptr %p, align 1
  %y = load volatile i8, ptr %q, align 1
  %same = icmp eq i8 %x, %y
  br i1 %same, label %equal, label %different
different:
  %lt = icmp ult i8 %x, %y
  %order = select i1 %lt, i32 -1, i32 1
  ret i32 %order
equal:
  %next = add i64 %i, 1
  %done = icmp eq i64 %next, %n
  br i1 %done, label %end, label %loop
end:
  ret i32 0
}`

func (b *builder) fillBareBytes(dst, src, n string) {
	b.unit.Declarations["fy_bare_fill"] = bareFill
	b.line("  call void @fy_bare_fill(ptr %s, i8 %s, i64 %s)", dst, src, n)
}
