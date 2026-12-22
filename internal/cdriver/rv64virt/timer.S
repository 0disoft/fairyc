# Single hart. Only board_timer_wait unmasks STIE. No nesting.
.section .text.boot,"ax",@progbits
.option push
.option norelax
.macro regs op
    .irp n,1,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31
        \op x\n, (8*\n)(sp)
    .endr
.endm

# Both entry windows set a stack guard. The second word records which
# cause may resume. Only the timer window can enable interrupts.
.macro trap_window page
    la t0, .Lirq_bottom
    sd sp, 0(t0)
#ifdef FAIRY_COMBINED
    li t1, \page
    sd t1, 8(t0)
#endif
    la t0, .Lirq_top
    csrw sscratch, t0
    la t0, .Lvector
    csrw stvec, t0
.endm

.globl board_timer_wait
board_timer_wait:
    addi sp, sp, -256
    regs sd
    la t0, .Lsaved
    sd sp, 0(t0)
    trap_window 0
    la t0, .Lticks
    lw t1, 0(t0)
    bnez t1, .Lpending
    call .Larm
.Lpending:
    li t0, 32
    csrw sie, t0
.Lwait_timer:
    csrr t1, sip
    andi t1, t1, 32
    bnez t1, .Lseed
    wfi
    j .Lwait_timer
.Lseed:
    .irp n,1,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31
        li x\n, (0x10000000000 + \n)
    .endr
    csrsi sstatus, 2
.Lresume:
    csrci sstatus, 2
    csrw sscratch, t0
#ifdef FAIRY_IRQ_METRICS
    rdcycle t0
    sd t0, 0(sp)
#endif
    li t0, 0x10000000000
    .irp n,1,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17,18,19,20,21,22,23,24,25,26,27,28,29,30,31
        .if \n != 5
        xor x\n, x\n, t0
        addi x\n, x\n, -\n
        bnez x\n, .Lfail
        .endif
    .endr
    csrr t1, sscratch
    addi t0, t0, 5
    bne t0, t1, .Lfail
    la t0, .Lsaved
    ld t1, 0(t0)
    bne sp, t1, .Lfail
    la t0, .Lirq_bottom
    ld t1, 0(t0)
    bne sp, t1, .Lfail
#ifdef FAIRY_IRQ_METRICS
    # Foreground only. Emit after the integer sentinel checks.
    la a0, .Lcycles_msg
    call .Lprint
    ld a0, 0(sp)
    la t0, .Lentry_cycle
    ld t0, 0(t0)
    sub a0, a0, t0
    call .Lhex
    li a0, 10
    call .Lput
#endif
    regs ld
    addi sp, sp, 256
    la a0, .Lticks
    lw a0, 0(a0)
    ret

.balign 4
.Lvector:
    csrrw sp, sscratch, sp
    addi sp, sp, -256
#ifdef FAIRY_IRQ_METRICS
    sd t0, 40(sp)
    rdcycle t0
    sd t0, 16(sp)
    ld t0, 40(sp)
#endif
    regs sd
#ifdef FAIRY_IRQ_METRICS
    ld t0, 16(sp)
    la t1, .Lentry_cycle
    sd t0, 0(t1)
#endif
    la t0, .Lfail
    csrw stvec, t0
    csrw sie, zero
    csrr t0, sepc
    sd t0, 0(sp)
#ifdef FAIRY_COMBINED
    csrr t0, sscratch
    sd t0, 16(sp)
    la t1, .Lirq_bottom
    ld t2, 0(t1)
    bne t2, t0, .Lfail
    ld t2, 8(t1)
    csrr t0, scause
    bgez t0, .Lpage_trap
    bnez t2, .Lfail
    ld t0, 0(sp)
#endif
    la t1, .Lresume
    bne t0, t1, .Lfail
    csrr t0, scause
    li t1, 0x8000000000000005
    bne t0, t1, .Lfail
#ifndef FAIRY_COMBINED
    csrr t0, sscratch
    sd t0, 16(sp)
#endif
    la t0, .Lticks
    lw a1, 0(t0)
    addiw a1, a1, 1
    blez a1, .Lfail
    sw a1, 0(t0)
    la a0, .Lqueue
    call fy_timer_event
    bnez a0, .Lfail
    call .Larm
.Ltrap_return:
    ld t0, 0(sp)
    csrw sepc, t0
    ld t0, 16(sp)
    csrw sscratch, t0
    regs ld
    addi sp, sp, 256
    csrrw sp, sscratch, sp
    sret

.Larm:
    rdtime a0
    addi a0, a0, 100
    li a6, 0
    li a7, 0x54494d45
    ecall
    bnez a0, .Lfail
    ret

.globl board_timer_stop
board_timer_stop:
    li a0, -1
    li a6, 0
    li a7, 0x54494d45
    ecall
    bnez a0, .Lfail
    la t0, .Lticks
    sw zero, 0(t0)
    ret

.globl board_pop
board_pop:
    la t0, .Lqueue
    ld t1, 0(t0)
    beqz t1, .Lempty
    li t3, 64
    bgtu t1, t3, .Lfail
    ld t2, 16(t0)
    bgeu t2, t3, .Lfail
    slli t3, t2, 3
    add t3, t0, t3
    ld a0, 24(t3)
    addi t2, t2, 1
    andi t2, t2, 63
    sd t2, 16(t0)
    addi t1, t1, -1
    sd t1, 0(t0)
    ret
.Lempty:
    li a0, -1
    ret
.globl board_dropped
board_dropped:
    la t0, .Lqueue
    ld a0, 8(t0)
    ret
.option pop

.section .bss.boot,"aw",@nobits
.balign 16
.Lirq_bottom: .skip 16384
.Lirq_top:
#ifdef FAIRY_IRQ_METRICS
.Lentry_cycle: .skip 8
#endif
.Lsaved: .skip 8
.Lticks: .skip 4
.balign 8
.Lqueue: .skip 536
