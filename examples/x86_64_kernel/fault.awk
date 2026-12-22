# Read IDTR and CR0 only from the exception record. Earlier firmware
# transitions also print these registers.
function reject() { bad=1; exit 1 }
/v=0e / {
    if (++faults != 1 || !/v=0e e=0003 i=0 cpl=0 .* CR2=ffffffff80001000$/) reject()
    inside=1
    next
}
inside && /v=[0-9a-f][0-9a-f] / { reject() }
inside && /^IDT=/ {
    if (++idt != 1 || $2 != "ffffffff80003000" || $3 != "00000fff") reject()
}
inside && /^CR0=/ {
    # WP is bit 16, the low bit of the fifth hex digit from the right.
    if (idt != 1 || $1 !~ /^CR0=[0-9a-f]*[13579bdf][0-9a-f][0-9a-f][0-9a-f][0-9a-f]$/ || $2 != "CR2=ffffffff80001000") reject()
    wp=1
    inside=0
}
END { if (bad || faults != 1 || idt != 1 || !wp) exit 1 }
