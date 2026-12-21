OUTPUT_ARCH(riscv)
ENTRY(_start)
PHDRS {
  code PT_LOAD FLAGS(5);
  constants PT_LOAD FLAGS(4);
  state PT_LOAD FLAGS(6);
}
SECTIONS {
  . = 0x80200000;
  .text : { KEEP(*(.text.boot)) *(.text .text.*) } :code
  .rodata ALIGN(4096) : { *(.rodata .rodata.* .srodata .srodata.*) } :constants
  .data ALIGN(4096) : { *(.data .data.* .sdata .sdata.*) } :state
  .bss ALIGN(4096) (NOLOAD) : {
    __bss_start = .;
    *(.bss.boot .bss .bss.* .sbss .sbss.*)
    . = ALIGN(8);
    __bss_end = .;
  } :state
  .stack ALIGN(4096) (NOLOAD) : {
    __stack_bottom = .;
    . += 65536;
    __stack_top = .;
  } :state
  ASSERT(__stack_top <= 0x84000000, "kernel exceeds reserved region")
  /DISCARD/ : { *(.eh_frame .eh_frame.* .comment .note.*) }
}
