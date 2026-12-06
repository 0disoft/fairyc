module selection;

fn i32 lesser(i32 left, i32 right) {
    if (left < right) {
        return left;
    }
    return right;
}

fn i32 minimum(i32 left, i32 right) {
    return lesser(left, right);
}

fn i64 keep_value(i64 value) {
    return value;
}
