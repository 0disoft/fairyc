import {createBatch} from './batch.mjs';

const instance = createBatch();
self.onmessage = async ({data: {generation, slot, count, input, bytes}}) => {
  try {
    const batch = await instance;
    const output = new Uint8Array(bytes);
    const result = batch.run(batch.handle, count, input, output);
    if (result.code) self.postMessage({generation, slot, result});
    else self.postMessage({generation, slot, result, output}, [output.buffer]);
  } catch {
    self.postMessage({generation, slot, result: {code: 8}});
  }
};
