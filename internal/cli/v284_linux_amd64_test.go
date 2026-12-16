package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestV284RecordTransport(t *testing.T) {
	root, _ := llvmProject(t)
	manifest, err := os.ReadFile(filepath.Join(root, "fairy.toml"))
	if err != nil {
		t.Fatal(err)
	}
	writeV26(t, root, "fairy.toml", strings.Replace(string(manifest), "language/22", "language/21", 1))
	writeV26(t, root, "src/main.fy", `module main;
@repr(c::uint) enum State { Ready; Busy; Done; }
@repr(C) struct Packet { State state; i32 code; }
unsafe extern C fn Packet advance(Packet p);
fn i32 main(){
 let Packet p=Packet{.state=.Busy,.code=41};
 let Packet q=unsafe{advance(p)};
 return switch(q.state){case .Ready:{0} case .Busy:{1} case .Done:{q.code}};
}`)
	writeV26(t, root, "fairy.linux.json", `{"schema":"fairyc.linux-build/v1","sources":["packet.c"]}`)
	writeV26(t, root, "packet.c", `struct packet {unsigned state;int code;};struct packet advance(struct packet p){p.state++;p.code++;return p;}`)
	for _, id := range targetsV25() {
		llvmCLI(t, root, "build --backend native --release --target "+string(id))
		runNativeV26(t, root, id, 42)
	}
}
