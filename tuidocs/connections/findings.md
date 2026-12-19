---
title: Renames found in the vault
order: 11
keywords: [found renames, adopt, finish, put back, hint line, vault, renamed by hand, unfinished, ambiguous]
screens: [findings]
---
# Renames found in the vault

The vault, the protected store for your secrets, keeps entries under the name of a credential or connection. If you rename an entry by hand in the configuration file, or a rename stopped half way, the vault still holds the old name. Then a hint line appears at the foot of the Connections, Credentials or Approvals (permissions to read from the vault) list. {enter} on it opens this list.

## The list

It shows the `KIND`, the `NAME`, the `NEW NAME` and the `STATE` of each finding:

- `renamed by hand`: the configuration has the new name already, the vault the old one.
- `unfinished`: a rename that stopped before it was done.
- `ambiguous`: the vault could belong to more than one entry. Nothing is suggested. Check it by hand.

Below the rows, the marked finding is explained in a few sentences. If the vault is locked, the hint line first says so, and {lock} unlocks it.

## Keys

- {up} and {down} choose a finding.
- {enter} acts on it. For a hand rename it adopts the rename, so the vault follows the configuration. For an unfinished one it finishes the rename.
- {revert} puts a credential back under its old name. It works only for the unfinished rename of a credential.
- {back} closes the list.

Adopting, finishing and putting back first show the dry run of the rename, see the page on renaming, and change nothing until you confirm. An encrypted vault asks for its passphrase first, unless you entered it in this window a short while ago.

More on this: `qconnect help configuration`.
