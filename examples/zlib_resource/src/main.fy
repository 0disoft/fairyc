module main;
import stream as stream;

@effects(console)
unsafe extern C fn i32 stream_report(i32 scenario, i32 result);

fn Result<i32, i32> run_case(i32 scenario) {
    let stream::Stream owner = stream::open(scenario)?;
    if (scenario == 3) { return .err(30); }
    let i32 value = stream::decode(ref owner, scenario)?;
    if (scenario == 4) { stream::close(owner); return .ok(value); }
    return .ok(value);
}

@effects(console)
fn i32 main() {
    for (var i32 scenario = 0; scenario < 5; scenario += 1) {
        let i32 outcome = switch (run_case(scenario)) {
            case .ok(value) : { value }
            case .err(code) : { -code }
        };
        let i32 failed = unsafe { stream_report(scenario, outcome) };
        if (failed != 0) { return 1; }
    }
    return 0;
}
