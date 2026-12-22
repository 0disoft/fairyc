# OpenSBI enters S-mode with a0 = hart ID, a1 = DTB physical address.
.attribute stack_align, 16
.section .text.boot,"ax",@progbits
.globl _start
.option push
.option norelax
_start:
    rdtime s2
    csrw sie, zero
    csrc sstatus, 2
    la t0, .Lfail
    csrw stvec, t0
    la sp, __stack_top
    csrr t0, satp
    bnez t0, .Lfail
    bnez a0, .Lfail
    li t0, 0x84000000
    bltu a1, t0, .Lfail
    li t0, 0x87fffff8
    bgtu a1, t0, .Lfail
    andi t0, a1, 7
    bnez t0, .Lfail
    lwu t0, 0(a1)
    li t1, 0xedfe0dd0
    bne t0, t1, .Lfail
    la t0, __bss_start
    la t1, __bss_end
    sd sp, 0(t0)
.Lclear:
    bgeu t0, t1, .Lenter
    sd zero, 0(t0)
    addi t0, t0, 8
    j .Lclear
.Lenter:
    la t0, __bss_start
    ld t1, 0(t0)
    bnez t1, .Lfail
    la t0, __stack_bottom
    sd sp, 0(t0)
    la t0, .Lboot
    sd a0, 0(t0)
    sd a1, 8(t0)
#ifdef FAIRY_SV39
    call .Lpages
#endif
#ifdef FAIRY_IRQ_METRICS
    # The first two words belong to the trap window guard and kind.
    la t0, .Lirq_bottom
    addi t0, t0, 16
    la t1, .Lirq_top
    li t2, 0xa5a5a5a5a5a5a5a5
.Lpaint:
    sd t2, 0(t0)
    addi t0, t0, 8
    bltu t0, t1, .Lpaint
#endif
    call main
#ifdef FAIRY_COMBINED
    # Before publishing success, both leases and all four alias PTEs must be clear.
    la t0, .Lowners
    .irp offset,0,8,32,40
        ld t1, \offset(t0)
        bnez t1, .Lfail
    .endr
    la t0, .Lalias0
    .irp offset,0,8,16,24
        ld t1, \offset(t0)
        bnez t1, .Lfail
    .endr
#endif
    rdtime s3
    la t0, __stack_bottom
    ld t1, 0(t0)
    bne t1, sp, .Lfail
    bnez a0, .Lfail
#ifdef FAIRY_IRQ_METRICS
    la t0, .Lirq_bottom
    addi t0, t0, 16
    la t1, .Lirq_top
    li t2, 0xa5a5a5a5a5a5a5a5
.Lwater:
    bgeu t0, t1, .Ldepth
    ld t3, 0(t0)
    bne t3, t2, .Ldepth
    addi t0, t0, 8
    j .Lwater
.Ldepth:
    sub s4, t1, t0
    la a0, .Lstack_msg
    call .Lprint
    mv a0, s4
    call .Lhex
    li a0, 10
    call .Lput
#endif
    sub s3, s3, s2
    la a0, .Lok
    call .Lprint
    mv a0, s2
    call .Lhex
    li a0, 32
    call .Lput
    mv a0, s3
    call .Lhex
    li a0, 10
    call .Lput
    li a1, 0
    j .Lshutdown
.balign 4
.Lfail:
    la a0, .Lbad
    call .Lprint
    li a1, 1
.Lshutdown:
    li a0, 0
    li a6, 0
    li a7, 0x53525354
    ecall
    # A returning SRST did not shut down. The host timeout must fail.
.Lhalt:
    wfi
    j .Lhalt
.globl board_hart
board_hart:
    la t0, .Lboot
    ld a0, 0(t0)
    ret
.globl board_dtb
board_dtb:
    la t0, .Lboot
    ld a0, 8(t0)
    ret
.Lprint:
    mv t2, ra
    mv t3, a0
.Lnext:
    lbu a0, 0(t3)
    beqz a0, .Ldone
    call .Lput
    addi t3, t3, 1
    j .Lnext
.Ldone:
    jr t2
.Lhex:
    mv t2, ra
    mv t3, a0
    li t4, 16
.Ldigit:
    srli a0, t3, 60
    li t5, 10
    bltu a0, t5, .Ldecimal
    addi a0, a0, 39
.Ldecimal:
    addi a0, a0, 48
    call .Lput
    slli t3, t3, 4
    addi t4, t4, -1
    bnez t4, .Ldigit
    jr t2
.Lput:
    li t0, 0x10000000
.Lwait:
    lbu t1, 5(t0)
    andi t1, t1, 32
    beqz t1, .Lwait
    sb a0, 0(t0)
    ret
.option pop
.section .rodata.boot,"a",@progbits
#ifdef FAIRY_IRQ_METRICS
.Lstack_msg: .asciz "IRQ-STACK "
.Lcycles_msg: .asciz "IRQ-CYCLES "
.Lfault_msg: .asciz "PAGE-RETURN "
#endif
.Lok: .asciz "FAIRY-RV64 OK "
.Lbad: .asciz "FAIRY-RV64 FAIL\n"
.section .bss.boot,"aw",@nobits
.balign 8
.Lboot: .skip 16
