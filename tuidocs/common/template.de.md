---
title: Vorlage wählen
keywords: [Vorlage, Kopie, vorhanden, leer, neu, geführte Einrichtung, klonen]
---
# Vorlage wählen

Diese Liste fragt, wie ein neuer Eintrag oder die geführte Einrichtung beginnt, wenn es schon einen Eintrag zum Kopieren gibt. Sie öffnet sich nach {new} in einer Liste oder nach {setup}.

- **leer** beginnt mit einem leeren Formular.
- **aus vorhandenem Eintrag** zeigt deine Einträge. Tippen engt sie ein. {enter} auf einem öffnet ein neues Formular, das daraus gefüllt ist. In der geführten Einrichtung kopierst du eine Connection.

Was kopiert wird: Eine Connection übernimmt alles außer ihrem Namen. Ein Credential übernimmt nur, wo seine Secrets liegen, nie einen Secret-Wert. Ein Token übernimmt seine Modelle und ein künftiges Ablaufdatum. Prüfe den Namen vor dem Speichern, denn den wählst du selbst.

In Credentials fragt {new} zuerst, ob du ein Credential oder ein Payload-Secret willst. Das ist eine Liste mit zwei Zeilen und funktioniert genauso.

{enter} wählt die markierte Zeile. {back} geht von den Einträgen zurück zu den beiden Zeilen und schließt von dort die Liste, ohne etwas zu beginnen.

Mehr dazu: `qconnect help keys`.
