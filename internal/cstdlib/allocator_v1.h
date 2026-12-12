#ifndef FAIRYC_ALLOCATOR_V1_H
#define FAIRYC_ALLOCATOR_V1_H
#include <stddef.h>

/* Return NULL on allocation failure, leaving the old allocation live.
 * For new_size == 0 release the block and return NULL. On success preserve
 * the common prefix and supply at least the requested alignment. */
struct fy_allocator_hooks_v1 {
    void *context;
    void *(*resize)(void *context, void *data, size_t old_size,
                    size_t new_size, size_t alignment);
    void (*destroy)(void *context);
};
#endif
