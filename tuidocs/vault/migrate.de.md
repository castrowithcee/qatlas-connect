---
title: Secrets aus credentials.yaml übernehmen
keywords: [migrieren, credentials.yaml, alte Datei, frühere Version, Datei löschen, Klartext]
---
# Secrets aus credentials.yaml übernehmen

Frühere Versionen hielten Secrets in der Datei `credentials.yaml`, lesbar für jeden, der deine Dateien lesen kann. Aus ihr wird kein Secret mehr gelesen: Ein Credential, dessen Secret nur dort steht, funktioniert erst, wenn das Secret im Tresor ist. Diese Aktion holt die Secrets mit bis zu drei Fragen in den Tresor.

## Passphrase des Tresors

Kommt nur, wenn der Tresor gesperrt ist. Ist er offen, kommt stattdessen vielleicht die übliche Frage nach der Passphrase für eine Änderung. Das Programm muss nachsehen, was der Tresor schon enthält. {enter} prüft die Passphrase und macht weiter. {back} bricht ab, und nichts hat sich geändert.

## credentials.yaml migrieren?

Listet, was übernommen würde, als `Credential.Feld`, nie einen Wert. Außerdem nennt die Frage die Credentials, die künftig aus dem Tresor statt aus dem System-Schlüsselbund lesen, dem Passwortspeicher deines Computers.

- {yes} kopiert die Secrets in den Tresor, prüft, dass sie angekommen sind, und stellt diese Credentials um.
- {no} oder {back} schreibt nichts. {enter} tut dasselbe. Wähle das, wenn die Liste ein Credential nennt, das du nicht kennst.

Ließ sich der Schlüsselbund für ein Credential nicht prüfen, nennt eine Warnung es. Ein Wert, den nur der Schlüsselbund hat, wird dann nicht übernommen. Willst du sichergehen, brich ab, entsperre den Schlüsselbund und wiederhole die Aktion.

Gibt es noch keinen Tresor, folgt das Angebot, eine Passphrase festzulegen. Ohne sie sind die Secrets so lesbar wie vorher.

## credentials.yaml löschen?

Kommt, nachdem alles übernommen ist, und sagt, was übernommen wurde.

- {yes} löscht die alte Datei. Das lässt sich nicht rückgängig machen, aber ihre Secrets sind im Tresor.
- {no} oder {back} behält sie. Die Secrets liegen dann zusätzlich weiter lesbar auf diesem Computer.

Ja ist meist richtig. Wähle {no} nur, wenn du in der Datei noch etwas nachsehen willst, und lösche sie danach selbst. Datensicherungen der Datei werden nicht gelöscht.

Mehr dazu: `qconnect help vault migrate`.
