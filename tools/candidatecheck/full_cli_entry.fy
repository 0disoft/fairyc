module main;
import file_cli as cli;
@effects(filesystem,console,environment,network,clock) fn i32 main(){return cli::run();}
