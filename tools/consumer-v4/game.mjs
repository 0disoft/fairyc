import {createMovement} from './brownie/movement.mjs';
import {createFrame} from './frame.mjs';
import {createScene} from './renderer.mjs';

function check(value, label) { if (!value) throw Error(label); }
async function digest(bytes) {
  const hash = await crypto.subtle.digest('SHA-256', bytes);
  return Array.from(new Uint8Array(hash), x=>x.toString(16).padStart(2,'0')).join('');
}

export async function play() {
  const adapter=await navigator.gpu?.requestAdapter();
  check(adapter,'no WebGPU adapter');
  const device=await adapter.requestDevice();
  const shader=await (await fetch('./scene.wgsl')).text();
  const packet=new Uint8Array(await (await fetch('./scene.bin')).arrayBuffer());
  const game=await createMovement({worker:true});
  const frame=createFrame();
  const draws=[];
  const canvas=document.querySelector('canvas').getContext('2d');
  try {
    for (const delta of [-1,-3]) {
      const positions=new Int32Array([10,39]);
      const movement=await game.advance(positions,new Int32Array([delta,1]),new Uint8Array(2),10,{grouped:true});
      check(movement.stop==='complete' && movement.spent===10 && movement.calls===1,'Brownie batch');
      const input=new Int32Array([positions[0],19,0,1,positions[1],9,0,1]);
      const result=await frame.run(2,new Uint8Array(input.buffer),{timeoutMs:10000});
      check(result.code===0,'frame');
      const rows=new Int32Array(frame.read().buffer);
      check(rows.join()===[0,10+delta,20,0,40,10].join(),'frame output');
      const words=new Int32Array(packet.buffer);
      for (let i=0;i<2;i++) {
        words[3+4*i]=rows[3*i+1];
        words[4+4*i]=rows[3*i+2];
      }
      const scene=createScene(packet,shader);
      const owner=scene.attach(device);
      const {pixels}=await scene.submit(owner,true).done;
      scene.detach(owner);
      for(let y=0;y<64;y++) for(let x=0;x<64;x++) {
        const hit=(x>=10+delta && x<18+delta && y>=20 && y<28) || (x>=40 && x<45 && y>=10 && y<17);
        const i=(64*y+x)*4;
        check(!pixels[i] && pixels[i+1]===(hit?255:0) && !pixels[i+2] && pixels[i+3]===255,'GPU pixel '+i);
      }
      canvas.putImageData(new ImageData(new Uint8ClampedArray(pixels),64,64),0,0);
      await new Promise(requestAnimationFrame);
      const hash=await digest(pixels);
      check(await digest(canvas.getImageData(0,0,64,64).data)===hash,'canvas');
      draws.push({delta,x:rows[1],fuel:movement.spent,hash});
    }
    const positions=new Int32Array([10,2147483647]);
    const trap=await game.advance(positions,new Int32Array([-3,1]),new Uint8Array(2),10,{grouped:true});
    check(trap.stop==='rule' && trap.error===6 && trap.offset===49 && trap.spent===9 &&
      positions.join()==='10,2147483647','Brownie rollback');
    const before=await digest(frame.read());
    const invalid=new Int32Array([2,1,0,0,2147483647,0,1,0]);
    const failure=await frame.run(2,new Uint8Array(invalid.buffer),{timeoutMs:10000});
    check(failure.code===4 && failure.row===1 && failure.reason===6 && await digest(frame.read())===before &&
          await digest(canvas.getImageData(0,0,64,64).data)===draws.at(-1).hash,'publication on failure');
    const {vendor,architecture,isFallbackAdapter}=adapter.info;
    return {vendor,architecture,isFallbackAdapter,draws,packet:Array.from(packet)};
  } finally { frame.close(); game.close(); device.destroy(); }
}
