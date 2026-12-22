# Each intermediate PTE is V only. Hardware leaves have A and D preset.
.section .text.boot,"ax",@progbits
.option push
.option norelax
.macro branch_pte table, index, child
    la t0, \table
    la t1, \child
    srli t1, t1, 2
    ori t1, t1, 1
    sd t1, (8*\index)(t0)
.endm

.Lpages:
    branch_pte .Lroot, 0, .Lio1
    branch_pte .Lio1, 128, .Lio0
    la t0, .Lio0
    li t1, 0x040000c7
    sd t1, 0(t0)
    branch_pte .Lroot, 1, .Lalias1
    branch_pte .Lalias1, 0, .Lalias0
    branch_pte .Lroot, 2, .Lkernel1
    branch_pte .Lkernel1, 1, .Lkernel0
    la t0, .Lkernel0
    la t1, _start
    la t2, __stack_top
    li t3, 4096
    la a0, __ro_start
    la a1, __rw_start
    la a2, .Lframes
    la a3, .Lframes_end
.Lidentity:
    bltu t1, a2, .Lleaf
    bltu t1, a3, .Lskip
.Lleaf:
    li t4, 0xcb
    bltu t1, a0, .Linstall
    li t4, 0xc3
    bltu t1, a1, .Linstall
    li t4, 0xc7
.Linstall:
    srli t5, t1, 2
    or t5, t5, t4
    sd t5, 0(t0)
.Lskip:
    add t1, t1, t3
    addi t0, t0, 8
    bltu t1, t2, .Lidentity
    la t0, .Lroot
    srli t0, t0, 12
    li t1, 0x8000000000000000
    or t0, t0, t1
    sfence.vma
    csrw satp, t0
    sfence.vma
    csrr t1, satp
    bne t0, t1, .Lfail
    ret

# Two records: owner, mapping, alias slot, unused. Tokens encode
# a non-repeating epoch, kind and frame index. No pointer crosses the ABI.
.macro record
    andi t0, a0, 1
    slli t1, t0, 5
    la t2, .Lowners
    add t1, t1, t2
.endm
.macro fresh kind
    la t2, .Lepoch
    ld t3, 0(t2)
    addi t3, t3, 4
    beqz t3, .Lnone
    sd t3, 0(t2)
    ori a0, t3, \kind
    or a0, a0, t0
.endm

.globl board_take
board_take:
    li t0, 1
    bgtu a0, t0, .Lnone
    record
    ld t2, 0(t1)
    bnez t2, .Lnone
    fresh 0
    # Scrub through a private temporary slot before publishing ownership.
    la t2, .Lframes
    slli t3, t0, 12
    add t2, t2, t3
    srli t2, t2, 2
    ori t2, t2, 0xc7
    la t3, .Lalias0
    sd t2, 24(t3)
    li t4, 0x40003000
    sfence.vma t4, zero
    li t5, 512
.Lscrub:
    sd zero, 0(t4)
    addi t4, t4, 8
    addi t5, t5, -1
    bnez t5, .Lscrub
    sd zero, 24(t3)
    li t4, 0x40003000
    sfence.vma t4, zero
    sd a0, 0(t1)
    ret

.globl board_return
board_return:
    beqz a0, .Lreject
    record
    ld t2, 0(t1)
    bne t2, a0, .Lreject
    ld t2, 8(t1)
    bnez t2, .Lreject
    sd zero, 0(t1)
.Lnone:
    li a0, 0
    ret
.Lreject:
    li a0, -1
    ret

.globl board_attach
board_attach:
    beqz a0, .Lnone
    li t0, 1
    bgtu a1, t0, .Lnone
    # Only R, RW or RX. Never writable and executable.
    li t0, 5
    bgtu a2, t0, .Lnone
    andi t0, a2, 1
    beqz t0, .Lnone
    record
    ld t2, 0(t1)
    bne t2, a0, .Lnone
    ld t2, 8(t1)
    bnez t2, .Lnone
    la t4, .Lalias0
    slli t5, a1, 3
    add t4, t4, t5
    ld t5, 0(t4)
    bnez t5, .Lnone
    fresh 2
    la t2, .Lframes
    slli t3, t0, 12
    add t2, t2, t3
    srli t2, t2, 2
    slli a2, a2, 1
    ori a2, a2, 0xc1
    or t2, t2, a2
    sd t2, 0(t4)
    sfence.vma
    fence.i
    sd a1, 16(t1)
    sd a0, 8(t1)
    ret

.globl board_detach
board_detach:
    beqz a0, .Lreject
    record
    ld t2, 8(t1)
    bne t2, a0, .Lreject
    ld t2, 16(t1)
    slli t2, t2, 3
    la t3, .Lalias0
    add t3, t3, t2
    sd zero, 0(t3)
    sfence.vma
    sd zero, 8(t1)
    j .Lnone

# Fixed board self-tests only. A trap must match cause, address and PC.
.globl board_probe
board_probe:
    li t4, 0x40000000
    beqz a0, .Lseed_page
    li t0, 1
    beq a0, t0, .Lreadonly
    li t0, 2
    beq a0, t0, .Lexecute
    li t0, 3
    beq a0, t0, .Lguard
    li t0, 4
    beq a0, t0, .Lunmapped
    li t0, 5
    beq a0, t0, .Lnoexec
    li t0, 6
    bne a0, t0, .Lreject
    ld t0, 0(t4)
    bnez t0, .Lfail
    j .Lnone
.Lseed_page:
    # addi a0,zero,42; ret
    li t0, 0x0000806702a00513
    sd t0, 0(t4)
    ld t1, 0(t4)
    bne t0, t1, .Lfail
    j .Lnone
.Lexecute:
    jr t4
.Lguard:
    li t4, 0x40002000
.Lunmapped:
    li t3, 13
    la t5, .Lload
    j .Lexpect
.Lreadonly:
    li t3, 15
    la t5, .Lstore
    j .Lexpect
.Lnoexec:
    li t3, 12
    mv t5, t4
.Lexpect:
#ifdef FAIRY_COMBINED
    trap_window 1
#else
    la t0, .Lfault
    csrw stvec, t0
#endif
    mv a2, ra
    la ra, .Lfail
    jr t5
.Lload:
    ld t0, 0(t4)
    j .Lfail
.Lstore:
    sd zero, 0(t4)
    j .Lfail
#ifdef FAIRY_COMBINED
.Lpage_trap:
    # The common entry saved all registers and left t3..t5 intact.
    beqz t2, .Lfail
#else
.balign 4
.Lfault:
    la t0, .Lfail
    csrw stvec, t0
    csrr t0, scause
#endif
    bne t0, t3, .Lfail
    csrr t0, stval
    bne t0, t4, .Lfail
    csrr t0, sepc
    bne t0, t5, .Lfail
    la t0, .Lresume_page
#ifdef FAIRY_COMBINED
    sd t0, 0(sp)
    j .Ltrap_return
#else
    csrw sepc, t0
    sret
#endif
.Lresume_page:
#ifdef FAIRY_IRQ_METRICS
    # The print helpers clobber t0..t5 but preserve the argument registers.
    mv a3, t3
    mv a4, t4
    la a0, .Lfault_msg
    call .Lprint
    mv a0, a3
    call .Lhex
    li a0, 32
    call .Lput
    mv a0, a4
    call .Lhex
    li a0, 10
    call .Lput
#endif
    mv ra, a2
    j .Lnone
.option pop

.section .bss.boot,"aw",@nobits
.balign 4096
.Lroot: .skip 4096
.Lkernel1: .skip 4096
.Lkernel0: .skip 4096
.Lio1: .skip 4096
.Lio0: .skip 4096
.Lalias1: .skip 4096
.Lalias0: .skip 4096
.Lframes: .skip 8192
.Lframes_end:
.Lowners: .skip 64
.section .data,"aw",@progbits
.balign 8
.Lepoch: .quad 0
