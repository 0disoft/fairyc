use main as app

@test
vectors() {
    data: [5]u8 = [1, 2, 3, 4, 32]
    assert(app.sum(view data) == 42)
    assert(thread.sum(view data) == 42)
    assert(app.lanes() == 40)
}

@test
atomics() {
    app.counter()
}
