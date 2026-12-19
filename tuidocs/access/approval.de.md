---
title: Eine Connection freigeben
keywords: [freigeben, Freigabe, Connection geändert, Quelle, origin, Plus, Minus, bleibt offen, alle freigeben, ablehnen]
---
# Eine Connection freigeben

**Nach einem Ja bekommt die Connection ihre Secrets, und Agents können sie ganz nutzen, so wie sie jetzt konfiguriert ist.** Gib nur frei, was du selbst geändert oder geprüft hast. Der **Tresor** ist die geschützte Ablage, die die Secrets bis dahin zurückhält.

## Worauf du achtest

- `Status` sagt, ob die Connection neu ist oder welche Teile sich geändert haben.
- `Quelle` sagt, woher die Änderung kommt. `changed outside qconnect` heißt, dass jemand die Konfigurationsdatei direkt bearbeitet hat: du, ein anderes Programm oder ein Agent. Das ist ein Hinweis, kein Beweis.
- `origin` ist die Adresse, an die das Secret geht. Kennst du sie nicht, gib nicht frei.
- `effects` sind die Arten von Aktionen, die ein Agent ausführen darf, etwa `read` (lesen) oder `delete` (löschen), `tools` die einzelnen Aktionen. `Targets` und `Pfade` begrenzen, was er erreicht und aus welchen Ordnern.
- `files` sind lokale Ordner, die sie nutzen darf, `forward` sind Payload-Secrets, gespeicherte Anmeldungen für andere Websites, die ihre Tools dort eintragen dürfen.
- `Zertifikate` nennt die Adresse und wer das zusätzliche Zertifikat ausgestellt hat, oder sagt, dass nur noch die Zertifikate des Betriebssystems gelten. Gib nur Zertifikate frei, die du kennst.

`+` markiert, was dazukommt, `-`, was wegfällt. `vorher -> nachher` zeigt einen ersetzten Wert. `unverändert` bleibt, wie es war. {space} zeigt oder verbirgt die unveränderten Einträge einer Liste.

## Die Antworten

- {yes} gibt die ganze Connection frei, wie sie jetzt ist, nicht nur die Änderung. Vorher wird vielleicht die Passphrase gefragt.
- {no} oder {back} geht zurück. Die Connection bleibt in der Liste und kann ihre Secrets nicht lesen.
- {logs} zeigt die Aufrufe und Änderungen dieser Connection im Protokoll. {copy} kopiert den Text.

Um eine Änderung abzulehnen, geh zurück und korrigiere oder lösche die Connection im Bereich Connections. Eine andere Ablehnung gibt es nicht.

## Alle freigeben

{approve.all} in der Liste fragt einmal für alle offenen Connections.

- {yes} gibt jede so frei, wie sie jetzt konfiguriert ist, auch die, die du nicht geöffnet hast. Es entfernt auch alte Freigaben, zu denen keine Connection mehr gehört.
- {no} oder {back} gibt keine frei.

Brich ab, wenn du auch nur einen Eintrag der Liste nicht erklären kannst.

Mehr dazu: `qconnect help vault approve`.
