import {load, batchCapacity} from "./fairyc.mjs";

let engine;
const staging = new Uint32Array(6 * batchCapacity);
self.onmessage = async ({data: {id, op, args}}) => {
    try {
        let result;
        switch (op) {
        case "start":
        case "recover":
            engine = await load();
            result = {limits: engine.limits};
            if (op === "recover") result.plan = engine.prepare(...args);
            break;
        case "prepare": result = engine.prepare(...args); break;
        case "batch": {
            const [plan, input, budget] = args;
            result = engine.batchInto(plan, input, staging, budget);
            const words = staging.slice(0, 6 * result.completed);
            self.postMessage({id, result, words}, [words.buffer]);
            return;
        }
        case "tick": result = engine.tick(...args); break;
        case "roundtrip": result = engine.roundtrip(...args); break;
        default: throw Error("unknown operation");
        }
        self.postMessage({id, result});
    } catch (error) {
        self.postMessage({id, failure: error instanceof WebAssembly.RuntimeError ? "Wasm trap" : "engine failure"});
        self.close();
    }
};
