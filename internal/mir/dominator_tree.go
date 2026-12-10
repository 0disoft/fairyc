package mir

import "math/bits"

// jumps stores the 1st, 2nd, 4th, ... ancestor of each block. Binary lifting
// keeps deep joins and dominance queries logarithmic in the number of blocks.
type dominatorTree struct {
	depth  []int
	jumps  []uint32
	levels int
}

// In a reachable DAG, a block's immediate dominator is the common ancestor
// of all its predecessors in the already built part of the dominator tree.
func buildDominatorTree(entry BlockID, order []BlockID, indices map[BlockID]int, predecessors map[BlockID][]BlockID) *dominatorTree {
	if len(order) == 0 || order[0] != entry {
		return nil
	}
	for row, id := range order {
		indices[id] = row
	}
	for row := 1; row < len(order); row++ {
		incoming := predecessors[order[row]]
		if len(incoming) == 0 {
			return nil // A second root means a disconnected component.
		}
		for _, predecessor := range incoming {
			if previous, found := indices[predecessor]; !found || previous >= row {
				return nil // A missing predecessor or a cycle needs the fixed point.
			}
		}
	}
	levels := max(1, bits.Len(uint(len(order)-1)))
	// The admitted block count fits in 32 bits under the verifier budget.
	tree := &dominatorTree{depth: make([]int, len(order)), jumps: make([]uint32, len(order)*levels), levels: levels}
	for row := 1; row < len(order); row++ {
		incoming := predecessors[order[row]]
		parent := indices[incoming[0]]
		for _, predecessor := range incoming[1:] {
			parent = tree.commonAncestor(parent, indices[predecessor])
		}
		tree.depth[row] = tree.depth[parent] + 1
		offset := row * levels
		tree.jumps[offset] = uint32(parent)
		for level := 1; level < levels; level++ {
			previous := int(tree.jumps[offset+level-1])
			tree.jumps[offset+level] = tree.jumps[previous*levels+level-1]
		}
	}
	return tree
}

func (tree *dominatorTree) up(row, distance int) int {
	for level := 0; distance != 0; level, distance = level+1, distance>>1 {
		if distance&1 != 0 {
			row = int(tree.jumps[row*tree.levels+level])
		}
	}
	return row
}

func (tree *dominatorTree) commonAncestor(left, right int) int {
	if tree.depth[left] < tree.depth[right] {
		left, right = right, left
	}
	left = tree.up(left, tree.depth[left]-tree.depth[right])
	if left == right {
		return left
	}
	for level := tree.levels - 1; level >= 0; level-- {
		leftUp, rightUp := tree.jumps[left*tree.levels+level], tree.jumps[right*tree.levels+level]
		if leftUp != rightUp {
			left, right = int(leftUp), int(rightUp)
		}
	}
	return int(tree.jumps[left*tree.levels])
}

func (tree *dominatorTree) contains(target, candidate int) bool {
	distance := tree.depth[target] - tree.depth[candidate]
	return distance >= 0 && tree.up(target, distance) == candidate
}
