#ifndef FAIRYC_FC5_H
#define FAIRYC_FC5_H
#include <stddef.h>
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
/* Linux AMD64, ABI 1, trusted Brownie host. All pointers are call-scoped,
   naturally aligned, disjoint borrows. The caller owns all storage.
   Allocate workspace and image in raw malloc storage. Do not move or
   serialize an image. No entry accepts external bytecode. */
typedef struct fc5_workspace fc5_workspace;
typedef struct fc5_image fc5_image;
typedef struct { uint32_t data[6]; } fc5_event;
typedef struct { size_t data[14]; } fc5_proof;
typedef struct { size_t data[3]; } fc5_conversion;
typedef struct {
    size_t meta[30];
    uint8_t digest[64];
    size_t image_bytes;
} fc5_description;

size_t fc5_workspace_bytes(void);
size_t fc5_workspace_alignment(void);
size_t fc5_image_alignment(void);
fc5_workspace *fc5_init(void *storage, size_t bytes);
/* Exactly one compile per init. Source length in bytes, 1..65536.
   On success the six words are low, high, Fuel, offset, error, detail. */
fc5_event fc5_compile(fc5_workspace *workspace, const uint8_t *source, size_t bytes);
int fc5_describe(const fc5_workspace *workspace, fc5_description *out);
/* Returns NULL on failure. Discard storage on failure. On success sizes
   holds value slots, view slots, flag bytes and entry base in that order. */
const fc5_image *fc5_freeze(const fc5_workspace *workspace, void *storage,
                            size_t bytes, size_t sizes[4]);
/* Host validates admission, argument slots and the mode before execution.
   Scratch is initialized by the host and measured in 64-bit words. */
fc5_event fc5_execute(const fc5_image *image, const uint8_t *input, size_t bytes,
                      size_t fuel, int64_t until, size_t mode, size_t invalid,
                      uint64_t *scratch, size_t words);
/* Trace words per instruction are 0, 4 or 134. Bounds are absent or
   three i64 words per parameter. Returns zero on invalid capacities. */
int fc5_analyze(const fc5_image *image, size_t input_bytes, size_t *trace,
                size_t trace_words, const int64_t *bounds, size_t bound_words,
                fc5_proof *out);
/* Conversion returns required bytes, error, offset. No partial copy.
   Layout output uses size_t words. Zero means no usable output. */
fc5_conversion fc5_convert(const uint8_t *source, size_t bytes, uint8_t *out, size_t capacity);
size_t fc5_layouts(const uint8_t *source, size_t bytes, size_t *out, size_t words);
#ifdef __cplusplus
}
#endif
#endif
