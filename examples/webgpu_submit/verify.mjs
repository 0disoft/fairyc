import {createScene} from "./renderer.mjs";

function check(ok, message) {
    if (!ok) throw Error(message);
}

function track(device, gate, cancelMap) {
    // Keep real WebGPU objects. Intercept only completion timing, map
    // cancellation and explicit destruction for the lifetime assertions.
    const held = new Set();
    let duplicates = 0;
    for (const method of ["createBuffer", "createTexture"]) {
        const create = device[method].bind(device);
        device[method] = desc => {
            const resource = create(desc);
            held.add(resource);
            const destroy = resource.destroy.bind(resource);
            resource.destroy = () => {
                if (!held.delete(resource)) duplicates++;
                destroy();
            };
            if (cancelMap && method === "createBuffer" && (desc.usage & GPUBufferUsage.MAP_READ)) {
                const map = resource.mapAsync.bind(resource);
                resource.mapAsync = mode => {
                    const pending = map(mode);
                    resource.unmap();
                    return pending;
                };
            }
            return resource;
        };
    }
    const queue = device.queue;
    const complete = queue.onSubmittedWorkDone.bind(queue);
    queue.onSubmittedWorkDone = () => Promise.allSettled([complete(),gate]).then(([r])=>{
        if (r.status === "rejected") throw r.reason;
    });
    return () => {
        check(!duplicates, "double destruction");
        return held.size;
    };
}

export async function verify() {
    const adapter = await navigator.gpu?.requestAdapter();
    if (!adapter) throw Error("WebGPU unavailable");
    const packet = new Uint8Array(await (await fetch("./scene.bin")).arrayBuffer());
    const shader = await (await fetch("./scene.wgsl")).text();
    const scene = createScene(packet, shader);
    packet.fill(0);
    let resume;
    const gate = new Promise(resolve => { resume = resolve; });
    const old = await adapter.requestDevice();
    const outstanding = track(old,gate,true);
    const previous = scene.attach(old);
    const canceled = scene.submit(previous,true);
    const canceledResult = canceled.done.then(()=>false, e=>e.name==="AbortError");
    const late = scene.submit(previous);
    await GPUQueue.prototype.onSubmittedWorkDone.call(old.queue);
    check(outstanding()===9 && scene.inFlight()===2,"released before completion");
    // Let the canceled map settle independently of the device loss test.
    resume();
    check(await canceledResult, "expected canceled map");
    await late.done;
    check(outstanding()===0,"failed map leaked resources");

    let unblock;
    const delay = new Promise(resolve=>{unblock=resolve;});
    old.queue.onSubmittedWorkDone = () => delay;
    const obsolete = scene.submit(previous);
    old.destroy();
    await old.lost;
    const next = await navigator.gpu.requestAdapter();
    const device = await next.requestDevice();
    const count = track(device,Promise.resolve(),false);
    const owner=scene.attach(device);
    let rejected=false;
    try { scene.submit(previous); } catch { rejected=true; }
    check(rejected && owner.generation===2,"stale device accepted");
    const a=scene.submit(owner), b=scene.submit(owner,true);
    check(scene.inFlight()===3,"serial submission");
    const [first,second]=await Promise.all([a.done,b.done]);
    check(first.ticket.submission===1 && second.ticket.submission===2 && count()===0,"lifetime");
    unblock();
    check(await obsolete.done===null && outstanding()===0 && scene.inFlight()===0,"stale completion");
    const {pixels}=second;
    for (let y=0;y<64;y++) for(let x=0;x<64;x++) {
        const hit=(x>=7 && x<15 && y>=20 && y<28) || (x>=40 && x<45 && y>=10 && y<17);
        const i=(y*64+x)*4;
        check(pixels[i]===0 && pixels[i+1]===(hit?255:0) && pixels[i+2]===0 && pixels[i+3]===255,
            "pixel mismatch at "+x+","+y);
    }
    const digest=Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",pixels)),x=>x.toString(16).padStart(2,"0")).join("");
    const {vendor,architecture,isFallbackAdapter}=next.info;
    scene.detach(owner);
    device.destroy();
    return {vendor,architecture,isFallbackAdapter,pixels:4096,digest};
}
