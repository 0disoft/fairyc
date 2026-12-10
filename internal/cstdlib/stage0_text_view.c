//go:build ignore

#include <stddef.h>
#include <stdint.h>

enum fy_std_text_status_v0 {
    FY_STD_TEXT_OK_V0 = 0,
    FY_STD_TEXT_INVALID_UTF8_V0 = 1,
    FY_STD_TEXT_INVALID_BOUNDARY_V0 = 2,
    FY_STD_TEXT_INVALID_ARGUMENT_V0 = 3,
    FY_STD_TEXT_INTERIOR_NUL_V0 = 4,
    FY_STD_TEXT_TRUNCATED_UTF8_V0 = 5
};

struct fy_std_text_view_v0 {
    const uint8_t *data;
    size_t length;
};

static int fy_std_text_is_continuation_v0(uint8_t byte) {
    return (byte & UINT8_C(0xc0)) == UINT8_C(0x80);
}

static uint32_t fy_std_text_scan_v0(const uint8_t *data, size_t length, size_t *valid_prefix_len) {
    if (data == NULL && length != 0) {
        return FY_STD_TEXT_INVALID_ARGUMENT_V0;
    }
    size_t index = 0;
    uint32_t status = FY_STD_TEXT_OK_V0;
    while (index < length) {
        uint8_t first = data[index];
        if (first <= UINT8_C(0x7f)) {
            index++;
            continue;
        }
        size_t width;
        if (first >= UINT8_C(0xc2) && first <= UINT8_C(0xdf)) {
            width = 2;
        } else if (first >= UINT8_C(0xe0) && first <= UINT8_C(0xef)) {
            width = 3;
        } else if (first >= UINT8_C(0xf0) && first <= UINT8_C(0xf4)) {
            width = 4;
        } else {
            status = FY_STD_TEXT_INVALID_UTF8_V0;
            break;
        }

        /* Validate every available byte before classifying a short sequence. */
        size_t remaining = length - index;
        if (remaining < 2) {
            status = FY_STD_TEXT_TRUNCATED_UTF8_V0;
            break;
        }
        uint8_t second = data[index + 1];
        if (!fy_std_text_is_continuation_v0(second) ||
            (first == UINT8_C(0xe0) && second < UINT8_C(0xa0)) ||
            (first == UINT8_C(0xed) && second > UINT8_C(0x9f)) ||
            (first == UINT8_C(0xf0) && second < UINT8_C(0x90)) ||
            (first == UINT8_C(0xf4) && second > UINT8_C(0x8f))) {
            status = FY_STD_TEXT_INVALID_UTF8_V0;
            break;
        }
        for (size_t offset = 2; offset < width; offset++) {
            if (offset >= remaining) {
                status = FY_STD_TEXT_TRUNCATED_UTF8_V0;
                break;
            }
            if (!fy_std_text_is_continuation_v0(data[index + offset])) {
                status = FY_STD_TEXT_INVALID_UTF8_V0;
                break;
            }
        }
        if (status != FY_STD_TEXT_OK_V0) {
            break;
        }
        index += width;
    }
    if (valid_prefix_len != NULL) {
        *valid_prefix_len = index;
    }
    return status;
}

uint32_t fy_std_text_utf8_valid_v0(const uint8_t *data, size_t length) {
    return fy_std_text_scan_v0(data, length, NULL) == FY_STD_TEXT_OK_V0;
}

uint32_t fy_std_text_scan_utf8_v0(const uint8_t *data, size_t length, size_t *valid_prefix_len) {
    if (valid_prefix_len == NULL) {
        return FY_STD_TEXT_INVALID_ARGUMENT_V0;
    }
    return fy_std_text_scan_v0(data, length, valid_prefix_len);
}

uint32_t fy_std_text_validate_utf8_v0(
    const uint8_t *data,
    size_t length,
    struct fy_std_text_view_v0 *output
) {
    if (output == NULL || (data == NULL && length != 0)) {
        return FY_STD_TEXT_INVALID_ARGUMENT_V0;
    }
    if (!fy_std_text_utf8_valid_v0(data, length)) {
        return FY_STD_TEXT_INVALID_UTF8_V0;
    }
    output->data = length == 0 ? NULL : data;
    output->length = length;
    return FY_STD_TEXT_OK_V0;
}

uint32_t fy_std_text_slice_v0(
    const struct fy_std_text_view_v0 *input,
    size_t start,
    size_t end,
    struct fy_std_text_view_v0 *output
) {
    if (input == NULL || output == NULL ||
        !fy_std_text_utf8_valid_v0(input->data, input->length)) {
        return FY_STD_TEXT_INVALID_ARGUMENT_V0;
    }
    if (start > end || end > input->length) {
        return FY_STD_TEXT_INVALID_BOUNDARY_V0;
    }
    if ((start != 0 && start != input->length && fy_std_text_is_continuation_v0(input->data[start])) ||
        (end != 0 && end != input->length && fy_std_text_is_continuation_v0(input->data[end]))) {
        return FY_STD_TEXT_INVALID_BOUNDARY_V0;
    }
    output->data = start == end ? NULL : input->data + start;
    output->length = end - start;
    return FY_STD_TEXT_OK_V0;
}
