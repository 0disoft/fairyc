#include <stdint.h>
#include <stdio.h>
#ifdef _WIN32
#include <windows.h>
#include "fairyc_exports.h"
#else
#include <dlfcn.h>
#ifdef __cplusplus
extern "C"
#endif
int32_t fairy_answer(int32_t);
#endif

int main(void) {
#ifdef _WIN32
    HMODULE module = GetModuleHandleW(L"fairyc_exports.dll");
    if (!module || GetProcAddress(module, "offset")) return 1;
#else
    if (dlsym(RTLD_DEFAULT, "offset")) return 1;
#endif
    if (fairy_answer(40) != 42) return 2;
    if (fairy_answer(INT32_MIN) != INT32_MIN + 2) return 3;
    if (fairy_answer(INT32_MAX - 2) != INT32_MAX) return 4;
    if (fairy_answer(INT32_MAX) != -1) return 5;
    puts("42 -2147483646 2147483647 -1");
    return 0;
}
