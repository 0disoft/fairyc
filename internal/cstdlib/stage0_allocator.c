//go:build ignore

/* The control block is stable even when the Fairy owner moves. Only the
 * authenticated SDK can create and resize descriptors of this exact shape. */
struct fy_allocator_v1 {
    uint32_t policy;
    size_t limit, count, stride, cursor, live;
    unsigned char *storage, *used;
    struct fy_allocator_hooks_v1 hooks;
};

struct fy_allocated_v1 {
    void *owner, *data;
    size_t length, bytes, alignment;
};

void *fy_private_vector_allocator_new_v1(uint32_t policy, size_t limit, size_t count, void *hooks) {
    if (policy > 4 || (policy == 4 && !hooks)) return NULL;
    struct fy_allocator_v1 *a = FY_STD_SYSTEM_HEAP_MALLOC_V0(sizeof *a);
    if (!a) return NULL;
    *a = (struct fy_allocator_v1){0};
    a->policy = policy;
    if (policy == 0) return a;
    if (policy == 4) {
        memcpy(&a->hooks, hooks, sizeof a->hooks);
        if (!a->hooks.resize) goto fail;
        return a;
    }
    if (!limit || !count) goto fail;
    a->limit = limit;
    a->count = count;
    a->stride = limit;
    if (policy == 3) {
        size_t mask = FY_STD_SYSTEM_HEAP_MAX_ALIGNMENT_V0 - 1;
        if (limit > SIZE_MAX - mask) goto fail;
        a->stride = (limit + mask) & ~mask;
        if (count > SIZE_MAX / a->stride) goto fail;
    }
    a->storage = FY_STD_SYSTEM_HEAP_MALLOC_V0(count * a->stride);
    if (!a->storage) goto fail;
    if (policy != 2) {
        a->used = FY_STD_SYSTEM_HEAP_MALLOC_V0(count);
        if (!a->used) goto fail;
        memset(a->used, 0, count);
    }
    return a;
fail:
    FY_STD_SYSTEM_HEAP_FREE_V0(a->storage);
    FY_STD_SYSTEM_HEAP_FREE_V0(a);
    return NULL;
}

uint32_t fy_private_vector_allocator_drop_v1(void *owner) {
    struct fy_allocator_v1 *a = owner;
    if (!a || a->live) return FY_STD_ALLOC_INVALID_ARGUMENT_V0;
    if (a->hooks.destroy) a->hooks.destroy(a->hooks.context);
    FY_STD_SYSTEM_HEAP_FREE_V0(a->used);
    FY_STD_SYSTEM_HEAP_FREE_V0(a->storage);
    FY_STD_SYSTEM_HEAP_FREE_V0(a);
    return FY_STD_ALLOC_OK_V0;
}

uint32_t fy_private_vector_allocator_reset_v1(void *owner) {
    struct fy_allocator_v1 *a = owner;
    if (!a || a->live || a->policy != 2) return FY_STD_ALLOC_INVALID_ARGUMENT_V0;
    a->cursor = 0;
    return FY_STD_ALLOC_OK_V0;
}

static void *fy_allocator_bump_v1(struct fy_allocator_v1 *a, unsigned char *old,
                                  size_t before, size_t size, size_t alignment) {
    if (!size) return NULL;
    if (old && size <= before) return old;
    if (old && old + before == a->storage + a->cursor) {
        if (size - before > a->limit - a->cursor) return NULL;
        a->cursor += size - before;
        return old;
    }
    size_t padding = (0 - a->cursor) & (alignment - 1);
    if (padding > a->limit - a->cursor || size > a->limit - a->cursor - padding) return NULL;
    unsigned char *next = a->storage + a->cursor + padding;
    if (before) memcpy(next, old, before);
    a->cursor += padding + size;
    return next;
}

static void *fy_allocator_slot_v1(struct fy_allocator_v1 *a, unsigned char *old, size_t size) {
    if (size > a->limit) return NULL;
    if (old) {
        if (size) return old;
        size_t index = (size_t)(old - a->storage) / a->stride;
        a->used[index] = 0;
        a->cursor = index;
        return NULL;
    }
    if (a->live == a->count) return NULL;
    while (a->used[a->cursor]) {
        if (++a->cursor == a->count) a->cursor = 0;
    }
    a->used[a->cursor] = 1;
    return a->storage + a->cursor * a->stride;
}

uint32_t fy_private_vector_allocator_resize_v1(void *storage, size_t size, uint32_t buffer) {
    struct fy_allocated_v1 value;
    memcpy(&value, storage, sizeof value);
    struct fy_allocator_v1 *a = value.owner;
    if (!a || !fy_std_system_heap_alignment_supported_v0(value.alignment))
        return FY_STD_ALLOC_INVALID_ARGUMENT_V0;
    if (size == value.bytes) return FY_STD_ALLOC_OK_V0;
    void *next;
    if (a->policy == 0) {
        struct fy_std_system_heap_block_v0 block = {value.data, value.bytes, value.bytes ? value.alignment : 0};
        uint32_t status = fy_std_system_heap_resize_v0(&block, size, value.alignment);
        if (status) return status;
        next = block.data;
    } else if (a->policy == 4) {
        next = a->hooks.resize(a->hooks.context, value.data, value.bytes, size, value.alignment);
    } else if (a->policy == 2) {
        next = fy_allocator_bump_v1(a, value.data, value.bytes, size, value.alignment);
    } else {
        next = fy_allocator_slot_v1(a, value.data, size);
    }
    if (size && !next) return FY_STD_ALLOC_OUT_OF_MEMORY_V0;
    if (buffer && size > value.bytes)
        memset((unsigned char *)next + value.bytes, 0, size - value.bytes);
    if (!value.bytes) ++a->live;
    if (!size) --a->live;
    value.data = next;
    value.bytes = size;
    if (buffer) value.length = size;
    memcpy(storage, &value, sizeof value);
    return FY_STD_ALLOC_OK_V0;
}

uint32_t fy_private_vector_allocator_length_v1(void *storage, size_t length) {
    struct fy_allocated_v1 value;
    memcpy(&value, storage, sizeof value);
    if (length > value.bytes) return FY_STD_ALLOC_INVALID_ARGUMENT_V0;
    value.length = length;
    memcpy(storage, &value, sizeof value);
    return FY_STD_ALLOC_OK_V0;
}
