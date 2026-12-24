---
title: Is this your own device?
order: 4
keywords: [own device, certificate, question, trust, nas, private address, cancel, changed, details, sha-256]
screens: [dialog:DeviceTitle]
---
# Is this your own device?

This question comes when a connection fails because your system does not know the certificate of the server. A **certificate** is how a device proves that it is the one you mean. A device at home, such as a NAS, often makes its own, and then your system refuses it. Qatlas Connect reads that certificate itself and asks, so you need no file and no knowledge of certificates.

## When it comes

- When you test a connection, in the guided setup or when you pick targets, and the address of the service fails at the certificate.
- Only if the address of the service points to private addresses only, such as a device in your home network or on this computer. For any other address the question never comes. You get a note instead and the connection stays refused.
- Also when the service already has a certificate and the device now shows another one. If a yes replaces the old one, the question says first that the certificate has changed, for example after an update or a new setup of the device. If another address of the service still needs the old one, it warns that the service already trusts a certificate and this address shows another one.
- A service with several addresses, such as one to receive and one to send, is asked about one address after the other. The question names the address and what it is for. A no saves nothing for that address, and the next one is still asked. If another address shows the same certificate, a yes there trusts this one too, because a certificate counts for all addresses of the service. The test runs again only after a yes to every question.

If the certificate is expired, does not fit the address or cannot be used, there is no question. The note says what to do instead.

## Your answer

- {yes} saves exactly the certificate shown for this service and approves the connections that were closed only because of it. Then the test runs again. A connection that was never approved stays closed, and the message names the second step: approve it under Access, then Approvals. After a yes on a changed certificate, the new one replaces the old one. If your vault asks for the admin passphrase, it comes next.
- {no} or {back} cancels. Nothing is changed and the connection stays refused. This is the preselected answer.
- {info} shows the details: who issued the certificate, until when it is valid and its SHA-256 fingerprint. You can compare the fingerprint with the one your device shows.

## What to know

**Say yes only if you run the device yourself.** No program can tell whether your own device answers or whether another program on the way pretends to be it. You decide that once, with the first connection. If you are not sure, cancel.

After a yes, the connections of this service send their secrets to this address and trust this certificate, and only for this service.

More on this: `qconnect help vault approve`.
