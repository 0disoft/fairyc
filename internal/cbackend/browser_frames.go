package cbackend

import (
	"fmt"
	"strings"
)

// The selected Fairy function computes one coordinate. Only the completed
// back buffer becomes visible. A trapping kernel never reaches the swap.
func appendFrameAPI(header, body *strings.Builder, symbols []string, functions *[]BrowserFunction, batch bool) []string {
	body.WriteString(`
static int32_t fy_frames[2][65536][4];
static uint32_t fy_count, fy_front, fy_generation;
`)
	add := func(name, params, code string) {
		inputs := []string{}
		result := "u32"
		switch name {
		case "init":
			inputs = []string{"u32"}
			result = "generation"
		case "tick":
			inputs = []string{"i32", "generation"}
			result = "generation"
		case "tick_batch", "apply_positions":
			inputs = []string{"byte-length", "generation"}
			result = "generation"
		case "generation":
			result = "generation"
		case "offset", "input_offset":
			result = "offset"
		case "bytes":
			result = "byte-length"
		}
		symbol := "fairy_frame_" + name
		*functions = append(*functions, BrowserFunction{Symbol: symbol, Parameters: inputs, Result: result})
		symbols = append(symbols, symbol)
		signature := fmt.Sprintf("uint32_t %s(%s)", symbol, params)
		fmt.Fprintf(header, "%s;\n", signature)
		fmt.Fprintf(body, "%s {\n    %s\n}\n", signature, code)
	}
	if batch {
		add("version", "void", "return 2;")
	} else {
		add("version", "void", "return 1;")
	}
	add("capacity", "void", "return sizeof(fy_frames[0]) / sizeof(fy_frames[0][0]);")
	add("init", "uint32_t count", `if (fy_count || !count || count > fairy_frame_capacity() || fy_generation == UINT32_MAX) return 0;
    fy_front = 0;
    fy_count = count;
    return ++fy_generation;`)
	add("offset", "void", "return fy_count ? (uint32_t)(uintptr_t)fy_frames[fy_front] : 0;")
	add("bytes", "void", "return fy_count * sizeof(fy_frames[0][0]);")
	add("generation", "void", "return fy_count ? fy_generation : 0;")
	if batch {
		body.WriteString(`
static int32_t fy_frame_input[65536][2];
static uint32_t fy_update_frames(uint32_t bytes, uint32_t expected, int absolute) {
    if (!fy_count || bytes != fy_count * sizeof(fy_frame_input[0]) ||
        expected != fy_generation || fy_generation == UINT32_MAX) return 0;
    uint32_t back = fy_front ^ 1;
    for (uint32_t i = 0; i < fy_count; ++i) {
        const int32_t *src = fy_frames[fy_front][i];
        const int32_t *input = fy_frame_input[i];
        int32_t *dst = fy_frames[back][i];
        dst[0] = absolute ? input[0] : fairy_step(src[0], input[0]);
        dst[1] = absolute ? input[1] : fairy_step(src[1], input[1]);
        dst[2] = src[2];
        dst[3] = src[3];
    }
    fy_front = back;
    return ++fy_generation;
}
`)
		add("input_offset", "void", "return fy_count ? (uint32_t)(uintptr_t)fy_frame_input : 0;")
		add("tick_batch", "uint32_t bytes, uint32_t expected", "return fy_update_frames(bytes, expected, 0);")
		add("apply_positions", "uint32_t bytes, uint32_t expected", "return fy_update_frames(bytes, expected, 1);")
	} else {
		add("tick", "int32_t delta, uint32_t expected", `if (!fy_count || expected != fy_generation || fy_generation == UINT32_MAX) return 0;
    uint32_t back = fy_front ^ 1;
    for (uint32_t i = 0; i < fy_count; ++i) {
        const int32_t *src = fy_frames[fy_front][i];
        int32_t *dst = fy_frames[back][i];
        dst[0] = fairy_step(src[0], delta);
        for (uint32_t j = 1; j < 4; ++j) dst[j] = src[j];
    }
    fy_front = back;
    return ++fy_generation;`)
	}
	add("shutdown", "void", `if (!fy_count) return 0;
    fy_count = 0;
    return 1;`)
	return symbols
}
