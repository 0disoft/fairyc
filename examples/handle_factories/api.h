void *open_image(const unsigned char *data, unsigned long length);
void free_image(void *handle);
void *open_url(const char *url);
void free_url(void *handle);
int live_handles(void);
