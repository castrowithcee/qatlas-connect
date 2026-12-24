package provider

// TestFailure is a connection test that ran and failed with an explanation of its own. A tester returns it
// together with its Class, and the surfaces show Text instead of Explain. Text is made of fixed texts of the
// provider only, never of anything a server answered.
type TestFailure struct {
	Class Class
	Text  string
}

func (e *TestFailure) Error() string { return e.Text }
