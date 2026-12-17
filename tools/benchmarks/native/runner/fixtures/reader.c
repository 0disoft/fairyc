#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
static unsigned char data[16];
uint8_t *chunk(void) { return data; }
uintptr_t read_chunk(void) {
    static FILE *f;
    if (!f) f = fopen("sample.txt","rb");
    if (!f) abort();
    size_t n = fread(data,1,sizeof data,f);
    if (ferror(f)) abort();
    if (!n && fclose(f)) abort();
    return n;
}
int32_t report_counts(uintptr_t lines, uintptr_t hits) {
    return printf("lines=%zu matches=%zu\n",(size_t)lines,(size_t)hits)<0;
}
