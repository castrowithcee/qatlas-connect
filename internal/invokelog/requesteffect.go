package invokelog

// RequestEffect is the effect of a tool request operation, empty for any other operation.
func RequestEffect(operation string) string { return requestOperations[operation].effect }
