module main;import std::process as p;import std::bytes as b;
fn i32 main(){if(p::arg_count()!=3){return 0;}var u8[64] data=[0;64];
let n=switch(p::arg(1,ref mut data)){case .ok(n):{n}case .err(_):{return 0;}};{let ref u8[] view=ref data;if(!b::equal(view[..n],b"--cache-root")){return 0;}}
let m=switch(p::arg(2,ref mut data)){case .ok(n):{n}case .err(_):{return 0;}};let ref u8[] view=ref data;return if(b::equal(view[..m],b"--cache-status")){42}else{0};}
