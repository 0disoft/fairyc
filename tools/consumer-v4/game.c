// Reuse the same device, packet parser, slot leases and presentation path.
#define FY_GAME 1
#include "../../examples/webgpu_submit/dawn.c"
#include "batch.h"
#include "brownie_engine_v1.h"
#include "scenario.h"

_Static_assert(BC5_ENGINE_VERSION == 1 && BC5_CELL_BYTES == 8 &&
                   FY_INPUT == 16 && FY_OUTPUT == 12,
               "layout");

static uint32_t word(const uint8_t *p) {
  uint32_t n;
  memcpy(&n, p, 4);
  return n;
}

static uint32_t prepare(void) {
  REQUIRE(bc5_engine_version() == 1 &&
          (bc5_engine_features() & BC5_ENGINE_TICK));
  uint8_t arena[256] = {0};
  const uint8_t sig[] = {BC5_I32, 2,       6, 'm', 'o',     'v', 'e', '_',
                         'x',     BC5_I32, 1, 'x', BC5_I32, 2,   'd', 'x'};
  REQUIRE(sizeof(rule) <= 96);
  memcpy(arena, rule, sizeof(rule) - 1);
  memcpy(arena + 96, sig, sizeof(sig));
  REQUIRE(bc5_engine_prepare(0, arena, sizeof arena, 0, sizeof(rule) - 1, 96,
                             sizeof sig, 5, 1000, 16, 128) == BC5_OK);
  return word(arena + 128 + BC5_E_HANDLE);
}

typedef struct {
  uint32_t state, row, error, offset;
  uint64_t spent;
} Tick;

static Tick advance(uint32_t plan, int32_t pos[2], const int32_t *delta) {
  enum {
    INPUT = 2 * BC5_T_REQUEST_SIZE,
    EVENTS = INPUT + 32,
    REPORT = EVENTS + 2 * BC5_E_SIZE
  };
  uint8_t arena[REPORT + BC5_T_REPORT_SIZE] = {0};
  for (unsigned i = 0; i < 2; i++) {
    uint32_t request[] = {plan, INPUT + 16 * i, 16, 5};
    int64_t cells[] = {pos[i], delta[i]};
    memcpy(arena + i * BC5_T_REQUEST_SIZE, request, sizeof request);
    memcpy(arena + request[1], cells, sizeof cells);
  }
  REQUIRE(bc5_engine_tick(arena, sizeof arena, 0, 2, budget, EVENTS, REPORT) ==
          BC5_OK);
  const uint8_t *r = arena + REPORT;
  Tick t = {0};
  t.state = word(r + BC5_T_STATE);
  t.row = word(r + BC5_T_INDEX);
  memcpy(&t.spent, r + BC5_T_SPENT, 8);
  REQUIRE(!word(r + BC5_T_UNKNOWN));
  if (t.state == BC5_T_GUEST) {
    const uint8_t *e = r + BC5_T_EVENT;
    REQUIRE(word(e + BC5_E_OUTCOME) == BC5_TRAP &&
            word(e + BC5_E_HANDLE) == plan);
    t.error = word(e + BC5_E_ERROR);
    t.offset = word(e + BC5_E_OFFSET);
    return t;
  }
  REQUIRE(t.state == BC5_T_COMMITTED && t.row == 2);
  int32_t next[2];
  for (unsigned i = 0; i < 2; i++) {
    const uint8_t *e = arena + EVENTS + i * BC5_E_SIZE;
    int64_t value;
    memcpy(&value, e + BC5_E_VALUE, 8);
    REQUIRE(word(e + BC5_E_HANDLE) == plan &&
            word(e + BC5_E_OUTCOME) == BC5_RETURN && value >= INT32_MIN &&
            value <= INT32_MAX);
    next[i] = (int32_t)value;
  }
  memcpy(pos, next, sizeof next);
  return t;
}

static uint32_t frame_run(uint32_t h, const int32_t *in, int32_t *out) {
#ifdef _WIN32
  return fy_batch_run(h, 2, in, 32, out, 24);
#else
  return fy_frame_run(h, 2, in, 32, out, 24, NULL, 0);
#endif
}

static void draw(Session *s, Scene *cpu, unsigned i, int verify) {
#ifdef _WIN32
  MSG msg;
  while (PeekMessageW(&msg, NULL, 0, 0, PM_REMOVE)) {
    TranslateMessage(&msg);
    DispatchMessageW(&msg);
  }
#endif
  Frame f = {0};
  submit(s, &f, cpu, verify);
  time_t start = time(NULL);
  while (!ready(&f))
    pump(s, start);
  REQUIRE(current(&f, s) && !f.failed);
  if (verify) {
    const uint8_t *bgra = wgpuBufferGetConstMappedRange(f.read, 0, 16384);
    REQUIRE(bgra);
    uint8_t rgba[16384];
    for (unsigned p = 0; p < sizeof rgba; p += 4) {
      rgba[p] = bgra[p + 2];
      rgba[p + 1] = bgra[p + 1];
      rgba[p + 2] = bgra[p];
      rgba[p + 3] = bgra[p + 3];
    }
    FILE *out = fopen(i ? "second.rgba" : "first.rgba", "wb");
    REQUIRE(out && fwrite(rgba, 1, sizeof rgba, out) == sizeof rgba &&
            !fclose(out));
    wgpuBufferUnmap(f.read);
  }
  REQUIRE(retire(&f));
}

static void rows(const int32_t *a) {
  printf("[%d,%d,%d,%d,%d,%d]", a[0], a[1], a[2], a[3], a[4], a[5]);
}

int main(int argc, char **argv) {
  int verify = argc == 2 && !strcmp(argv[1], "--verify");
  REQUIRE(argc == 1 || verify);
  uint32_t plan = prepare(), h = fy_batch_open();
  REQUIRE(plan && h);
  Scene cpu = parse("scene.bin");
  REQUIRE(cpu.width == 64 && cpu.height == 64 && cpu.words[2] == 2);
  Session s;
  open_device(&s, &cpu, 1, 1, 1);
  WGPUSurfaceConfiguration cfg = WGPU_SURFACE_CONFIGURATION_INIT;
  cfg.device = s.device;
  cfg.width = 64;
  cfg.height = 64;
  cfg.format = WGPUTextureFormat_BGRA8Unorm;
  cfg.presentMode = WGPUPresentMode_Fifo;
  if (verify)
    cfg.usage |= WGPUTextureUsage_CopySrc;
  wgpuSurfaceConfigure(s.surface, &cfg);
  int32_t output[6], committed[6];
  for (unsigned i = 0; i < 3; i++) {
    int32_t pos[] = {moves[i][0], moves[i][1]};
    Tick t = advance(plan, pos, moves[i] + 2);
    if (i == 2) {
      REQUIRE(t.state == BC5_T_GUEST && t.row == 1 && t.error == 6 &&
              t.offset == 49 && t.spent == 9);
      REQUIRE(!memcmp(pos, moves[i], sizeof pos));
      uint32_t code = frame_run(h, invalid, output);
      uint32_t row = fy_batch_row(h), reason = fy_batch_reason(h);
      REQUIRE(code == FY_ROW && row == 1 && reason == 6);
      REQUIRE(!fy_batch_read(h, output, sizeof output) &&
              !memcmp(output, committed, sizeof output) && s.serial == 2);
      printf("rollback "
             "{\"positions\":[%d,%d],\"fuel\":%llu,\"row\":%u,\"error\":%u,"
             "\"offset\":%u,\"frame\":[%u,%u,%u],\"rows\":",
             pos[0], pos[1], (unsigned long long)t.spent, t.row, t.error,
             t.offset, code, row, reason);
      rows(output);
      puts("}");
      break;
    }
    REQUIRE(t.state == BC5_T_COMMITTED && t.spent == 10);
    int32_t input[] = {pos[0], vertical[0], 0, vertical[2],
                       pos[1], vertical[1], 0, vertical[2]};
    REQUIRE(!frame_run(h, input, output));
    for (unsigned j = 0; j < 2; j++) {
      cpu.words[3 + 4 * j] = output[3 * j + 1];
      cpu.words[4 + 4 * j] = output[3 * j + 2];
    }
    draw(&s, &cpu, i, verify);
    memcpy(committed, output, sizeof output);
    printf("draw {\"delta\":%d,\"x\":%d,\"fuel\":%llu,\"rows\":", moves[i][2],
           output[1], (unsigned long long)t.spent);
    rows(output);
    puts("}");
  }
  REQUIRE(!fy_batch_close(h) && bc5_engine_release(plan) == BC5_OK);
  close_device(&s);
  free(cpu.base);
  free(cpu.shader);
}
