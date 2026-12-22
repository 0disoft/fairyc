import {createBatch} from './batch.mjs';

const instance = createBatch();
self.onmessage = async ({data: {generation, slot, count, input, bytes, profile}}) => {
  try {
    const batch = await instance;
    const output = new Uint8Array(bytes);
    const start = profile && performance.now();
    const result = batch.run(batch.handle, count, input, output);
    const runMs = profile && performance.now()-start;
    if (result.code) self.postMessage({generation, slot, result});
    else self.postMessage({generation, slot, result, output, runMs}, [output.buffer]);
  } catch {
    self.postMessage({generation, slot, result: {code: 8}});
  }
};
