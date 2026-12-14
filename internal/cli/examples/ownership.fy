resource Ticket {
    value: i32
    drop {}
}

consume(ticket: Ticket) -> i32 {
    return ticket.value
}

main() -> i32 {
    ticket := Ticket { value: 42 }
    return consume(move ticket) - 42
}
