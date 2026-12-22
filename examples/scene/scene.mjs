import {createScene} from './renderer.mjs';

const n=10000;
function check(ok,why) { if(!ok) throw Error(why); }
async function kernel(name,Input,inputs,Output,outputs) {
    const batch=await (await import('./'+name+'/batch.mjs')).createBatch();
    const src=new Input(inputs*n), dst=new Output(outputs*n);
    const a=new Uint8Array(src.buffer), b=new Uint8Array(dst.buffer);
    return {src,dst,run(){
        const result=batch.run(batch.handle,n,a,b);
        check(result.code===0,name+' batch rejected');
    },close(){batch.close(batch.handle);}};
}

// Reuse the compiler's bindings and target, extending only the instance range.
function workload(template,move,transform,cull) {
    const words=new Uint32Array(8+8*n+21);
    words.set(template.subarray(0,8));
    const tail=template.subarray(16);
    check(template.length===37 && template[7]===2 && tail[1]===1920 && tail[2]===1080,'FGP2 template');
    const motion=move.src, points=transform.src, boxes=cull.src;
    for(let i=0;i<n;i++) {
        motion[4*i]=(i%100)*19;
        motion[4*i+1]=Math.floor(i/100)*10+30;
        points[n+i]=((i*17)%127-63)/32;
        points[2*n+i]=((i*37)%131-65)/32;
    }
    return frame=>{
        const shift=(frame%31-15)/32;
        for(let i=0;i<n;i++) {
            motion[4*i+2]=(frame+i)%13;
            motion[4*i+3]=(frame+i)%7;
            points[i]=((i*13)%137-68)/32+shift;
        }
        move.run();
        transform.run();
        const positions=move.dst, xyz=transform.dst;
        for(let i=0;i<n;i++) {
            const j=i*4;
            check(!positions[3*i] && xyz[i]===0,'failed transform');
            words[8+j]=positions[3*i+1];
            words[9+j]=positions[3*i+2];
            words[10+j]=words[11+j]=6;
            boxes[j]=xyz[n+i]-3;
            boxes[j+1]=xyz[2*n+i]-4;
            boxes[j+2]=xyz[3*n+i]+1.5;
            boxes[j+3]=0.03125;
        }
        cull.run();
        let count=n;
        for(let i=0;i<n;i++) {
            const j=i*4, x=boxes[j],y=boxes[j+1],z=boxes[j+2];
            const hit=Math.abs(x)<=1.03125 && Math.abs(y)<=1.03125 && z>=-0.03125 && z<=1.03125;
            check(!cull.dst[2*i] && cull.dst[2*i+1]===Number(hit),'visibility mismatch');
            if(!hit) continue;
            const at=8+4*count++;
            words[at]=(1+x)*960;
            words[at+1]=(1-y)*540;
            words[at+2]=words[at+3]=4;
        }
        check(count>n && count<2*n,'degenerate cull '+count+' '+[xyz[n],xyz[2*n],xyz[3*n],boxes[0],boxes[1],boxes[2]]);
        words[1]=frame+2;
        words[3]=count*16;
        words[7]=count;
        const off=8+4*count;
        words.set(tail,off);
        words[off+19]=count;
        return new Uint8Array(words.buffer,0,(off+21)*4);
    };
}

export async function measure(frames,warmup) {
    const adapter=await navigator.gpu.requestAdapter();
    check(adapter && !adapter.info.isFallbackAdapter && adapter.info.vendor==='intel' &&
        adapter.info.architecture==='gen-12lp','unexpected GPU');
    const timer=adapter.features.has('timestamp-query');
    const device=await adapter.requestDevice({requiredFeatures:timer?['timestamp-query']:[]});
    const live=new Set(), errors=[];
    device.onuncapturederror=e=>errors.push(e.error.message);
    let resources=0;
    for(const name of ['createBuffer','createTexture','createQuerySet']) {
        const make=device[name].bind(device);
        device[name]=desc=>{
            const obj=make(desc),destroy=obj.destroy.bind(obj);
            live.add(obj); resources++;
            obj.destroy=()=>{check(live.delete(obj),'double destroy'); destroy();};
            return obj;
        };
    }
    const kernels=[];
    let scene,owner;
    const samples=[];
    let afterWarmup,published=0;
    try {
        kernels.push(await kernel('move_row',Int32Array,4,Int32Array,3));
        kernels.push(await kernel('transform',Float32Array,3,Float32Array,4));
        kernels.push(await kernel('cull3',Float32Array,4,Uint32Array,2));
        const packet=new Uint8Array(await (await fetch('scene.bin')).arrayBuffer());
        const prepare=workload(new Uint32Array(packet.buffer),...kernels);
        scene=createScene(packet,await (await fetch('scene.wgsl')).text());
        owner=scene.attach(device,document.querySelector('canvas').getContext('webgpu'));
        let last;
        for(let i=0;i<frames+warmup;i++) {
            await new Promise(requestAnimationFrame);
            const begin=performance.now();
            if(i===warmup) afterWarmup=resources;
            const bytes=prepare(i);
            scene.update(owner,bytes);
            const prepared=performance.now();
            const result=await scene.submit(owner,false,{profile:true}).done;
            check(result && result.ticket.revision===i+2 && result.ticket.submission===i+1 &&
                errors.length===0 && document.visibilityState==='visible','invalid publication '+errors.join());
            published++;
            if(i>=warmup) samples.push([prepared-begin,result.uploadMs,result.gpuMs,begin-last,(bytes.byteLength-116)/16-n]);
            last=begin;
        }
    } finally {
        for(const k of kernels) k.close();
        if(owner) scene.detach(owner);
        device.destroy();
    }
    check(live.size===0 && scene.inFlight()===0 && !errors.length,'unreleased GPU work');
    return {timer,resources,afterWarmup,published,live:live.size,inFlight:scene.inFlight(),samples};
}
