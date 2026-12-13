use main as app

@test
specialization() {
    assert(app.answer() == 42)
}

@test
target_selection() {
    when target.arch == riscv64 {
        assert(app.profile() == 64)
    } else {
        assert(app.profile() == 42)
    }
}
