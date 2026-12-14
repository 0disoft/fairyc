use search as search

@test
empty_input() {
    scan: search.Scan = search.finish(search.feed(search.start(), b""))
    assert(scan.lines == 0)
    assert(scan.matches == 0)
}

@test
match_crosses_reads() {
    first: search.Scan = search.feed(search.start(), b"prefix er")
    scan: search.Scan = search.finish(search.feed(first, b"ror\nERROR\n"))
    assert(scan.lines == 2)
    assert(scan.matches == 1)
}

@test
counts_unterminated_line_once() {
    scan: search.Scan = search.finish(search.feed(search.start(), b"\nerrorerror\r\nerror"))
    assert(scan.lines == 3)
    assert(scan.matches == 2)
}
