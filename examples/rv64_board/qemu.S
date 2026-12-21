# Linux user-mode test harness only. The emulator supplies the stack.
.globl _start
_start:
    call main
    li a7, 93
    ecall
