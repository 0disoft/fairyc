#include "png_adapter.h"
#include <png.h>
#include <stdio.h>

/* One writer per scenario. Only the Fairy owner initiates destruction. */
static png_structp writer;
static png_infop info;
static int acquired, destroyed, failed;

static void PNGCBAPI ignore_warning(png_structp png, png_const_charp message) {
    (void)png;
    (void)message;
}

int32_t image_open(int32_t scenario, void **output) {
    *output = NULL;
    if (writer || info) return 1;
    /* An incompatible version exercises libpng's real initialization failure. */
    writer = png_create_write_struct(scenario == 1 ? "0.0.0" : PNG_LIBPNG_VER_STRING,
                                     NULL, NULL, ignore_warning);
    if (!writer) return 1;
    info = png_create_info_struct(writer);
    if (!info) {
        png_destroy_write_struct(&writer, NULL);
        return 1;
    }
    png_set_IHDR(writer, info, 42, 1, 8, PNG_COLOR_TYPE_RGB, PNG_INTERLACE_NONE,
                 PNG_COMPRESSION_TYPE_DEFAULT, PNG_FILTER_TYPE_DEFAULT);
    ++acquired;
    *output = writer;
    return 0;
}

int32_t image_width(void *handle) {
    if (!writer || handle != writer || !info) {
        failed = 1;
        return -1;
    }
    return (int32_t)png_get_image_width(writer, info);
}

int32_t image_close(void *handle) {
    if (!writer || writer != handle || !info) {
        failed = 1;
        return 1;
    }
    png_destroy_write_struct(&writer, &info);
    ++destroyed;
    return 0;
}

int32_t image_report(int32_t scenario, int32_t result) {
    static const char *names[] = {"success", "init-error", "early-return", "transfer"};
    static const int expected[] = {42, -10, -20, 42};
    if (scenario < 0 || scenario >= 4) return 1;
    if (writer || info || acquired != (scenario != 1) || destroyed != acquired ||
        result != expected[scenario]) failed = 1;
    printf("%s result=%d acquired=%d destroyed=%d %s\n", names[scenario],
           (int)result, acquired, destroyed, failed ? "failed" : "ok");
    acquired = destroyed = 0;
    return failed;
}
