---
title: Schritt 3, Credential
keywords: [Credential, Secrets, Passwort, Token, Schlüsselbund, Tresor, Umgebungsvariablen, neues Credential]
---
# Schritt 3, Credential

Ein **Credential** sagt, wie du dich bei einem Service anmeldest und wo seine Secrets liegen. Die Konfiguration selbst enthält kein Secret.

- `Credential` listet die Credentials, die du für diesen Provider hast, und am Ende `(neues Credential)`. Ein vorhandenes wird unverändert genutzt und behält seine Secrets dort, wo sie sind.
- Bei `(neues Credential)` erscheinen weitere Zeilen:
  - `Name`: ein frei gewählter Kurzname ohne Leerzeichen.
  - Eine Zeile für jedes Secret, das der Provider verlangt, etwa `token-id`.
  - Unter Erweitert, `Secrets`: wo die Werte liegen. `Tresor` ist eine geschützte Datei neben der Konfiguration, mit einer Passphrase gesperrt. `System-Schlüsselbund` ist der Passwortspeicher deines Computers. `Umgebungsvariablen` passen zu Servern und Containern. Die Zeile beginnt auf der Standard-Ablage, das ist der `Tresor`, bis du sie änderst, und der Abschnitt bleibt zugeklappt, solange sie auf `Tresor` steht. Ein hier nicht nutzbarer System-Schlüsselbund ist als nicht verfügbar markiert und nicht wählbar. Ist er die Standard-Ablage, ist der Tresor gewählt und der Schritt sagt es.

Getippte Secrets sind maskiert und werden nie gezeigt. Gespeichert werden sie erst, wenn du in Schritt 6 speicherst. Bei `Umgebungsvariablen` nehmen die Zeilen den Namen einer Variablen, die das Secret enthält, nie das Secret selbst.

Eine Pflichtzeile darf nicht leer bleiben. Der Schritt sagt dann, du sollst das Secret tippen oder `Umgebungsvariablen` wählen. Eine Zeile, deren Hinweis sie optional nennt, darf leer bleiben.

{save} prüft den Schritt und geht zu Schritt 4. {back} geht zu Schritt 2 und behält deine Eingabe. Beim Abbrechen der Einrichtung gehen getippte Secrets verloren.

Mehr dazu: `qconnect help configuration`.
