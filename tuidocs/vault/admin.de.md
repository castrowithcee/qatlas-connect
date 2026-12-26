---
title: Passphrase für eine Änderung
keywords: [Admin-Passphrase, Admin-Sitzung, speichern, zum Fortfahren Tresor entsperren, Änderung bestätigen, falsche Passphrase]
---
# Passphrase für eine Änderung

Bei einem verschlüsselten Tresor braucht jede Änderung seine Passphrase: einen Eintrag speichern, ein Secret ablegen, eine Connection freigeben, einen Token anzeigen. So kann ein Agent, ein KI-Programm, das für dich arbeitet, das nicht aus Versehen selbst ändern. Ein Programm, das gezielt dieses Fenster bedient, während du darin arbeitest, hält das nicht auf. Die Frage kommt vor der ersten Änderung in diesem Fenster.

- `Zum Speichern: Admin-Passphrase`: Der Tresor ist offen, es fehlt nur der Nachweis.
- `Zum Fortfahren: Tresor entsperren`: Der Tresor ist auch in diesem Fenster gesperrt. Die Passphrase öffnet ihn hier und belegt die Änderung in einem Zug. Für Agents öffnet sie ihn nicht. Das macht {lock}.

## Die Antworten

- {enter} prüft die Passphrase. Stimmt sie, läuft die begonnene Aktion sofort, und die **Admin-Sitzung** beginnt: Weitere Änderungen in diesem Fenster laufen ohne diese Frage, bis du eine Weile keine Taste drückst, üblich sind 10 Minuten. Andere Fenster fragen selbst.
- {back} bricht ab. Nichts wird gespeichert, und deine Eingaben im Formular sind noch da.

Eine falsche Passphrase ändert nichts. Du kannst sie erneut tippen. Hast du sie vergessen, legst du mit {next} und deinem Wiederherstellungsschlüssel eine neue fest, und diese Frage will danach die neue. Ohne diesen Schlüssel führt {next} zu einem leeren Tresor. Die begonnene Änderung läuft dann nicht weiter.

Steht `Admin-Leerlauf` in den Tresor-Einstellungen auf 0, kommt die Frage vor jeder Änderung.

## Wann du abbrichst

Die Frage folgt auf etwas, das du selbst getan hast: ein Speichern, eine Freigabe, ein {enter} in einer Liste. Brich ab, wenn du nicht weißt, was sie ausgelöst hat, oder wenn du dir bei der Änderung nicht mehr sicher bist. Du kannst die Aktion jederzeit wiederholen.

Tippe die Passphrase nur hier ein, in einem Fenster, das du selbst geöffnet hast, nie in einen Chat mit einem Agent. Wer sie kennt, kann alles ändern und freigeben.

Mehr dazu: `qconnect help vault`.
