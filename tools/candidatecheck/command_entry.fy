module main;
import project_check_cli as check;
import native_cli as native;
import std::bytes as bytes;
import std::process as process;
@effects(filesystem,console,environment,clock) fn i32 main(){
    if(process::arg_count()<2){return 2;}var u8[16] name=[0;16];
    let n=switch(process::arg(1,ref mut name)){case .ok(p):{p}case .err(_):{return 2;}};
    let ref u8[] view=ref name;
    if(bytes::equal(view[..n],b"check")){return check::arguments();}
    if(bytes::equal(view[..n],b"build")){return native::run(false);}
    if(bytes::equal(view[..n],b"run")){return native::run(true);}return 2;
}
