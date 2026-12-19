---
title: Trust a certificate
order: 3
keywords: [trust, certificate, question, approve, own device, cancel, vault, connections]
screens: [dialog:CertTrustTitle]
---
# Trust a certificate

This question comes when you save a service whose certificates changed, and a connection of it reads its secret from the encrypted vault. It names the address, the issuer and the expiry date of each certificate, and the connections that a yes approves.

**After a yes, those connections send their secrets to this address and trust the certificate shown.** Agree only if the certificate comes from your own device or from someone you trust. If you are not sure, cancel.

- {yes} saves the form and approves the named connections.
- {no} or {back} goes back to the form. Nothing is saved and nothing is approved.

The SHA-256 line is the fingerprint of the certificate. Compare it with the one your device shows if you want to be sure.

More on this: `qconnect help vault approve`.
