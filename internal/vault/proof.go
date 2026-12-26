package vault

// PassphraseProven reports whether TakePassphraseProof would, without reading any file.
func (v *Vault) PassphraseProven() bool { return v.proven.Load() }

// TakePassphraseProof reports once whether a person set or gave the passphrase in this process since the last
// call. A vault opened with its machine key proves nobody.
func (v *Vault) TakePassphraseProof() bool { return v.proven.Swap(false) }

// ReadBack decrypts the document of a vault unlocked in this process again from disk.
func (v *Vault) ReadBack() error {
	v.setSeen(nil)
	_, err := v.load()
	return err
}

// PlainFileName is the file that holds the secrets of a vault without a passphrase.
const PlainFileName = plainFile

// EncryptedFileNames are the other files a vault keeps at the top of its directory, the key files of the
// machine key and the recovery key apart.
func EncryptedFileNames() []string {
	return []string{secretsFile, keyFile, recipientFile, bridgeFile, previousFile, approvalsFile, tokensFile,
		settingsFile}
}
