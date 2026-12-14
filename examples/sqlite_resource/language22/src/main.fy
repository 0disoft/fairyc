use sqlite as sqlite

@effects(filesystem)
extern C demo_closed() -> i32

@effects(console)
extern C demo_report(scenario: i32, outcome: i32) -> i32

@effects(filesystem)
run_case(scenario: i32) -> result[i32, i32] {
    db: sqlite.Database = try sqlite.open(scenario)
    value: i32 = try sqlite.query(view db, scenario)
    if (scenario == 6) {
        sqlite.close(move db)
        if (unsafe { demo_closed() } == 0) { return .err(50) }
        return .ok(value)
    }
    return .ok(value)
}

@effects(console, filesystem)
main() -> i32 {
    var scenario: i32 = 0
    for scenario < 7 {
        outcome: i32 = switch (run_case(scenario)) {
            case .ok(value) : { value }
            case .err(code) : { -code }
        }
        failed: i32 = unsafe { demo_report(scenario, outcome) }
        if (failed != 0) { return 1 }
        scenario += 1
    }
    return 0
}
