---
title: Ist das dein eigenes Gerät?
keywords: [eigenes Gerät, Zertifikat, Frage, vertrauen, NAS, private Adresse, abbrechen, geändert, Details, SHA-256]
---
# Ist das dein eigenes Gerät?

Diese Frage kommt, wenn eine Connection scheitert, weil dein System das Zertifikat des Servers nicht kennt. Ein **Zertifikat** ist der Nachweis, mit dem sich ein Gerät ausweist. Ein Gerät zu Hause, etwa ein NAS, stellt oft selbst eines aus, und dein System lehnt es dann ab. Qatlas Connect liest dieses Zertifikat selbst und fragt dich, du brauchst also keine Datei und keine Kenntnisse über Zertifikate.

## Wann sie kommt

- Wenn du eine Connection testest, in der geführten Einrichtung oder bei der Auswahl der Ziele, und die Adresse des Service am Zertifikat scheitert.
- Nur wenn die Adresse des Service ausschließlich auf private Adressen zeigt, etwa auf ein Gerät in deinem Heimnetz oder auf diesem Computer. Bei jeder anderen Adresse kommt die Frage nie. Du bekommst stattdessen einen Hinweis, und die Verbindung bleibt abgelehnt.
- Auch dann, wenn der Service schon ein Zertifikat hat und das Gerät jetzt ein anderes zeigt. Ersetzt ein Ja das bisherige, sagt die Frage zuerst, dass sich das Zertifikat geändert hat, etwa nach einem Update oder einer Neueinrichtung des Geräts. Bleibt das bisherige für eine andere Adresse des Service nötig, warnt sie, dass der Service schon einem Zertifikat vertraut und diese Adresse ein anderes zeigt.
- Ein Service mit mehreren Adressen, etwa eine zum Empfangen und eine zum Senden, wird Adresse für Adresse gefragt. Die Frage nennt die Adresse und wozu sie dient. Ein Nein speichert für diese Adresse nichts, und nach der nächsten wird trotzdem gefragt. Zeigt eine andere Adresse dasselbe Zertifikat, vertraut ein Ja dort auch dieser, weil ein Zertifikat für alle Adressen des Service gilt. Der Test läuft nur erneut, wenn du jede Frage bejaht hast.

Ist das Zertifikat abgelaufen, passt nicht zur Adresse oder ist nicht brauchbar, kommt keine Frage. Der Hinweis sagt dann, was zu tun ist.

## Deine Antwort

- {yes} speichert genau das gezeigte Zertifikat bei diesem Service und gibt die Connections frei, die nur deswegen geschlossen waren. Danach läuft der Test erneut. Eine nie freigegebene Connection bleibt geschlossen, und die Meldung nennt den zweiten Schritt: die Freigabe unter Zugriff, dann Freigaben. Bei einem geänderten Zertifikat ersetzt das neue das alte. Verlangt dein Tresor die Admin-Passphrase, kommt sie als Nächstes.
- {no} oder {back} bricht ab. Nichts wird geändert, und die Verbindung bleibt abgelehnt. Das ist die vorausgewählte Antwort.
- {info} zeigt die Details: wer das Zertifikat ausgestellt hat, bis wann es gilt und seinen SHA-256-Fingerabdruck. Du kannst ihn mit dem vergleichen, den dein Gerät anzeigt.

## Was du wissen solltest

**Antworte nur mit Ja, wenn du das Gerät selbst betreibst.** Kein Programm kann erkennen, ob dein eigenes Gerät antwortet oder ob sich ein anderes Programm auf dem Weg dafür ausgibt. Das entscheidest du einmal, bei der ersten Verbindung. Bist du nicht sicher, brich ab.

Nach einem Ja senden die Connections dieses Service ihre Secrets an diese Adresse und vertrauen diesem Zertifikat, und das nur für diesen Service.

Mehr dazu: `qconnect help vault approve`.
