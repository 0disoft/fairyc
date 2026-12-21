import {load} from "./fairyc.mjs";

let engine;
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
