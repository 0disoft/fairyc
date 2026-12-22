// C11 host for the FGP1/FGP2 sprite profile. Callbacks run on ProcessEvents.
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <time.h>
#ifdef FY_X11
#include <X11/Xlib.h>
#elif defined(_WIN32) && defined(FY_GAME)
#define WIN32_LEAN_AND_MEAN
#include <windows.h>
#endif
#include <webgpu/webgpu.h>

#ifdef _WIN32
#define BACKEND WGPUBackendType_D3D12
#else
#define BACKEND WGPUBackendType_Vulkan
#endif

#define REQUIRE(x)                                                             \
  do {                                                                         \
    if (!(x)) {                                                                \
      fprintf(stderr, "failed at line %d: %s\n", __LINE__, #x);                \
      exit(1);                                                                 \
    }                                                                          \
  } while (0)
#define STR(s) ((WGPUStringView){s, WGPU_STRLEN})

typedef struct {
  uint32_t *words, *base;
  uint32_t width, height, revision, pitch;
  size_t length, tail;
  char *shader;
} Scene;
typedef struct {
  WGPUBuffer vertices, storage, uniforms;
  size_t bytes;
  int busy;
} Slot;
typedef struct {
  Slot slots[3];
  uint32_t revision;
  WGPUSurface surface;
#ifdef FY_X11
  Display *display;
  Window window;
#elif defined(_WIN32) && defined(FY_GAME)
  HWND window;
#endif
  WGPUInstance instance;
  WGPUAdapter adapter;
  WGPUDevice device;
  WGPUQueue queue;
  WGPURenderPipeline pipeline;
  uint64_t id, generation, serial;
  int lost;
} Session;
typedef struct {
  Session *session;
  uint64_t id, generation, serial;
  Slot *slot;
  uint32_t revision;
  WGPUBuffer read;
  WGPUTexture image;
  WGPUBindGroup group;
  WGPUCommandBuffer commands;
  int done, mapped, retired, failed;
} Frame;

static void *load(const char *path, size_t *size) {
  FILE *f = fopen(path, "rb");
  REQUIRE(f && fseek(f, 0, SEEK_END) == 0);
  long n = ftell(f);
  REQUIRE(n > 0 && n <= 16777216);
  rewind(f);
  char *p = malloc((size_t)n + 1);
  REQUIRE(p && fread(p, 1, n, f) == (size_t)n);
  fclose(f);
  p[n] = 0;
  *size = n;
  return p;
}
static Scene parse(const char *path) {
  size_t bytes;
  uint32_t *base = load(path, &bytes), *w = base;
  REQUIRE(bytes % 4 == 0 && bytes >= 12);
  uint32_t revision = 0;
  if (base[0] == 0x32504746) {
    REQUIRE(bytes >= 32 && base[1] && base[1] <= INT32_MAX && base[2] == 1 &&
            base[3] == 16u * base[7] && base[4] == 32 && base[5] == 16);
    revision = base[1];
    w += 5;
    bytes -= 20;
  } else
    REQUIRE(base[0] == 0x31504746);
  REQUIRE(w[1] == 1 && w[2] && w[2] <= 65536);
  size_t length = bytes / 4, t = 3 + 4 * w[2];
  REQUIRE(length >= t + 21 && (length - t - 18) % 3 == 0 && w[t] == 2 &&
          w[t + 3] == 3 && w[t + 4] == 4 && w[length - 1] == 6);
  for (size_t i = t + 17; i < length - 1; i += 3)
    REQUIRE(w[i] == 5 && w[i + 2] && w[i + 2] <= w[2] &&
            w[i + 1] <= w[2] - w[i + 2]);
  uint32_t width = w[t + 1], height = w[t + 2];
  if (revision) {
    float size[2];
    memcpy(size, w + t + 5, 8);
    REQUIRE(width && height && width <= 4096 && height <= 4096 &&
            size[0] == width && size[1] == height);
  } else
    REQUIRE(width == 64 && height == 64);
  return (Scene){w,      base,     width,
                 height, revision, ((width + 63) / 64) * 256,
                 length, t,        load("scene.wgsl", &bytes)};
}

static void adapter_ready(WGPURequestAdapterStatus status, WGPUAdapter a,
                          WGPUStringView msg, void *p, void *unused) {
#if defined(_WIN32) && defined(FY_CONSUMER_PROBE)
  if (status == WGPURequestAdapterStatus_Unavailable)
    exit(77);
#endif
  REQUIRE(status == WGPURequestAdapterStatus_Success);
  ((Session *)p)->adapter = a;
}
static void device_ready(WGPURequestDeviceStatus status, WGPUDevice d,
                         WGPUStringView msg, void *p, void *unused) {
  if (status != WGPURequestDeviceStatus_Success && msg.data)
    fprintf(stderr, "device request: %.*s\n", (int)msg.length, msg.data);
  REQUIRE(status == WGPURequestDeviceStatus_Success);
  ((Session *)p)->device = d;
}
static void lost(WGPUDevice const *device, WGPUDeviceLostReason reason,
                 WGPUStringView msg, void *p, void *unused) {
  Session *s = p;
  if (*device == s->device)
    s->lost = 1;
}
static void error(WGPUDevice const *device, WGPUErrorType type,
                  WGPUStringView msg, void *p, void *unused) {
  fprintf(stderr, "WebGPU: %.*s\n", (int)msg.length, msg.data);
  exit(1);
}
static void pump(Session *s, time_t start) {
  REQUIRE(difftime(time(NULL), start) < 30);
  wgpuInstanceProcessEvents(s->instance);
}
static void open_device(Session *s, const Scene *cpu, uint64_t id,
                        uint64_t generation, int present) {
  *s = (Session){0};
  s->id = id;
  s->generation = generation;
  s->revision = cpu->revision;
  s->instance = wgpuCreateInstance(NULL);
  REQUIRE(s->instance);
  WGPURequestAdapterOptions opts = WGPU_REQUEST_ADAPTER_OPTIONS_INIT;
  opts.backendType = BACKEND;
  if (present) {
#ifdef FY_X11
    s->display = XOpenDisplay(NULL);
    REQUIRE(s->display);
    s->window = XCreateSimpleWindow(s->display, DefaultRootWindow(s->display),
                                    0, 0, cpu->width, cpu->height, 0, 0, 0);
    XMapWindow(s->display, s->window);
    XSync(s->display, False);
    WGPUSurfaceSourceXlibWindow source = WGPU_SURFACE_SOURCE_XLIB_WINDOW_INIT;
    source.display = s->display;
    source.window = s->window;
#elif defined(_WIN32) && defined(FY_GAME)
    HINSTANCE app = GetModuleHandleW(NULL);
    RECT bounds = {0, 0, (LONG)cpu->width, (LONG)cpu->height};
    DWORD style = WS_POPUP | WS_VISIBLE;
    REQUIRE(AdjustWindowRect(&bounds, style, FALSE));
    s->window = CreateWindowW(
        L"STATIC", L"Fairy C", style, 20, 20, bounds.right - bounds.left,
        bounds.bottom - bounds.top, NULL, NULL, app, NULL);
    REQUIRE(s->window);
    WGPUSurfaceSourceWindowsHWND source = WGPU_SURFACE_SOURCE_WINDOWS_HWND_INIT;
    source.hinstance = app;
    source.hwnd = s->window;
#endif
#if defined(FY_X11) || (defined(_WIN32) && defined(FY_GAME))
    WGPUSurfaceDescriptor sd = WGPU_SURFACE_DESCRIPTOR_INIT;
    sd.nextInChain = &source.chain;
    opts.compatibleSurface = s->surface =
        wgpuInstanceCreateSurface(s->instance, &sd);
    REQUIRE(s->surface);
#else
    REQUIRE(!present);
#endif
  }
  WGPURequestAdapterCallbackInfo ac = WGPU_REQUEST_ADAPTER_CALLBACK_INFO_INIT;
  ac.mode = WGPUCallbackMode_AllowProcessEvents;
  ac.callback = adapter_ready;
  ac.userdata1 = s;
  wgpuInstanceRequestAdapter(s->instance, &opts, ac);
  time_t start = time(NULL);
  while (!s->adapter)
    pump(s, start);
  WGPUAdapterInfo info = WGPU_ADAPTER_INFO_INIT;
  REQUIRE(wgpuAdapterGetInfo(s->adapter, &info) == WGPUStatus_Success &&
          info.backendType == BACKEND);
#if defined(_WIN32) && defined(FY_CONSUMER_PROBE)
  if (info.adapterType == WGPUAdapterType_CPU || info.vendorID == 0x1414)
    puts("software adapter");
#endif
  printf("backend %u, adapter %.*s\n", info.backendType,
         (int)info.device.length, info.device.data);
  wgpuAdapterInfoFreeMembers(info);
  WGPUDeviceDescriptor desc = WGPU_DEVICE_DESCRIPTOR_INIT;
  desc.deviceLostCallbackInfo.mode = WGPUCallbackMode_AllowProcessEvents;
  desc.deviceLostCallbackInfo.callback = lost;
  desc.deviceLostCallbackInfo.userdata1 = s;
  desc.uncapturedErrorCallbackInfo.callback = error;
  WGPURequestDeviceCallbackInfo dc = WGPU_REQUEST_DEVICE_CALLBACK_INFO_INIT;
  dc.mode = WGPUCallbackMode_AllowProcessEvents;
  dc.callback = device_ready;
  dc.userdata1 = s;
  wgpuAdapterRequestDevice(s->adapter, &desc, dc);
  while (!s->device)
    pump(s, start);
  s->queue = wgpuDeviceGetQueue(s->device);
  WGPUShaderSourceWGSL wgsl = WGPU_SHADER_SOURCE_WGSL_INIT;
  wgsl.code = STR(cpu->shader);
  WGPUShaderModuleDescriptor md = WGPU_SHADER_MODULE_DESCRIPTOR_INIT;
  md.nextInChain = &wgsl.chain;
  WGPUShaderModule module = wgpuDeviceCreateShaderModule(s->device, &md);
  WGPUVertexAttribute attr = WGPU_VERTEX_ATTRIBUTE_INIT;
  attr.format = WGPUVertexFormat_Sint32x4;
  attr.shaderLocation = 0;
  WGPUVertexBufferLayout vb = WGPU_VERTEX_BUFFER_LAYOUT_INIT;
  vb.arrayStride = 16;
  vb.stepMode = WGPUVertexStepMode_Instance;
  vb.attributeCount = 1;
  vb.attributes = &attr;
  WGPUColorTargetState color = WGPU_COLOR_TARGET_STATE_INIT;
  color.format =
      present ? WGPUTextureFormat_BGRA8Unorm : WGPUTextureFormat_RGBA8Unorm;
  WGPUFragmentState fs = WGPU_FRAGMENT_STATE_INIT;
  fs.module = module;
  fs.entryPoint = STR("shaded");
  fs.targetCount = 1;
  fs.targets = &color;
  WGPURenderPipelineDescriptor pd = WGPU_RENDER_PIPELINE_DESCRIPTOR_INIT;
  pd.vertex.module = module;
  pd.vertex.entryPoint = STR("vertex");
  pd.vertex.bufferCount = 1;
  pd.vertex.buffers = &vb;
  pd.fragment = &fs;
  pd.primitive.topology = WGPUPrimitiveTopology_TriangleList;
  s->pipeline = wgpuDeviceCreateRenderPipeline(s->device, &pd);
  wgpuShaderModuleRelease(module);
}
static WGPUBuffer buffer(Session *s, WGPUBufferUsage usage, size_t size,
                         const void *data) {
  WGPUBufferDescriptor b = WGPU_BUFFER_DESCRIPTOR_INIT;
  b.size = size;
  b.usage = usage;
  if (data)
    b.usage |= WGPUBufferUsage_CopyDst;
  WGPUBuffer result = wgpuDeviceCreateBuffer(s->device, &b);
  if (data)
    wgpuQueueWriteBuffer(s->queue, result, 0, data, size);
  return result;
}
static int current(const Frame *f, const Session *s) {
  return f->revision == s->revision && !s->lost && !f->retired &&
         f->session == s && f->id == s->id && f->generation == s->generation &&
         f->serial && f->serial <= s->serial;
}
static void completed(WGPUQueueWorkDoneStatus status, WGPUStringView msg,
                      void *p, void *unused) {
  Frame *f = p;
  f->done = 1;
  if (status != WGPUQueueWorkDoneStatus_Success)
    f->failed = 1;
}
static void mapped(WGPUMapAsyncStatus status, WGPUStringView msg, void *p,
                   void *unused) {
  Frame *f = p;
  f->mapped = 1;
  if (status != WGPUMapAsyncStatus_Success)
    f->failed = 1;
}
static Slot *available(Session *s) {
  for (unsigned i = 0; i < 3; i++)
    if (!s->slots[i].busy)
      return &s->slots[i];
  return NULL;
}
static void upload(Session *s, WGPUBuffer *b, WGPUBufferUsage usage,
                   size_t size, const void *data) {
  if (*b)
    wgpuQueueWriteBuffer(s->queue, *b, 0, data, size);
  else
    *b = buffer(s, usage, size, data);
}
// The frame address remains stable until both notifications arrive.
static void submit(Session *s, Frame *f, const Scene *cpu, int capture) {
  REQUIRE(!s->lost && s->serial < UINT64_MAX && !f->session);
  REQUIRE(cpu->revision == s->revision);
  Slot *slot = available(s);
  REQUIRE(slot);
  slot->busy = 1;
  f->slot = slot;
  f->revision = cpu->revision;
  f->session = s;
  f->id = s->id;
  f->generation = s->generation;
  f->serial = ++s->serial;
  const uint32_t *w = cpu->words;
  size_t t = cpu->tail;
  if (slot->vertices && slot->bytes != w[2] * 16) {
    wgpuBufferRelease(slot->vertices);
    slot->vertices = NULL;
  }
  slot->bytes = w[2] * 16;
  upload(s, &slot->vertices, WGPUBufferUsage_Vertex, slot->bytes, w + 3);
  WGPUTextureDescriptor td = WGPU_TEXTURE_DESCRIPTOR_INIT;
  td.size = (WGPUExtent3D){cpu->width, cpu->height, 1};
  td.format = WGPUTextureFormat_RGBA8Unorm;
  td.usage = WGPUTextureUsage_RenderAttachment | WGPUTextureUsage_CopySrc;
  if (s->surface) {
    WGPUSurfaceTexture back = WGPU_SURFACE_TEXTURE_INIT;
    wgpuSurfaceGetCurrentTexture(s->surface, &back);
    REQUIRE(back.status == WGPUSurfaceGetCurrentTextureStatus_SuccessOptimal ||
            back.status ==
                WGPUSurfaceGetCurrentTextureStatus_SuccessSuboptimal);
    f->image = back.texture;
  } else
    f->image = wgpuDeviceCreateTexture(s->device, &td);
  WGPUTextureView view = wgpuTextureCreateView(f->image, NULL);
  upload(s, &slot->storage, WGPUBufferUsage_Storage, 32, w + t + 5);
  upload(s, &slot->uniforms, WGPUBufferUsage_Uniform, 16, w + t + 13);
  WGPUBindGroupEntry entries[2] = {WGPU_BIND_GROUP_ENTRY_INIT,
                                   WGPU_BIND_GROUP_ENTRY_INIT};
  entries[0].binding = 0;
  entries[0].buffer = slot->storage;
  entries[0].size = 32;
  entries[1].binding = 1;
  entries[1].buffer = slot->uniforms;
  entries[1].size = 16;
  WGPUBindGroupDescriptor bd = WGPU_BIND_GROUP_DESCRIPTOR_INIT;
  bd.layout = wgpuRenderPipelineGetBindGroupLayout(s->pipeline, 0);
  bd.entryCount = 2;
  bd.entries = entries;
  f->group = wgpuDeviceCreateBindGroup(s->device, &bd);
  wgpuBindGroupLayoutRelease(bd.layout);
  WGPUCommandEncoder enc = wgpuDeviceCreateCommandEncoder(s->device, NULL);
  WGPURenderPassColorAttachment ca = WGPU_RENDER_PASS_COLOR_ATTACHMENT_INIT;
  ca.view = view;
  ca.loadOp = WGPULoadOp_Clear;
  ca.storeOp = WGPUStoreOp_Store;
  ca.clearValue = (WGPUColor){0, 0, 0, 1};
  WGPURenderPassDescriptor rp = WGPU_RENDER_PASS_DESCRIPTOR_INIT;
  rp.colorAttachmentCount = 1;
  rp.colorAttachments = &ca;
  WGPURenderPassEncoder pass = wgpuCommandEncoderBeginRenderPass(enc, &rp);
  wgpuRenderPassEncoderSetPipeline(pass, s->pipeline);
  wgpuRenderPassEncoderSetBindGroup(pass, 0, f->group, 0, NULL);
  wgpuRenderPassEncoderSetVertexBuffer(pass, 0, slot->vertices, 0, w[2] * 16);
  for (size_t i = t + 17; i < cpu->length - 1; i += 3)
    wgpuRenderPassEncoderDraw(pass, 6, w[i + 2], 0, w[i + 1]);
  wgpuRenderPassEncoderEnd(pass);
  wgpuRenderPassEncoderRelease(pass);
  wgpuTextureViewRelease(view);
  if (capture) {
    f->read = buffer(s, WGPUBufferUsage_MapRead | WGPUBufferUsage_CopyDst,
                     cpu->pitch * cpu->height, NULL);
    WGPUTexelCopyTextureInfo src = WGPU_TEXEL_COPY_TEXTURE_INFO_INIT;
    src.texture = f->image;
    WGPUTexelCopyBufferInfo dst = WGPU_TEXEL_COPY_BUFFER_INFO_INIT;
    dst.buffer = f->read;
    dst.layout.bytesPerRow = cpu->pitch;
    wgpuCommandEncoderCopyTextureToBuffer(enc, &src, &dst, &td.size);
  }
  f->commands = wgpuCommandEncoderFinish(enc, NULL);
  wgpuCommandEncoderRelease(enc);
  wgpuQueueSubmit(s->queue, 1, &f->commands);
  if (s->surface)
    REQUIRE(current(f, s) &&
            wgpuSurfacePresent(s->surface) == WGPUStatus_Success);
  WGPUQueueWorkDoneCallbackInfo work = WGPU_QUEUE_WORK_DONE_CALLBACK_INFO_INIT;
  work.callback = completed;
  work.userdata1 = f;
  work.mode = WGPUCallbackMode_AllowProcessEvents;
  wgpuQueueOnSubmittedWorkDone(s->queue, work);
  if (capture) {
    WGPUBufferMapCallbackInfo map = WGPU_BUFFER_MAP_CALLBACK_INFO_INIT;
    map.callback = mapped;
    map.userdata1 = f;
    map.mode = WGPUCallbackMode_AllowProcessEvents;
    wgpuBufferMapAsync(f->read, WGPUMapMode_Read, 0, cpu->pitch * cpu->height,
                       map);
  }
}
static int ready(Frame *f) { return f->done && (!f->read || f->mapped); }
static int retire(Frame *f) {
  if (!ready(f) || f->retired)
    return 0;
  f->retired = 1;
  wgpuCommandBufferRelease(f->commands);
  wgpuBindGroupRelease(f->group);
  f->slot->busy = 0;
  wgpuTextureRelease(f->image);
  if (f->read)
    wgpuBufferRelease(f->read);
  return 1;
}
static void close_device(Session *s) {
  for (unsigned i = 0; i < 3; i++) {
    Slot *slot = &s->slots[i];
    REQUIRE(!slot->busy);
    if (slot->vertices)
      wgpuBufferRelease(slot->vertices);
    if (slot->storage)
      wgpuBufferRelease(slot->storage);
    if (slot->uniforms)
      wgpuBufferRelease(slot->uniforms);
  }
  if (s->surface) {
    wgpuSurfaceUnconfigure(s->surface);
    wgpuSurfaceRelease(s->surface);
  }
  wgpuRenderPipelineRelease(s->pipeline);
  wgpuQueueRelease(s->queue);
  if (!s->lost)
    wgpuDeviceDestroy(s->device);
  wgpuDeviceRelease(s->device);
  wgpuAdapterRelease(s->adapter);
  wgpuInstanceRelease(s->instance);
#ifdef FY_X11
  if (s->display) {
    XDestroyWindow(s->display, s->window);
    XCloseDisplay(s->display);
  }
#elif defined(_WIN32) && defined(FY_GAME)
  if (s->window)
    DestroyWindow(s->window);
#endif
}
#ifndef FY_GAME
#ifdef FY_X11
static void display_frames(Scene *cpu, int count, char **paths) {
  Session s;
  open_device(&s, cpu, 1, 1, 1);
  for (int i = 0; i <= count; i++) {
    if (i) {
      Scene next = parse(paths[i - 1]);
      REQUIRE(next.revision > s.revision);
      free(cpu->base);
      free(cpu->shader);
      *cpu = next;
      s.revision = cpu->revision;
      XResizeWindow(s.display, s.window, cpu->width, cpu->height);
      XSync(s.display, False);
    }
    WGPUSurfaceConfiguration cfg = WGPU_SURFACE_CONFIGURATION_INIT;
    cfg.device = s.device;
    cfg.width = cpu->width;
    cfg.height = cpu->height;
    cfg.format = WGPUTextureFormat_BGRA8Unorm;
    cfg.presentMode = WGPUPresentMode_Fifo;
    wgpuSurfaceConfigure(s.surface, &cfg);
    Frame frames[3] = {0};
    for (int j = 0; j < 9; j++) {
      Frame *frame = &frames[j % 3];
      if (j >= 3) {
        time_t start = time(NULL);
        while (!ready(frame))
          pump(&s, start);
        REQUIRE(current(frame, &s) && !frame->failed && retire(frame));
        *frame = (Frame){0};
      }
      if (j < 6)
        submit(&s, frame, cpu, 0);
    }
    printf("presented %ux%u\n", cpu->width, cpu->height);
  }
  close_device(&s);
}
#endif
int main(int argc, char **argv) {
  Scene cpu = parse("scene.bin");
#ifdef FY_X11
  if (argc > 1 && !strcmp(argv[1], "--present")) {
    display_frames(&cpu, argc - 2, argv + 2);
    free(cpu.base);
    free(cpu.shader);
    return 0;
  }
#endif
  Session previous, s;
  open_device(&previous, &cpu, 1, 1, 0);
  Frame obsolete = {0};
  submit(&previous, &obsolete, &cpu, 0);
  wgpuDeviceDestroy(previous.device);
  time_t lossStart = time(NULL);
  while (!previous.lost || !ready(&obsolete))
    pump(&previous, lossStart);
  REQUIRE(!current(&obsolete, &previous));
  open_device(&s, &cpu, 2, 2, 0);
  REQUIRE(!current(&obsolete, &s));
  REQUIRE(retire(&obsolete) && !retire(&obsolete));
  close_device(&previous);
  Frame a = {0}, b = {0};
  Frame canceled = {0};
  submit(&s, &canceled, &cpu, 1);
  wgpuBufferUnmap(canceled.read);
  submit(&s, &a, &cpu, 0);
  submit(&s, &b, &cpu, 1);
  REQUIRE(!available(&s));
  time_t start = time(NULL);
  while (!ready(&a) || !ready(&b) || !ready(&canceled))
    pump(&s, start);
  REQUIRE(canceled.failed && retire(&canceled) && !retire(&canceled));
  REQUIRE(current(&b, &s) && !b.failed && !a.failed);
  const unsigned char *pixels =
      wgpuBufferGetConstMappedRange(b.read, 0, cpu.pitch * cpu.height);
  REQUIRE(pixels);
  for (unsigned y = 0; y < cpu.height; y++)
    for (unsigned x = 0; x < cpu.width; x++) {
      int hit = (x >= 7 && x < 15 && y >= 20 && y < 28) ||
                (x >= 40 && x < 45 && y >= 10 && y < 17);
      int i = cpu.pitch * y + x * 4;
      REQUIRE(!pixels[i] && pixels[i + 1] == (hit ? 255 : 0) &&
              !pixels[i + 2] && pixels[i + 3] == 255);
    }
  unsigned verified = cpu.width * cpu.height;
  FILE *out = fopen("native.rgba", "wb");
  REQUIRE(out);
  for (unsigned y = 0; y < cpu.height; y++)
    REQUIRE(fwrite(pixels + cpu.pitch * y, 4, cpu.width, out) == cpu.width);
  fclose(out);
  wgpuBufferUnmap(b.read);
  REQUIRE(retire(&a) && retire(&b) && !retire(&b));
  for (int i = 1; i < argc; i++) {
    Scene next = parse(argv[i]);
    REQUIRE(next.revision > s.revision);
    Frame old = {0}, fresh = {0};
    submit(&s, &old, &cpu, 0);
    s.revision = next.revision;
    submit(&s, &fresh, &next, 0);
    start = time(NULL);
    while (!ready(&old) || !ready(&fresh))
      pump(&s, start);
    REQUIRE(!current(&old, &s) && current(&fresh, &s) && !fresh.failed &&
            !old.failed);
    REQUIRE(retire(&old) && retire(&fresh));
    free(cpu.base);
    free(cpu.shader);
    cpu = next;
  }
  close_device(&s);
  free(cpu.base);
  free(cpu.shader);
  printf("%u pixels OK\n", verified);
}
#endif
