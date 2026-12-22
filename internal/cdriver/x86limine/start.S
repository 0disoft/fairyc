# Limine base revision 3, x86-64 long mode.
.section .limine_requests,"aw"
.balign 8
.quad 0xf6b8f4b39de7d1ae, 0xfabbbde89e0a533f
.quad 0x785c6ed015d3e316, 0x181e920a7852b9d9
.quad 0xf9562b2d5c95a6c8, 0x6a7b384944536bdc
.Lrevision: .quad 3
.quad 0xadc0e0531bb10d03, 0x9572709f31764c62

.section .text.boot,"ax"
.code64
.globl _start
_start:
    cli
    cld
    lea __stack_top(%rip), %rsp
    cmpq $0, .Lrevision(%rip)
    jne .Lfail
    mov $0xc0000080, %ecx
    rdmsr
    test $0x400, %eax
    jz .Lfail
    lea __bss_start(%rip), %rdi
    lea __bss_end(%rip), %rcx
    sub %rdi, %rcx
    xor %eax, %eax
    rep stosb
    lea .Lidt(%rip), %rdi
    xor %ecx, %ecx
.Lgate:
    lea .Lfail(%rip), %rax
    cmp $14, %ecx
    jne .Linstall
    lea .Lpf(%rip), %rax
.Linstall:
    mov %ax, (%rdi)
    mov %cs, 2(%rdi)
    movw $0x8e00, 4(%rdi)
    shr $16, %rax
    mov %ax, 6(%rdi)
    shr $16, %rax
    mov %eax, 8(%rdi)
    add $16, %rdi
    inc %ecx
    cmp $256, %ecx
    jne .Lgate
    lidt .Lidtr(%rip)
    mov %cr0, %rax
    or $0x10000, %rax
    mov %rax, %cr0
    call main
    test %eax, %eax
    jne .Lfail
    cmpb $1, .Lobserved(%rip)
    jne .Lfail
    lea .Lok(%rip), %rsi
    mov $16, %ebx
    jmp .Lprint

.globl board_protect
board_protect:
    cmpb $0, .Lobserved(%rip)
    jne .Lfail
.Lwrite:
    movb $0, .Lconstant(%rip)
    jmp .Lfail
.Lresume:
    cmpb $42, .Lconstant(%rip)
    jne .Lfail
    mov $42, %eax
    ret

.Lpf:
    cmpq $3, (%rsp)
    jne .Lfail
    lea .Lwrite(%rip), %rax
    cmp %rax, 8(%rsp)
    jne .Lfail
    mov %cr2, %rax
    lea .Lconstant(%rip), %rcx
    cmp %rcx, %rax
    jne .Lfail
    movb $1, .Lobserved(%rip)
    add $8, %rsp
    lea .Lresume(%rip), %rax
    mov %rax, (%rsp)
    iretq

.Lfail:
    lea .Lbad(%rip), %rsi
    mov $17, %ebx
.Lprint:
    lodsb
    test %al, %al
    jz .Lexit
    outb %al, $0xe9
    jmp .Lprint
.Lexit:
    mov %ebx, %eax
    outl %eax, $0xf4
    cli
.Lhalt:
    hlt
    jmp .Lhalt
.section .rodata,"a"
.Lconstant: .byte 42
.Lidtr: .word 4095
.quad .Lidt
.Lok: .asciz "FAIRY-X64 LONG IDT WP-PF OK\n"
.Lbad: .asciz "FAIRY-X64 FAIL\n"
.section .bss,"aw",@nobits
.balign 16
.Lidt: .skip 4096
.Lobserved: .skip 1
