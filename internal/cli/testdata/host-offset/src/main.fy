extern C offset(x: i32) -> i32
export answer(x: i32) -> i32 { return unsafe { offset(x) } }
