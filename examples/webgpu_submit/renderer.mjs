function parse(bytes) {
    if (!(bytes instanceof Uint8Array) || bytes.length % 4 || bytes.length > 2**24)
        throw Error("invalid packet");
    const raw = new Uint32Array(new Uint8Array(bytes).buffer);
    const v2 = raw[0]===0x32504746;
    const w = v2 ? raw.subarray(5) : raw;
    const n = w[2], t = 3 + 4*n;
    if ((!v2 && w[0] !== 0x31504746) || w[1] !== 1 || !n || n > 65536 ||
        w[t] !== 2 || w[t+3] !== 3 ||
        w[t+4] !== 4 || w.at(-1) !== 6 || w.length < t+21 || (w.length-t-18)%3)
        throw Error("invalid sprite list");
    const width=w[t+1], height=w[t+2];
    if (v2) {
        const floats = new Float32Array(raw.buffer,w.byteOffset);
        if (!raw[1] || raw[1]>0x7fffffff || raw[2]!==1 || raw[3]!==16*n ||
            raw[4]!==32 || raw[5]!==16 || !width || width>4096 || !height || height>4096 ||
            floats[t+5]!==width || floats[t+6]!==height) throw Error("invalid FGP2 header");
    } else if (width!==64 || height!==64) throw Error("invalid FGP1 target");
    const draws = [];
    for (let i=t+17; i<w.length-1; i+=3) {
        if (w[i] !== 5 || !w[i+2] || w[i+1]+w[i+2] > n) throw Error("invalid draw");
        draws.push([w[i+1],w[i+2]]);
    }
    return {width,height,revision:v2?raw[1]:0,vertices:w.subarray(3,t), storage:w.subarray(t+5,t+13),
        uniform:w.subarray(t+13,t+17), draws};
}

let nextDevice = 0;
// One active device per scene. The CPU snapshot survives a lost device.
// Each submission holds its own leases until both queue and readback settle.
export function createScene(packet, shader) {
    let cpu = parse(packet);
    let active, epoch = 0;
    const pending = new Set();
    function clear(state) {
        for (const slot of state.slots) if (!slot.busy) {
            for (const b of slot.buffers) b?.destroy();
            slot.buffers=[];
        }
        state.context?.unconfigure();
    }
    function configure(state, target) {
        if (!state.context) return;
        const {canvas}=state.context;
        canvas.width=target.width;
        canvas.height=target.height;
        state.context.configure({device:state.device,format:"rgba8unorm"});
    }
    function update(owner,bytes) {
        if (!active || active.owner!==owner) throw Error("stale device");
        const next=parse(bytes);
        if (!cpu.revision || next.revision<=cpu.revision) throw Error("stale packet");
        if (next.width!==cpu.width || next.height!==cpu.height) {
            try { configure(active,next); } catch(e) { detach(owner); throw e; }
        }
        cpu=next;
    }
    function attach(device,context=null) {
        if (active || !device || !Number.isSafeInteger(epoch+1) ||
            !Number.isSafeInteger(nextDevice+1)) throw Error("invalid device transition");
        const module = device.createShaderModule({code:shader});
        const pipeline = device.createRenderPipeline({
            layout:"auto",
            vertex:{module,entryPoint:"vertex",buffers:[{arrayStride:16,stepMode:"instance",
                attributes:[{shaderLocation:0,offset:0,format:"sint32x4"}]}]},
            fragment:{module,entryPoint:"shaded",targets:[{format:"rgba8unorm"}]},
            primitive:{topology:"triangle-list"}
        });
        const owner = Object.freeze({deviceID:++nextDevice,generation:++epoch});
        active = {owner,device,pipeline,context,slots:[],serial:0,published:0,inFlight:0};
        try { configure(active,cpu); } catch(e) { active=null; throw e; }
        device.lost.then(() => { if (active?.owner===owner) detach(owner); });
        return owner;
    }
    function detach(owner) {
        if (!active || owner!==active.owner) throw Error("stale device");
        clear(active);
        active=null;
    }
    function submit(owner, capture=false) {
        if (!active || active.owner!==owner || !Number.isSafeInteger(active.serial+1))
            throw Error("stale device");
        if (active.inFlight>=3) throw Error("in-flight limit");
        const state = active;
        const {device:d,pipeline} = state;
        const {width,height,revision}=cpu;
        const pitch=Math.ceil(width/64)*256;
        const ticket=Object.freeze({...owner,...(revision?{revision}:{}),submission:++active.serial});
        let slot=state.slots.find(s=>!s.busy);
        if (!slot) state.slots.push(slot={buffers:[]});
        slot.busy=true;
        let index=0;
        const held=[];
        function keep(resource) { held.push(resource); return resource; }
        function upload(data,usage) {
            let b=slot.buffers[index];
            if (!b || b.size!==data.byteLength) {
                b?.destroy();
                slot.buffers[index]=undefined;
                b=d.createBuffer({size:data.byteLength,usage:usage|GPUBufferUsage.COPY_DST});
                slot.buffers[index]=b;
            }
            index++;
            d.queue.writeBuffer(b,0,data);
            return b;
        }
        function release() {
            if (!pending.delete(ticket)) return;
            state.inFlight--;
            slot.busy=false;
            if (!revision || active!==state) {
                for (const b of slot.buffers) b?.destroy();
                slot.buffers=[];
            }
            for (const r of held) r.destroy();
        }
        pending.add(ticket);
        state.inFlight++;
        let read;
        try {
            const vertices=upload(cpu.vertices,GPUBufferUsage.VERTEX);
            const image=state.context && !capture ? state.context.getCurrentTexture() : keep(d.createTexture({size:[width,height],format:"rgba8unorm",
                usage:GPUTextureUsage.RENDER_ATTACHMENT|GPUTextureUsage.COPY_SRC}));
            const group=d.createBindGroup({layout:pipeline.getBindGroupLayout(0),entries:[
                {binding:0,resource:{buffer:upload(cpu.storage,GPUBufferUsage.STORAGE)}},
                {binding:1,resource:{buffer:upload(cpu.uniform,GPUBufferUsage.UNIFORM)}}
            ]});
            const encoder=d.createCommandEncoder();
            const pass=encoder.beginRenderPass({colorAttachments:[{view:image.createView(),
                loadOp:"clear",storeOp:"store",clearValue:[0,0,0,1]}]});
            pass.setPipeline(pipeline);
            pass.setBindGroup(0,group);
            pass.setVertexBuffer(0,vertices);
            for (const [first,count] of cpu.draws) pass.draw(6,count,0,first);
            pass.end();
            if (capture) {
                read=keep(d.createBuffer({size:pitch*height,usage:GPUBufferUsage.MAP_READ|GPUBufferUsage.COPY_DST}));
                encoder.copyTextureToBuffer({texture:image},{buffer:read,bytesPerRow:pitch},[width,height]);
            }
            d.queue.submit([encoder.finish()]);
        } catch (e) { release(); throw e; }
        const mapped=async()=>{
            if (!read) return;
            await read.mapAsync(GPUMapMode.READ);
            try {
                const src=new Uint8Array(read.getMappedRange()), pixels=new Uint8Array(width*height*4);
                for(let y=0;y<height;y++) pixels.set(src.subarray(y*pitch,y*pitch+width*4),y*width*4);
                return pixels;
            }
            finally { read.unmap(); }
        };
        const done=Promise.allSettled([d.queue.onSubmittedWorkDone(),mapped()]).then(results=>{
            if (revision!==cpu.revision || active?.owner!==owner || ticket.deviceID!==owner.deviceID ||
                ticket.generation!==epoch || ticket.submission>active.serial || ticket.submission<=active.published ||
                !pending.has(ticket)) return null;
            for (const result of results) if (result.status==="rejected") throw result.reason;
            active.published=ticket.submission;
            return {ticket,pixels:results[1].value};
        }).finally(release);
        return {ticket,done};
    }
    return {attach,detach,update,submit,inFlight:()=>pending.size};
}
