module main;
import image as image;

@effects(console)
unsafe extern C fn i32 image_report(i32 scenario, i32 result);

fn Result<i32, i32> run_case(i32 scenario) {
    let image::Writer writer = image::open(scenario)?;
    if (scenario == 2) { return .err(20); }
    if (scenario == 3) { return .ok(image::finish(writer)); }
    return .ok(image::width(ref writer));
}

@effects(console)
fn i32 main() {
    for (var i32 scenario = 0; scenario < 4; scenario += 1) {
        let i32 outcome = switch (run_case(scenario)) {
            case .ok(value) : { value }
            case .err(code) : { -code }
        };
        let i32 failed = unsafe { image_report(scenario, outcome) };
        if (failed != 0) { return 1; }
    }
    return 0;
}
