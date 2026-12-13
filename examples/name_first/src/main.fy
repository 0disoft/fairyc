resource Token {
    value: i32

    drop {}
}

consume(token: Token) -> i32 {
    return token.value
}

positive(n: i32) -> i32 fails i32 {
    if n <= 0 {
        fail 9
    }
    return n
}

checked(n: i32) -> i32 fails i32 {
    value := try positive(n)
    return value
}

export sum(data: view []i32) -> i32 {
    var total: i32 = 0
    for value in data {
        total += value
    }
    n := checked(total) catch err {
        return err
    }
    token := Token { value: n }
    return consume(move token)
}

main() -> i32 {
    data: [2]i32 = [40, 2]
    return sum(view data) - 42
}
