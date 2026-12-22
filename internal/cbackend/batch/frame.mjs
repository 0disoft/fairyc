const plan = __PLAN__;
const cuts = __CUTS__;

// AoS copies whole records. SoA columns use the local span's row count.
function copy(record, src, from, start, dst, to, offset, count) {
  if (plan.layout === 'aos') {
    const width = record.strideBytes;
    dst.set(src.subarray(start * width, (start + count) * width), offset * width);
    return;
  }
  for (const {offsetBytes: base, stepBytes: step} of record.fields) {
    const at = base * from + start * step;
    dst.set(src.subarray(at, at + count * step), base * to + offset * step);
  }
}

export function createFrame() {
  const pool = [];
  let generation = 0, closed = false, stop, front = new Uint8Array();
  function reset() {
    for (const w of pool) w?.terminate();
    pool.length = 0;
  }
  function run(n, input, {signal, timeoutMs = 0, profile = false} = {}) {
    if (closed || stop || generation === Number.MAX_SAFE_INTEGER) throw new Error('frame unavailable');
    if (typeof profile !== 'boolean' || !Number.isInteger(n) || n < 0 || n > plan.capacity ||
        !(input instanceof Uint8Array) || !(input.buffer instanceof ArrayBuffer) ||
        input.length !== n * plan.input.strideBytes ||
        !Number.isInteger(timeoutMs) || timeoutMs < 0 || timeoutMs > 2147483647 ||
        (signal != null && !(signal instanceof AbortSignal))) throw new TypeError('frame arguments');
    if (signal?.aborted || !n) return Promise.resolve({code: signal?.aborted ? 6 : 0});
    const id = ++generation;
    const deadline = timeoutMs && performance.now() + timeoutMs;
    const back = new Uint8Array(n * plan.output.strideBytes);
    const results = [];
    const timings = profile ? [] : null;
    return new Promise(resolve => {
      let pending = 0, timer;
      function finish(result) {
        if (stop !== abort) return;
        stop = null;
        clearTimeout(timer);
        signal?.removeEventListener('abort', abort);
        if (!result.code) front = back;
        if (result.code >= 6 || result.code === 1) reset();
        for (const w of pool) if (w) w.onmessage = w.onerror = w.onmessageerror = null;
        resolve(profile && !result.code ? {...result, timings} : result);
      }
      function abort() { finish({code: 6}); }
      stop = abort;
      signal?.addEventListener('abort', abort, {once:true});
      if (timeoutMs) timer = setTimeout(() => finish({code:7}), timeoutMs);
      try {
        for (let slot = 0; slot < cuts.length - 1; slot++) {
          const start = Math.floor(n * cuts[slot] / 8);
          const count = Math.floor(n * cuts[slot+1] / 8) - start;
          if (!count) continue;
          const w = pool[slot] ??= new Worker(new URL('./worker.mjs', import.meta.url), {type:'module'});
          const before = profile && performance.now();
          const part = new Uint8Array(count * plan.input.strideBytes);
          copy(plan.input, input, n, start, part, count, 0, count);
          const packed = profile && performance.now();
          let sent, posted;
          const bytes = count * plan.output.strideBytes;
          pending++;
          w.onerror = w.onmessageerror = () => finish({code:8});
          w.onmessage = ({data}) => {
            if (stop !== abort) return;
            if (deadline && performance.now() >= deadline) return finish({code:7});
            if (data?.generation !== id || data.slot !== slot || results[slot]) return finish({code:1});
            const {result, output} = data;
            if (result?.code === 0 && output instanceof Uint8Array &&
                output.buffer instanceof ArrayBuffer && output.length === bytes) {
              const received = profile && performance.now();
              copy(plan.output, output, count, 0, back, n, start, count);
              if (profile) timings.push({slot, count, packMs:packed-before, postMs:posted-sent,
                roundTripMs:received-sent, runMs:data.runMs, unpackMs:performance.now()-received});
              results[slot] = {code:0};
            } else if ([4,5].includes(result?.code) && Number.isInteger(result.row) &&
                       result.row >= 0 && result.row < count && Number.isInteger(result.reason) &&
                       result.reason > 0 && result.reason <= 0xffffffff) {
              results[slot] = {code:result.code, row:start+result.row, reason:result.reason};
            } else return finish({code:8});
            if (!--pending) {
              if (deadline && performance.now() >= deadline) return finish({code:7});
              finish(results.find(r => r?.code) ?? {code:0});
            }
          };
          if (profile) sent = performance.now();
          w.postMessage({generation:id, slot, count, input:part, bytes, profile}, [part.buffer]);
          if (profile) posted = performance.now();
        }
      } catch { finish({code:8}); }
    });
  }
  return Object.freeze({run, read: () => front.slice(),
    close() { closed = true; stop?.(); reset(); front = new Uint8Array(); }});
}
