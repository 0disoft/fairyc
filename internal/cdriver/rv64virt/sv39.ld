__ro_start = ADDR(.rodata);
__rw_start = ADDR(.data);
ASSERT(__stack_top <= 0x80400000, "Sv39 identity window exceeds 2 MiB")
