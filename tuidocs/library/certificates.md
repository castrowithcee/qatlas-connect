---
title: Certificates of a service
order: 2
keywords: [certificate, certificates, trust, https, own device, paste, file, remove, issuer, sha-256]
screens: [dialog:FormCertsTitle]
---
# Certificates of a service

A **certificate** is how a device proves that it is the one you mean when you open its address over https. Your operating system already knows the certificates of the usual websites. A device at home, such as a NAS, often uses one that it made itself. Your system does not know it, so the connection is refused.

This dialog adds such a certificate to one service. It then counts only for the address of that service, not for any other.

## Entering it

- Paste the text of the certificate. It starts with `BEGIN CERTIFICATE`.
- Or type the path of a file that holds it. {enter} sets it.
- {back} cancels and changes nothing.

Only certificates are accepted. Anything else is refused, and the message does not repeat what you typed.

## Afterwards

The form shows how many certificates are set. {info} on the row shows the issuer, the expiry date and the SHA-256 fingerprint of each. {delete} on the row removes them. Nothing counts until you save the form with {save}.

If a connection of this service reads its secret from the encrypted vault, saving asks once whether you trust the certificate, see the page on trusting a certificate.

For your own device you rarely need to enter anything by hand. When a test of a connection fails at the certificate of a device in your private network, the TUI asks "Is this your own device?" itself.

More on this: `qconnect help configuration`.
