# Only the transmit byte and line status byte are registered.
.section .text.boot,"ax",@progbits
.globl board_map
board_map:
    li t0, 1
    bne a1, t0, .Ldeny
    li t1, 0x10000005
    beq a0, t1, .Lreadable
    li t1, 0x10000000
    bne a0, t1, .Ldeny
    li t0, 2
.Lreadable:
    bne a2, t0, .Ldeny
    la t1, .Lmapped
    lbu t2, 0(t1)
    or t2, t2, t0
    sb t2, 0(t1)
    mv a0, t0
    ret
.Ldeny:
    li a0, 0
    ret

.globl board_read
board_read:
    li t0, 1
    bne a0, t0, .Linvalid
    la t1, .Lmapped
    lbu t1, 0(t1)
    and t1, t1, t0
    beqz t1, .Linvalid
    li t1, 0x10000000
    fence iorw, iorw
    lbu a0, 5(t1)
    fence iorw, iorw
    ret

.globl board_write
board_write:
    li t0, 2
    bne a0, t0, .Linvalid
    la t1, .Lmapped
    lbu t1, 0(t1)
    and t1, t1, t0
    beqz t1, .Linvalid
    li t1, 255
    bgtu a1, t1, .Linvalid
    li t1, 0x10000000
    fence iorw, iorw
    sb a1, 0(t1)
    fence iorw, iorw
    li a0, 0
    ret
.Linvalid:
    li a0, -1
    ret
.section .bss.boot,"aw",@nobits
.Lmapped: .skip 1
