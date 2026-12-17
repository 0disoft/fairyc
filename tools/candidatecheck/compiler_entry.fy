module main;
import module_project_cli as project;
import std::process as process;
import std::bytes as bytes;
@effects(filesystem,console) fn i32 main(){
    if(process::arg_count()!=3){return 2;}
    var u8[32] command=[0;32];let count=switch(process::arg(1,ref mut command)){case .ok(n):{n}case .err(_):{return 2;}};
    let ref u8[] flag=ref command;if(!bytes::equal(flag[..count],b"--c-project-file")){return 2;}
    var u8[4096] path=[0;4096];let size=switch(process::arg(2,ref mut path)){case .ok(n):{n}case .err(_):{return 2;}};
    let ref u8[] name=ref path;return project::run(name[..size]);
}
