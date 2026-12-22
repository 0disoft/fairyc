import assert from 'node:assert/strict';
import {spawn, spawnSync} from 'node:child_process';
import {mkdirSync, writeFileSync} from 'node:fs';
import {pathToFileURL} from 'node:url';
import {resolve} from 'node:path';

const cases = [
  ['frame.update','alloc','use std.bytes as bytes\nhelper() -> usize {\n    b := bytes.empty()\n    return bytes.len(view b)\n}\nexport tick() -> usize { return helper() }'],
  ['frame.update','wait','@effects(wait)\nhelper() -> i32 { return 1 }\nexport tick() -> i32 { return helper() }'],
  ['kernel.irq','recursion','export tick() -> i32 { return tick() }'],
  ['kernel.irq','fp-or-vector','export tick(x: f32) -> f32 { return x }'],
];
function query(cwd, cmd, ok) {
  const r = spawnSync(process.env.FAIRYC,[cmd,'--json'],{cwd,encoding:'utf8',timeout:15000});
  assert.equal(r.status,ok ? 0 : 3,r.stderr);
  return JSON.parse(r.stdout);
}
function diagnostics(cwd,text) {
  return new Promise((accept,reject)=>{
    const child=spawn(process.env.FAIRYC_LSP || process.env.FAIRYC+'-lsp',[],{cwd,stdio:['pipe','pipe','inherit']});
    let result;
    const timer=setTimeout(()=>{child.kill(); reject(Error('LSP timeout'));},15000);
    const uri=pathToFileURL(resolve(cwd,'src/main.fy')).href;
    function send(method,params,id) {
      const data=JSON.stringify({jsonrpc:'2.0',method,params,id});
      child.stdin.write('Content-Length: '+Buffer.byteLength(data)+'\r\n\r\n'+data);
    }
    child.on('error',reject);
    child.on('exit',code=>{clearTimeout(timer);if(code===0 && result) accept(result);else reject(Error('LSP exit '+code));});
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
          send('textDocument/didOpen',{textDocument:{uri,languageId:'fairyc',text,version:1}});
        }
        if(m.method==='textDocument/publishDiagnostics' && m.params.uri===uri) {
          result=m.params.diagnostics;
          send('shutdown',null,2);
        }
        if(m.id===2) send('exit',null);
      }
    });
    send('initialize',{processId:process.pid,rootUri:pathToFileURL(cwd).href,capabilities:{}},1);
  });
}
for(const [profile,reason,src] of cases) {
  const cwd=resolve(reason);
  mkdirSync(cwd+'/src',{recursive:true});
  writeFileSync(cwd+'/fairy.toml','schema = "fairyc.manifest/v1"\n[package]\nuid = "example.probe"\nname = "probe"\nversion = "1.0.0"\nlanguage = "fairyc-language/24"\nsource = "src"\n[execution]\n"main::tick" = "'+profile+'"\n');
  for(const ok of [false,true]) {
    const text=(ok?'export tick() -> i32 { return 1 }':src)+'\n';
    writeFileSync(cwd+'/src/main.fy',text);
    const cli=query(cwd,'check',ok).diagnostics;
    const effects=query(cwd,'effects',ok);
    const lsp=await diagnostics(cwd,text);
    console.log(JSON.stringify({profile,reason,ok,cli,lsp,effects}));
    assert.equal(effects.accepted,ok);
    if(ok) { assert.equal(cli.length+lsp.length,0); continue; }
    const violation=effects.functions.find(f=>f.profile===profile);
    assert.equal(violation.forbidden,reason);
    if(reason==='alloc') assert.match(violation.path.join(' '),/\$drop\$Buffer.*buffer_drop_raw/);
    assert.equal(cli.length,1);
    assert.equal(cli[0].code,'E7103');
    assert.equal(lsp.length,1);
    assert.equal(lsp[0].code,cli[0].code);
    for(const key of ['start','end']) {
      const pos=lsp[0].range[key];
      const byte=Buffer.byteLength(text.split('\n').slice(0,pos.line).map(s=>s+'\n').join('')+
        text.split('\n')[pos.line].slice(0,pos.character));
      assert.equal(byte,cli[0].location[key+'Byte']);
    }
  }
}
