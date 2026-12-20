package hir

// BlockContainsUnsafeCode includes explicit unsafe scopes even when lowering
// leaves no unsafe operation in the resulting MIR.
func BlockContainsUnsafeCode(block Block) bool {
	for index := range block.Statements {
		if statementContainsUnsafeCode(&block.Statements[index]) {
			return true
		}
	}
	return expressionContainsUnsafeCode(block.Tail)
}

func statementContainsUnsafeCode(statement *Statement) bool {
	if statement == nil {
		return false
	}
	if expressionContainsUnsafeCode(statement.Target) || expressionContainsUnsafeCode(statement.Expression) {
		return true
	}
	if statement.For == nil {
		return false
	}
	return statementContainsUnsafeCode(statement.For.Initializer) ||
		expressionContainsUnsafeCode(statement.For.Condition) ||
		statementContainsUnsafeCode(statement.For.Post) || BlockContainsUnsafeCode(statement.For.Body)
}

func expressionContainsUnsafeCode(expression *Expression) bool {
	if expression == nil {
		return false
	}
	if expression.Kind == ExpressionUnsafe || expression.UnsafeScope != nil {
		return true
	}
	for index := range expression.Children {
		if expressionContainsUnsafeCode(&expression.Children[index]) {
			return true
		}
	}
	if expression.Block != nil && BlockContainsUnsafeCode(*expression.Block) {
		return true
	}
	for index := range expression.Arms {
		if expressionContainsUnsafeCode(&expression.Arms[index].Expression) {
			return true
		}
	}
	return false
}
