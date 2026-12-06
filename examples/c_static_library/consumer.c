#include "fairyc_exports.h"
#include <stdio.h>

int main(void) {
    if (fairy_example_minimum(7, -3) != -3 ||
        fairy_example_minimum(INT32_MIN, INT32_MAX) != INT32_MIN ||
        fairy_example_keep_value(INT64_MIN) != INT64_MIN) {
        return 1;
    }
    puts("C ABI v1 consumer passed");
    return 0;
}
