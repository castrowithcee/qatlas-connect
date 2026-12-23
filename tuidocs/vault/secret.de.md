---
title: Secret speichern oder entfernen
keywords: [Secret, speichern, entfernen, maskiert, Passwort, Schlüssel, Token, ersetzen, Credential]
---
# Secret speichern oder entfernen

Ein **Secret** ist das Passwort oder der Schlüssel, mit dem sich ein Credential anmeldet. Beide Fragen gehören zu einer Secret-Zeile im Formular eines Credentials.

## Secret speichern

Tippe den Wert oder füge ihn ein. Die Zeile zeigt nur Punkte, und einen gespeicherten Wert zeigt das Programm nie wieder. Die Frage nennt das Credential und den Ort: den System-Schlüsselbund, also den Passwortspeicher deines Computers, oder den Tresor.

- {enter} speichert ihn sofort, ohne weiteres {save}. Ein früherer Wert wird ersetzt und lässt sich nicht zurückholen. Bei einem verschlüsselten Tresor wird vorher vielleicht die Passphrase gefragt. Hat der Tresor noch keine Passphrase, legst du sie vorher fest. Ohne sie wird nichts gespeichert.
- {back} speichert nichts. Ein früherer Wert bleibt.

Eine leere Zeile wird abgelehnt. Brich ab, wenn du nicht sicher bist, dass der Wert zur gezeigten Zeile gehört: Ein falscher fällt erst auf, wenn der Service die Anmeldung ablehnt. Teste danach eine Connection, die ihn nutzt.

## Secret entfernen

- {yes} löscht den gespeicherten Wert. Er lässt sich nicht zurückholen. Connections mit diesem Credential können sich dann nicht mehr anmelden, bis du einen neuen speicherst.
- {no}, {back} oder {enter} behält ihn.

Eine Umgebungsvariable, ein außerhalb dieses Programms gesetzter Wert, wird nie gelöscht.

Das Entfernen hier macht einen Schlüssel beim Service im Allgemeinen nicht ungültig. Könnte ihn jemand anderes kennen, lösche ihn auch beim Service.

Wähle {no}, wenn du den Wert nur ersetzen willst. Drücke dann {enter} auf der Zeile und tippe den neuen.

Mehr dazu: `qconnect help credential`.
