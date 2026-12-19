---
title: Alte Einstellungen übernehmen
keywords: [übernehmen, alte Einstellungen, config.yaml, frühere Version, Zeiten, Sicherung]
---
# Alte Einstellungen übernehmen

Frühere Versionen hielten einige Einstellungen des Tresors in der Konfigurationsdatei `config.yaml`: die Leerlaufzeit, den Admin-Leerlauf und wie viele Tage des Protokolls bleiben. Sie gehören jetzt in den Tresor, wo nur die Passphrase sie ändern kann. Die Frage kommt einmal, nachdem du den Tresor entsperrt hast, wenn die Datei noch solche Werte enthält. Sie listet sie auf.

- {yes} übernimmt die gezeigten Werte in den Tresor. Ab dann gelten sie.
- {no} oder {back} behält die Einstellungen, die der Tresor jetzt hat. Hat noch niemand welche festgelegt, sind das die üblichen Werte. {enter} tut dasselbe.

Beide Antworten entfernen die alten Werte aus `config.yaml`, die Frage kommt also nicht wieder. Eine Sicherung der Datei bleibt, und die Meldung danach nennt sie.

## Wann du Nein sagst

Auch andere Programme können `config.yaml` beschreiben, ein Agent ebenso. Sag nur Ja, wenn du die Werte als deine eigenen erkennst. Achte besonders auf:

- einen sehr langen `idle_timeout` oder `admin_timeout`: Der Tresor bliebe länger offen, oder Änderungen liefen länger ohne Passphrase.
- eine sehr kleine Zahl bei `retention_days`: Das Protokoll älterer Aufrufe würde gelöscht.

Bist du nicht sicher, wähle {no}. Es geht nichts verloren: Du kannst jeden Wert später selbst eintragen, unter Einstellungen im Reiter Tresor.

Mehr dazu: `qconnect help vault settings`.
