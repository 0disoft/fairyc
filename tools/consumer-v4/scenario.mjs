// Each move starts from a snapshot. The last two inputs must not publish.
export const scenario={
  rule:"rule move_x(x: i32, dx: i32): i32 {\n    return x + dx\n}\n",
  moves:[[10,39,-1,1],[10,39,-3,1],[10,2147483647,-3,1]],
  budget:10,
  vertical:[19,9,1],
  invalid:[2,1,0,0,2147483647,0,1,0]
};
