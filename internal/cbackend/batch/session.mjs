// Keep the Emscripten instance private. Never retain a view of its linear memory.
import instantiate from './kernel.mjs';
export async function createBatch() {
  const m = await instantiate();
  let current;
  function open() {
    const id = m._fy_batch_open() >>> 0;
    if (!id) throw new Error('batch session unavailable');
    const token = Object.freeze({ generation: id });
    current = token;
    return token;
  }
  function check(token) {
    if (!current || token !== current) throw new Error('stale batch handle');
    return token.generation;
  }
  function bytes(view) {
    if (!(view instanceof Uint8Array) || !(view.buffer instanceof ArrayBuffer) ||
        view.byteLength > 0xffffffff) throw new TypeError('expected private byte view');
    return new Uint8Array(view.buffer, view.byteOffset, view.byteLength);
  }
  return Object.freeze({
    handle: open(),
    restart(token) {
      m._fy_batch_close(check(token));
      current = null;
      return open();
    },
    grow(token) {
      return !!m._fy_batch_grow(check(token));
    },
    close(token) {
      m._fy_batch_close(check(token));
      current = null;
    },
    read(token) {
      const id = check(token);
      const copy = new Uint8Array(m._fy_batch_size(id));
      m.batchOutput = copy;
      try {
        if (m._fy_batch_read(id, copy.length)) throw new Error('batch read failed');
        return copy;
      } finally { m.batchOutput = null; }
    },
    run(token, count, input, output) {
      const id = check(token);
      if (!Number.isInteger(count) || count < 0 || count > 0xffffffff) throw new RangeError('count');
      const a = bytes(input), b = bytes(output);
      if (a.buffer === b.buffer && a.length && b.length &&
          a.byteOffset < b.byteOffset + b.length && b.byteOffset < a.byteOffset + a.length)
        return { code: 3 };
      m.batchInput = a;
      m.batchOutput = b;
      try {
        const code = m._fy_batch_run(id, count, a.length, b.length);
        return code === 4 || code === 5 ? { code, row: m._fy_batch_row(id) >>> 0,
          reason: m._fy_batch_reason(id) >>> 0 } : { code };
      } finally { m.batchInput = m.batchOutput = null; }
    }
  });
}
