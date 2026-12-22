// C11 host for the FGP1 sprite profile. Callbacks run on ProcessEvents.
#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <time.h>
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
  uint32_t *words;
  size_t length, tail;
  char *shader;
} Scene;
typedef struct {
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
  WGPUBuffer vertices, storage, uniforms, read;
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
static Scene parse(void) {
  size_t bytes;
  uint32_t *w = load("scene.bin", &bytes);
  REQUIRE(bytes % 4 == 0 && bytes >= 12 && w[0] == 0x31504746 && w[1] == 1 &&
          w[2] && w[2] <= 65536);
  size_t length = bytes / 4, t = 3 + 4 * w[2];
  REQUIRE(length >= t + 21 && (length - t - 18) % 3 == 0 && w[t] == 2 &&
          w[t + 1] == 64 && w[t + 2] == 64 && w[t + 3] == 3 && w[t + 4] == 4 &&
          w[length - 1] == 6);
  for (size_t i = t + 17; i < length - 1; i += 3)
    REQUIRE(w[i] == 5 && w[i + 2] && w[i + 2] <= w[2] &&
            w[i + 1] <= w[2] - w[i + 2]);
  return (Scene){w, length, t, load("scene.wgsl", &bytes)};
}

static void adapter_ready(WGPURequestAdapterStatus status, WGPUAdapter a,
                          WGPUStringView msg, void *p, void *unused) {
#if defined(_WIN32) && defined(FY_CONSUMER_PROBE)
  if (status == WGPURequestAdapterStatus_Unavailable) exit(77);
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
                        uint64_t generation) {
  *s = (Session){0};
  s->id = id;
  s->generation = generation;
  s->instance = wgpuCreateInstance(NULL);
  REQUIRE(s->instance);
  WGPURequestAdapterOptions opts = WGPU_REQUEST_ADAPTER_OPTIONS_INIT;
  opts.backendType = BACKEND;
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
  color.format = WGPUTextureFormat_RGBA8Unorm;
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
  return !s->lost && !f->retired && f->session == s && f->id == s->id &&
         f->generation == s->generation && f->serial && f->serial <= s->serial;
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
// The frame address remains stable until both notifications arrive.
static void submit(Session *s, Frame *f, const Scene *cpu, int capture) {
  REQUIRE(!s->lost && s->serial < UINT64_MAX && !f->session);
  f->session = s;
  f->id = s->id;
  f->generation = s->generation;
  f->serial = ++s->serial;
  const uint32_t *w = cpu->words;
  size_t t = cpu->tail;
  f->vertices = buffer(s, WGPUBufferUsage_Vertex, w[2] * 16, w + 3);
  WGPUTextureDescriptor td = WGPU_TEXTURE_DESCRIPTOR_INIT;
  td.size = (WGPUExtent3D){64, 64, 1};
  td.format = WGPUTextureFormat_RGBA8Unorm;
  td.usage = WGPUTextureUsage_RenderAttachment | WGPUTextureUsage_CopySrc;
  f->image = wgpuDeviceCreateTexture(s->device, &td);
  WGPUTextureView view = wgpuTextureCreateView(f->image, NULL);
  f->storage = buffer(s, WGPUBufferUsage_Storage, 32, w + t + 5);
  f->uniforms = buffer(s, WGPUBufferUsage_Uniform, 16, w + t + 13);
  WGPUBindGroupEntry entries[2] = {WGPU_BIND_GROUP_ENTRY_INIT,
                                   WGPU_BIND_GROUP_ENTRY_INIT};
  entries[0].binding = 0;
  entries[0].buffer = f->storage;
  entries[0].size = 32;
  entries[1].binding = 1;
  entries[1].buffer = f->uniforms;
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
  wgpuRenderPassEncoderSetVertexBuffer(pass, 0, f->vertices, 0, w[2] * 16);
  for (size_t i = t + 17; i < cpu->length - 1; i += 3)
    wgpuRenderPassEncoderDraw(pass, 6, w[i + 2], 0, w[i + 1]);
  wgpuRenderPassEncoderEnd(pass);
  wgpuRenderPassEncoderRelease(pass);
  wgpuTextureViewRelease(view);
  if (capture) {
    f->read = buffer(s, WGPUBufferUsage_MapRead | WGPUBufferUsage_CopyDst,
                     16384, NULL);
    WGPUTexelCopyTextureInfo src = WGPU_TEXEL_COPY_TEXTURE_INFO_INIT;
    src.texture = f->image;
    WGPUTexelCopyBufferInfo dst = WGPU_TEXEL_COPY_BUFFER_INFO_INIT;
    dst.buffer = f->read;
    dst.layout.bytesPerRow = 256;
    wgpuCommandEncoderCopyTextureToBuffer(enc, &src, &dst, &td.size);
  }
  f->commands = wgpuCommandEncoderFinish(enc, NULL);
  wgpuCommandEncoderRelease(enc);
  wgpuQueueSubmit(s->queue, 1, &f->commands);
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
    wgpuBufferMapAsync(f->read, WGPUMapMode_Read, 0, 16384, map);
  }
}
static int ready(Frame *f) { return f->done && (!f->read || f->mapped); }
static int retire(Frame *f) {
  if (!ready(f) || f->retired)
    return 0;
  f->retired = 1;
  wgpuCommandBufferRelease(f->commands);
  wgpuBindGroupRelease(f->group);
  wgpuBufferRelease(f->vertices);
  wgpuBufferRelease(f->uniforms);
  wgpuBufferRelease(f->storage);
  wgpuTextureRelease(f->image);
  if (f->read)
    wgpuBufferRelease(f->read);
  return 1;
}
static void close_device(Session *s) {
  wgpuRenderPipelineRelease(s->pipeline);
  wgpuQueueRelease(s->queue);
  if (!s->lost)
    wgpuDeviceDestroy(s->device);
  wgpuDeviceRelease(s->device);
  wgpuAdapterRelease(s->adapter);
  wgpuInstanceRelease(s->instance);
}
int main(void) {
  Scene cpu = parse();
  Session previous, s;
  open_device(&previous, &cpu, 1, 1);
  Frame obsolete = {0};
  submit(&previous, &obsolete, &cpu, 0);
  wgpuDeviceDestroy(previous.device);
  time_t lossStart = time(NULL);
  while (!previous.lost || !ready(&obsolete))
    pump(&previous, lossStart);
  REQUIRE(!current(&obsolete, &previous));
  open_device(&s, &cpu, 2, 2);
  REQUIRE(!current(&obsolete, &s));
  REQUIRE(retire(&obsolete) && !retire(&obsolete));
  close_device(&previous);
  Frame a = {0}, b = {0};
  Frame canceled = {0};
  submit(&s, &canceled, &cpu, 1);
  wgpuBufferUnmap(canceled.read);
  submit(&s, &a, &cpu, 0);
  submit(&s, &b, &cpu, 1);
  time_t start = time(NULL);
  while (!ready(&a) || !ready(&b) || !ready(&canceled))
    pump(&s, start);
  REQUIRE(canceled.failed && retire(&canceled) && !retire(&canceled));
  REQUIRE(current(&b, &s) && !b.failed && !a.failed);
  const unsigned char *pixels = wgpuBufferGetConstMappedRange(b.read, 0, 16384);
  REQUIRE(pixels);
  for (int y = 0; y < 64; y++)
    for (int x = 0; x < 64; x++) {
      int hit = (x >= 7 && x < 15 && y >= 20 && y < 28) ||
                (x >= 40 && x < 45 && y >= 10 && y < 17);
      int i = (64 * y + x) * 4;
      REQUIRE(!pixels[i] && pixels[i + 1] == (hit ? 255 : 0) &&
              !pixels[i + 2] && pixels[i + 3] == 255);
    }
  FILE *out = fopen("native.rgba", "wb");
  REQUIRE(out && fwrite(pixels, 1, 16384, out) == 16384);
  fclose(out);
  wgpuBufferUnmap(b.read);
  REQUIRE(retire(&a) && retire(&b) && !retire(&b));
  close_device(&s);
  free(cpu.words);
  free(cpu.shader);
  puts("4096 pixels OK");
}
