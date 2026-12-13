package cli

import "testing"

func TestRawAccessSnapshotsPointerBeforeLength(t *testing.T) {
	root := writeWorkspaceSessionFixture(t, `module main;
fn i32 main() {
    let u8 n = 7;
    let u8 m = 9;
    var ptr u8 p = unsafe { ref n as ptr u8 };
    let ref u8[] data = unsafe {
        byte_slice::from_raw_parts(ref n, p, {
            p = ref m as ptr u8;
            let usize length = 1;
            length
        })
    };
    assert(data[0] == 7);
    assert(unsafe { *p } == 9);
    return 0;
}`)
	lockTestWorkspace(t, root)
	checkLockedNativeWorkspaceStatus(t, root, 0)
}
