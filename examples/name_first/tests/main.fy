use main as app

@test
success() {
    data: [2]i32 = [40, 2]
    assert(app.sum(view data) == 42)
}

@test
failure() {
    data: [1]i32 = [0]
    assert(app.sum(view data) == 9)
}
