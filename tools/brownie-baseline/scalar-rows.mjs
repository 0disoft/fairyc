// Shared by Node, the page and its module Worker.
export function scalarRows(vm,spec) {
  let previous;
  return spec.vectors.map(v=>{
    const profile=spec.profiles[v.profile];
    const plan=vm.prepare(v.source,profile,v.fuel,v.input_bytes);
    if(plan.status!==0) throw Error(v.id+": preparation failed");
    if(previous) {
      if(plan.generation===previous.generation) throw Error("generation reused");
      let rejected=false;
      try { vm.tick(previous,[]); } catch(e) { rejected=/stale or unapproved/.test(e.message); }
      if(!rejected) throw Error("expected stale plan rejection");
    }
    const args=v.hex!==undefined?[Uint8Array.fromHex(v.hex.repeat(v.repeat??1))]:
      profile.params.map(([,kind],i)=>kind==='bool'?v.cells[i]==='1':
        kind.endsWith('64')?BigInt(v.cells[i]):Number(v.cells[i]));
    const {generation,value,fuel_used,...event}=vm.tick(plan,args);
    if(generation!==plan.generation) throw Error("wrong generation");
    const generation_change=previous?'replaced':'initial';
    previous=plan;
    return {id:v.id,...event,generation_change,value:value===null?null:String(typeof value==='boolean'?+value:value),
      fuel_used:fuel_used===null?null:String(fuel_used),completed:event.outcome==='denied'?0:1,
      committed:event.outcome==='return'};
  });
}
