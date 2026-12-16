#include "api.h"
#include <stdlib.h>
#include <png.h>
#include <curl/curl.h>

static int live;
int live_handles(void) { return live; }

void *open_image(const unsigned char *data, unsigned long length) {
    png_image image = {0};
    image.version = PNG_IMAGE_VERSION;
    if (!png_image_begin_read_from_memory(&image, data, length)) {
        png_image_free(&image);
        return NULL;
    }
    // Complete the read before the borrowed input leaves scope.
    if (image.width != 1 || image.height != 1) {
        png_image_free(&image);
        return NULL;
    }
    image.format = PNG_FORMAT_RGBA;
    unsigned char *pixel = malloc(4);
    if (!pixel || !png_image_finish_read(&image, NULL, pixel, 0, NULL)) {
        free(pixel);
        png_image_free(&image);
        return NULL;
    }
    png_image_free(&image);
    ++live;
    return pixel;
}

void free_image(void *handle) { --live; free(handle); }

void *open_url(const char *url) {
    CURLU *u = curl_url();
    if (!u) return NULL;
    if (curl_url_set(u, CURLUPART_URL, url, 0) != CURLUE_OK) {
        curl_url_cleanup(u);
        return NULL;
    }
    ++live;
    return u;
}

void free_url(void *handle) { --live; curl_url_cleanup(handle); }
