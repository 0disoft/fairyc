use main as app

@test
storage() {
    value := app.probe() catch err {
        assert(false)
        return
    }
    assert(value == 42)
}

@test
register_width() {
    assert(app.check_memory() == 0)
}
