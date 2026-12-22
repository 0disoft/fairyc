import assert from 'node:assert/strict';
import {spawn, spawnSync} from 'node:child_process';
import {mkdirSync, readFileSync, writeFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {resolve} from 'node:path';

const cases = [
  ['frame.update','alloc','use std.bytes as bytes\nhelper() -> usize {\n    b := bytes.empty()\n    return bytes.len(view b)\n}\nexport tick() -> usize { return helper() }'],
  ['frame.update','wait','use worker as w\nhelper() -> i32 { return w.dispatch() }\nexport tick() -> i32 { return helper() }'],
  ['kernel.irq','recursion','first() -> i32 { return second() }\nsecond() -> i32 { return first() }\nexport tick() -> i32 { return first() }'],
  ['kernel.irq','fp-or-vector','export tick(x: f32) -> f32 { return x }'],
];
function query(cwd, cmd, ok, ...flags) {
  const r = spawnSync(process.env.FAIRYC,[cmd,'--json',...flags],{cwd,encoding:'utf8',timeout:15000});
  assert.equal(r.status,ok ? 0 : 3,r.stderr);
  return JSON.parse(r.stdout);
}
function diagnostics(cwd,versions) {
  return new Promise((accept,reject)=>{
    const child=spawn(process.env.FAIRYC_LSP || process.env.FAIRYC+'-lsp',[],{cwd,stdio:['pipe','pipe','inherit']});
    const result=[];
    const timer=setTimeout(()=>{child.kill(); reject(Error('LSP timeout'));},15000);
    const uri=pathToFileURL(resolve(cwd,'src/main.fy')).href;
    function send(method,params,id) {
      const data=JSON.stringify({jsonrpc:'2.0',method,params,id});
      child.stdin.write('Content-Length: '+Buffer.byteLength(data)+'\r\n\r\n'+data);
    }
    child.on('error',reject);
    child.on('exit',code=>{clearTimeout(timer);if(code===0 && result.length===versions.length) accept(result);else reject(Error('LSP exit '+code));});
    let buf=Buffer.alloc(0);
    child.stdout.on('data',chunk=>{
      buf=Buffer.concat([buf,chunk]);
      while (true) {
        const i=buf.indexOf('\r\n\r\n');
        if(i<0) return;
        const n=Number(/Content-Length: *(\d+)/i.exec(buf.toString('ascii',0,i))[1]);
        if(buf.length<i+4+n) return;
        const m=JSON.parse(buf.subarray(i+4,i+4+n));
        buf=buf.subarray(i+4+n);
        if(m.id===1) {
          send('initialized',{});
          send('textDocument/didOpen',{textDocument:{uri,languageId:'fairyc',text:versions[0],version:1}});
        }
        if(m.method==='textDocument/publishDiagnostics' && m.params.uri===uri) {
          assert.equal(m.params.version,result.length+1);
          result.push(m.params.diagnostics);
          if(result.length===versions.length) send('shutdown',null,2);
          else send('textDocument/didChange',{textDocument:{uri,version:result.length+1},
            contentChanges:[{text:versions[result.length]}]});
        }
        if(m.id===2) send('exit',null);
      }
    });
    send('initialize',{processId:process.pid,rootUri:pathToFileURL(cwd).href,capabilities:{textDocument:{publishDiagnostics:{relatedInformation:true}}}},1);
  });
}
for(const [profile,reason,src] of cases) {
  const cwd=resolve(reason);
  mkdirSync(cwd+'/src',{recursive:true});
  writeFileSync(cwd+'/fairy.toml','schema = "fairyc.manifest/v1"\n[package]\nuid = "example.probe"\nname = "probe"\nversion = "1.0.0"\nlanguage = "fairyc-language/24"\nsource = "src"\n[execution]\n"main::tick" = "'+profile+'"\n');
  if(reason==='wait') writeFileSync(cwd+'/src/worker.fy','/* 🧵 */ @effects(wait)\nexport dispatch() -> i32 { return 1 }\n');
  const bad=src.replace('export tick','/* 🧭 */ export tick')+'\n';
  const good='export tick() -> i32 { return 1 }\n';
  writeFileSync(cwd+'/src/main.fy',bad);
  // Keep disk contents unchanged during both overlay edits.
  const versions=await diagnostics(cwd,[bad,good,bad]);
  assert.deepEqual(versions[2],versions[0]);
  function matchRange(location,range) {
    const lines=readFileSync(resolve(cwd,location.path),'utf8').split('\n');
    for(const key of ['start','end']) {
      const pos=range[key];
      assert.ok(pos.line>=0 && pos.line<lines.length && pos.character>=0 && pos.character<=lines[pos.line].length);
      const byte=Buffer.byteLength(lines.slice(0,pos.line).map(s=>s+'\n').join('')+
        lines[pos.line].slice(0,pos.character));
      assert.equal(byte,location[key+'Byte']);
    }
  }
  for(const ok of [false,true]) {
    const text=ok?good:bad;
    writeFileSync(cwd+'/src/main.fy',text);
    const cli=query(cwd,'check',ok).diagnostics;
    const effects=query(cwd,'effects',ok);
    const trace=query(cwd,'effects',ok,'--trace');
    const lsp=versions[Number(ok)];
    assert.equal(trace.schema,'fairyc.execution/v2');
    assert.deepEqual(trace.functions,effects.functions);
    assert.equal(trace.accepted,ok);
    assert.equal(effects.accepted,ok);
    console.log(JSON.stringify({profile,reason,ok,cli,lsp,effects,trace}));
    if(ok) { assert.equal(cli.length+lsp.length+trace.diagnostics.length,0); continue; }
    const violation=effects.functions.find(f=>f.profile===profile);
    assert.equal(violation.forbidden,reason);
    if(reason==='alloc') {
      assert.match(violation.path.join(' '),/\$drop\$Buffer.*buffer_drop_raw/);
      assert.ok(cli[0].related.some(r=>r.role==='execution-drop' && r.location));
    }
    if(reason==='wait') assert.ok(cli[0].related.some(r=>r.location.path==='src/worker.fy'));
    if(reason==='recursion') assert.match(violation.path.join(' '),/::tick .*::first .*::second .*::first$/);
    assert.equal(cli.length,1);
    assert.equal(cli[0].code,'E7103');
    assert.equal(lsp.length,1);
    assert.equal(lsp[0].code,cli[0].code);
    assert.equal(lsp[0].message,'execution contract '+profile+': '+reason+' via '+violation.path.join(' -> '));
    assert.deepEqual(trace.diagnostics,[{...cli[0],message:lsp[0].message}]);
    matchRange(cli[0].location,lsp[0].range);
    const sites=(cli[0].related??[]).filter(s=>s.location);
    const links=(lsp[0].relatedInformation??[]).filter(s=>s.location.uri.startsWith('file:'));
    assert.equal(links.length,sites.length);
    for(const [i,site] of sites.entries()) {
      assert.equal(links[i].location.uri,pathToFileURL(resolve(cwd,site.location.path)).href);
      matchRange(site.location,links[i].location.range);
    }
  }
}
