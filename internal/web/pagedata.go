package web

// pageData is what the overview template renders: the secretfree Overview, together with this run's
// current admin status and, only while an approval still needs proving, the CSRF value its own masked form
// carries as a hidden field. adminError is never anything but a fixed, generic string: it never carries a
// vault's own error text, so nothing about why a passphrase failed ever reaches the page.
type pageData struct {
	Overview
	AdminActive        bool
	AdminUnprotected   bool
	VaultNoPassphrase  bool
	VaultMissing       bool
	VaultKept          bool
	AdminRemainingText string
	AdminError         string
	// HasRecoveryKey adds the way out of a forgotten passphrase to AdminError.
	HasRecoveryKey bool
	// CanStartOver offers an empty vault beside the passphrase form, and Interrupted says that one was begun and
	// never finished.
	CanStartOver, Interrupted bool
	CSRF                      string
	// CredentialsUsable reports whether this run was given a configuration store and a resolver at all, so
	// the overview page can hide the credential links rather than send a browser to a route that can only
	// ever refuse.
	CredentialsUsable bool
	// Notice is the one-time hint of the coupled session, "" without one.
	Notice string
	// LoadError says why the configuration could not be read; the page then shows no entries at all.
	LoadError string
	// Findings are the renames the vault shows that the configuration does not (see renamefind.go).
	Findings []findingView
}
