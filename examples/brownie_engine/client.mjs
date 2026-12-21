import {checkBatch} from "./fairyc.mjs";

// The host owns the deadline. Synchronous Wasm cannot service a cancel message.
export class EngineWorker {
    #worker;
    #pending;
    #sequence = 0;
    #approved;
    #trusted;
    #limits;
    #closed = false;

    get limits() { return this.#limits; }
    get plan() { return this.#approved; }

    #stop(error) {
        const pending = this.#pending;
        this.#pending = this.#approved = this.#limits = undefined;
        this.#worker?.terminate();
        this.#worker = undefined;
        pending?.cleanup();
        pending?.reject(error);
    }

    close() {
        this.#closed = true;
        this.#trusted = undefined;
        this.#stop(new DOMException("session closed", "AbortError"));
    }

    cancel() {
        if (this.#pending) this.#stop(new DOMException("request cancelled", "AbortError"));
    }

    #receive(worker, message) {
        const p = this.#pending;
        if (!p || this.#worker !== worker || message?.id !== p.id) return;
        if (performance.now() >= p.deadline) return p.expire();
        if (message.failure || message.result === undefined)
            return this.#stop(Error(message.failure || "invalid worker response"));
        let result = message.result;
        if (p.op === "batch") {
            const {completed, spent, generation, stop} = result;
            if (generation !== p.args[0] || !Number.isInteger(completed) || completed < 0 ||
                completed > p.count || !Number.isInteger(spent) || spent < 0 || spent > p.args[2] ||
                !["complete","argument","fuel","rule"].includes(stop) ||
                (stop === "complete" && completed !== p.count) ||
                !(message.words instanceof Uint32Array) || message.words.length !== completed * 6)
                return this.#stop(Error("invalid batch response"));
            if (p.output.length < p.count * 6) return this.#stop(Error("detached output"));
            p.output.set(message.words);
        }
        if (p.op === "start" || p.op === "recover") {
            this.#limits = Object.freeze(result.limits);
            result = p.op === "start" ? this.#limits : result.plan;
        }
        if (p.op === "recover" && result.status !== 0)
            return this.#stop(Error("reapproval failed"));
        if ((p.op === "prepare" || p.op === "recover") && result.status === 0) {
            this.#trusted = p.args;
            this.#approved = Object.freeze(result);
        }
        this.#pending = undefined;
        p.cleanup();
        p.resolve(result);
    }

    async #request(op, args, {timeoutMs = (op === "tick" || op === "batch") ? 1000 : 5000, signal, tickDeadline = Infinity} = {}, output) {
        if (this.#closed || this.#pending) throw Error(this.#closed ? "closed" : "busy");
        if (!Number.isInteger(timeoutMs) || timeoutMs < 1 || timeoutMs > 60000)
            throw RangeError("timeoutMs must be 1..60000");
        if (signal !== undefined && !(signal instanceof AbortSignal)) throw TypeError("invalid signal");
        signal?.throwIfAborted();
        const now = performance.now();
        const deadline = Math.min(now + timeoutMs, tickDeadline);
        if (!(deadline > now)) throw new DOMException("engine deadline exceeded", "TimeoutError");
        if (op === "start" || op === "recover") {
            if (this.#worker) throw Error("already started");
            if (op === "start") this.#trusted = undefined;
            const worker = new Worker(new URL("./worker.mjs", import.meta.url), {type:"module"});
            this.#worker = worker;
            worker.onmessage = event => this.#receive(worker, event.data);
            worker.onerror = worker.onmessageerror = () => {
                if (this.#worker === worker) this.#stop(Error("worker failure"));
            };
        }
        if (!this.#worker) throw Error("not started");
        const id = ++this.#sequence;
        return new Promise((resolve, reject) => {
            const expire = () => {
                if (this.#pending?.id === id)
                    this.#stop(new DOMException("engine deadline exceeded", "TimeoutError"));
            };
            const abort = () => this.cancel();
            const timer = setTimeout(expire, Math.max(0, Math.ceil(deadline - performance.now())));
            const cleanup = () => {
                clearTimeout(timer);
                signal?.removeEventListener("abort", abort);
            };
            const count = op === "batch" ? args[1].length / 2 : 0;
            this.#pending = {id, op, args, output, count, deadline, expire, cleanup, resolve, reject};
            signal?.addEventListener("abort", abort, {once:true});
            if (performance.now() >= deadline) return expire();
            try { this.#worker.postMessage({id, op, args}, op === "batch" ? [args[1].buffer] : []); }
            catch (error) { this.#stop(error); }
        });
    }

    reset() {
        this.#trusted = undefined;
        this.#stop(new DOMException("session reset", "AbortError"));
    }

    start(options) { return this.#request("start", [], options); }

    async recover(options) {
        if (!this.#trusted) throw Error("no approved source");
        return this.#request("recover", this.#trusted, options);
    }

    async prepare(source, fuel, options) {
        if (typeof source !== "string" || source.length > 65536 ||
            new TextEncoder().encode(source).length > 65536 ||
            !Number.isInteger(fuel) || fuel < 1 || fuel > 16000000) throw RangeError("invalid source or fuel");
        return this.#request("prepare", [source, fuel], options);
    }

    async tick(plan, x, dx, options) {
        // A fresh instance may reuse the same numeric generation.
        if (!plan || plan !== this.#approved) throw Error("stale or unapproved plan");
        if ((x|0)!==x || (dx|0)!==dx) throw RangeError("expected i32 inputs");
        return this.#request("tick", [plan.generation, x, dx], options);
    }

    async batchInto(plan, input, output, budget, options) {
        if (!plan || plan !== this.#approved) throw Error("stale or unapproved plan");
        checkBatch(input, output, budget);
        return this.#request("batch", [plan.generation, new BigInt64Array(input), budget], options, output);
    }

    async roundtrip(value, options) {
        if (typeof value !== "bigint" || BigInt.asIntN(64, value)!==value) throw RangeError("expected i64");
        return this.#request("roundtrip", [value], options);
    }
}
