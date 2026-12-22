OUTPUT_FORMAT(elf64-x86-64)
ENTRY(_start)
PHDRS {
    code PT_LOAD FLAGS(5);
    constants PT_LOAD FLAGS(4);
    data PT_LOAD FLAGS(6);
}
SECTIONS {
    . = 0xffffffff80000000;
    .text : { KEEP(*(.text.boot)) *(.text .text.*) } :code
    .rodata ALIGN(4096) : { *(.rodata .rodata.*) } :constants
    .data ALIGN(4096) : { KEEP(*(.limine_requests)) *(.data .data.*) } :data
    .bss ALIGN(4096) (NOLOAD) : {
        __bss_start = .;
        *(.bss .bss.*)
        . = ALIGN(16);
        __bss_end = .;
        . += 65536;
        __stack_top = .;
    } :data
    ASSERT(__stack_top <= 0xffffffff81000000, "image exceeds 16 MiB")
    /DISCARD/ : { *(.eh_frame .eh_frame.* .comment .note.*) }
}
