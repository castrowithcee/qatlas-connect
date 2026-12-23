---
title: Credentials
keywords: [Credentials, Secrets, Speicher, Schlüsselbund, Tresor, Umgebungsvariablen, Rolle, leer, Formular]
---
# Credentials

Ein **Credential** sagt, wie du dich bei einem Service anmeldest und wo die Secrets dafür liegen. Die Konfiguration selbst enthält kein Secret. Die Werte liegen im System-Schlüsselbund, dem Passwortspeicher deines Computers, im Tresor, einer geschützten Datei neben der Konfiguration, oder in Umgebungsvariablen.

## Die Liste

Die Liste gruppiert Credentials nach Provider und zeigt `NAME`, `SPEICHER` und `SECRETS`, wobei ein Haken jedes gespeicherte Secret markiert. Die Seitenleiste rechts zeigt den markierten Eintrag, mit der Zahl der Connections, die ihn nutzen. {next} wechselt in die Seitenleiste.

- {enter} oder {edit} öffnet das Formular. {new} fragt zuerst, ob du ein Credential oder ein Payload-Secret willst, siehe die Seite zu Payload-Secrets.
- {clone} kopiert, wo die Secrets liegen, nie einen Secret-Wert.
- {rename} öffnet das Formular beim Namen. {delete} fragt vorher, siehe Löschen unter Dialoge und Listen.
- {setup} startet die geführte Einrichtung.

Ist die Liste leer, sagt sie, dass es noch keine Credentials gibt. {new} beginnt auch hier mit der Frage nach Credential oder Payload-Secret.

## Das Formular

Es hat drei Abschnitte: Allgemein, Credential und Erweitert.

- Allgemein: `Name`, `Provider`, `ID` (schreibgeschützt, beim ersten Speichern vergeben).
- Eine Zeile für jedes Secret, das der Provider verlangt. Die Zeile sagt, ob ein Wert gespeichert ist, nie welcher. Bei Umgebungsvariablen enthält die Zeile den Namen der Variablen.
- {enter} auf einer solchen Zeile fragt maskiert nach dem Wert. Das geht bei einem gespeicherten Credential. Ein neues sagt, du sollst es zuerst speichern. {delete} auf der Zeile entfernt den gespeicherten Wert.
- Erweitert, `Secrets`: wo die Werte liegen: `Tresor`, `System-Schlüsselbund` oder `Umgebungsvariablen`. Ein neues Credential beginnt auf der Standard-Ablage, das ist der `Tresor`, bis du sie unter Einstellungen, Standardwerte änderst. Der Abschnitt ist zugeklappt, solange die Zeile auf `Tresor` steht. Ein hier nicht nutzbarer System-Schlüsselbund ist als nicht verfügbar markiert und nicht wählbar. Ist er die Standard-Ablage, ist stattdessen der Tresor gewählt und das Formular sagt es. Ein Credential, das ihn schon nutzt, behält ihn.

{save} speichert den Eintrag. {back} verlässt das Formular und fragt vorher nach, wenn du etwas getippt hast. Hat dein Tresor eine Passphrase, fragen das Speichern und das Ablegen eines Secrets danach.

Mehr dazu: `qconnect help configuration`.
