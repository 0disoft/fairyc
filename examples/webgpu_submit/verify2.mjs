import {createScene} from "./renderer.mjs";

function check(ok, reason) {
    if (!ok) throw Error(reason);
}
function rejects(fn) {
    try { fn(); } catch { return; }
    throw Error("accepted invalid transition");
}
const fetchPacket=async name=>new Uint8Array(await (await fetch(name+".bin")).arrayBuffer());
const digest=async pixels=>Array.from(new Uint8Array(await crypto.subtle.digest("SHA-256",pixels)),
    x=>x.toString(16).padStart(2,"0")).join("");

export async function verify() {
    const shader=await (await fetch("scene.wgsl")).text();
    const packet=await fetchPacket("scene");
    for (const [i,value] of [[1,0],[2,2],[3,16],[4,36],[5,12],[17,1],[19,0],[34,2]]) {
        const bad=packet.slice();
        new Uint32Array(bad.buffer)[i]=value;
        rejects(()=>createScene(bad,shader));
    }
    const scene=createScene(packet,shader);
    const canvas=document.createElement("canvas");
    document.body.append(canvas);
    const context=canvas.getContext("webgpu");
    const device=await (await navigator.gpu.requestAdapter()).requestDevice();
    const errors=[];
    device.onuncapturederror=e=>errors.push(e.error.message);
    let uploads=0, maps=0, pipelines=0;
    const buffer=device.createBuffer.bind(device), pipeline=device.createRenderPipeline.bind(device);
    device.createBuffer=desc=>{
        if (desc.usage & GPUBufferUsage.MAP_READ) maps++; else uploads++;
        return buffer(desc);
    };
    device.createRenderPipeline=desc=>{ pipelines++; return pipeline(desc); };
    const owner=scene.attach(device,context);
    const capture=async (token,w,h)=>{
        const result=await scene.submit(token,true,{profile:true}).done;
        check(result.gpuMs===null && result.uploadMs>=0,"unrequested timestamps");
        check(result.pixels.length===w*h*4 && canvas.width===w && canvas.height===h,"resize");
        return digest(result.pixels);
    };
    const golden=await capture(owner,64,64);
    const complete=device.queue.onSubmittedWorkDone.bind(device.queue);
    let release;
    const gate=new Promise(resolve=>release=resolve);
    device.queue.onSubmittedWorkDone=()=>Promise.all([complete(),gate]);
    const pending=Array.from({length:3},()=>scene.submit(owner));
    rejects(()=>scene.submit(owner));
    check(uploads===9 && maps===1,"overwrote an active slot or mapped display");
    const hd=await fetchPacket("hd");
    scene.update(owner,hd);
    rejects(()=>scene.update(owner,packet));
    rejects(()=>scene.update(owner,hd));
    release();
    for(const frame of pending) check(await frame.done===null,"published obsolete size");
    device.queue.onSubmittedWorkDone=complete;
    const hashes={};
    for (const [name,w,h] of [["hd",1280,720],["full",1920,1080],["odd",129,71]]) {
        if(name!=="hd") scene.update(owner,await fetchPacket(name));
        for (let i=0;i<6;i++) {
            await new Promise(requestAnimationFrame);
            check((await scene.submit(owner).done)?.ticket,"lost presentation");
        }
        hashes[name]=await capture(owner,w,h);
    }
    check(pipelines===1 && uploads===9 && maps===4,"resource reuse");
    let resume;
    device.queue.onSubmittedWorkDone=()=>new Promise(resolve=>resume=resolve);
    const late=scene.submit(owner);
    device.destroy();
    await device.lost;
    const next=await (await navigator.gpu.requestAdapter()).requestDevice();
    const current=scene.attach(next,context);
    rejects(()=>scene.submit(owner));
    resume();
    check(await late.done===null,"lost generation published");
    check(await capture(current,129,71)===hashes.odd,"recovery");
    scene.detach(current);
    next.destroy();
    check(!scene.inFlight() && !errors.length,errors.join("\n"));
    return {digest:golden,hashes,pipelines,uploads,maps};
}
