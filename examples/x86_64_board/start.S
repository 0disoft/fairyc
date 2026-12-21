# Linux process harness only. A physical board supplies its own stack and exit.
.section .text.boot,"ax",@progbits
.globl _start
_start:
    andq $-16, %rsp
    call main
    movl %eax, %edi
    movl $60, %eax
    syscall
.section .note.GNU-stack,"",@progbits
