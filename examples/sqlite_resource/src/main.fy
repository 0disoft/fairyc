module main;

import sqlite as sqlite;

@effects(filesystem)
unsafe extern C fn i32 demo_closed();

@effects(console)
unsafe extern C fn i32 demo_report(i32 scenario, i32 outcome);

@effects(filesystem)
fn Result<i32, i32> run_case(i32 scenario) {
    let sqlite::Database db = sqlite::open(scenario)?;
    let i32 value = sqlite::query(ref db, scenario)?;
    if (scenario == 6) {
        sqlite::close(db);
        if (unsafe { demo_closed() } == 0) { return .err(50); }
        return .ok(value);
    }
    return .ok(value);
}

@effects(console, filesystem)
fn i32 main() {
    for (var i32 scenario = 0; scenario < 7; scenario += 1) {
        let i32 outcome = switch (run_case(scenario)) {
            case .ok(value) : { value }
            case .err(code) : { -code }
        };
        let i32 failed = unsafe { demo_report(scenario, outcome) };
        if (failed != 0) { return 1; }
    }
    return 0;
}
