---
title: Services
keywords: [Services, Liste, Basis-URL, Provider-Notiz, neuer Service, leer, Formular]
---
# Services

Ein **Service** ist eine Instanz eines Systems, das du erreichst, etwa die Nextcloud auf deinem NAS: ein Provider und die Hauptadresse, unter der er antwortet.

## Die Liste

Die Liste gruppiert Services nach Provider und zeigt `NAME` und `BASIS-URL`. Die Seitenleiste rechts zeigt den markierten Service, mit der Zahl der Connections, die ihn nutzen. {next} wechselt in die Seitenleiste.

- {enter} oder {edit} öffnet das Formular. Auf einer Gruppenzeile klappt {enter} die Gruppe ein.
- {new} legt einen Service an. {clone} beginnt eine Kopie des markierten.
- {rename} öffnet das Formular beim Namen. {delete} fragt vorher, siehe Löschen unter Dialoge und Listen.
- {search} filtert die Liste. {setup} startet die geführte Einrichtung.

## Wenn die Liste leer ist

Die Liste sagt dann, dass es noch keine Services gibt. {new} wählt einen Provider und ergänzt seine Hauptadresse. {setup} legt ebenfalls einen Service an, zusammen mit einem Credential und einer Connection.

## Das Formular

- `Name`: ein frei gewählter Kurzname ohne Leerzeichen. Connections verweisen darüber auf den Service.
- `Provider`: die Art des Systems. Bei einem neuen Service öffnet {enter} die Tabelle der Provider.
- `ID`: schreibgeschützt. Sie wird beim ersten Speichern vergeben und bleibt, wenn du den Eintrag umbenennst.
- `Basis-URL`: die Hauptadresse, mit http oder https und ohne /api, etwa `https://nas.local`. Ein Provider ohne sie zeigt die Zeile nicht.
- Manche Provider haben Serveradressen statt oder neben der `Basis-URL`, etwa eine zum Empfangen und eine zum Senden. Jede hat eine Zeile für den Servernamen, `Port` und, wo es eine Wahl gibt, `Verschlüsselung`. Trage Name und Port so ein, wie dein Anbieter sie nennt, nie eine ganze Adresse mit `://`. Der Port beginnt mit dem zur Verschlüsselung üblichen und folgt ihr, solange du ihn nicht änderst. Eine freiwillige Adresse darf leer bleiben. Ein anderer Provider verwirft, was du hier eingetragen hast.
- `Provider-Notiz`: eine optionale Zeile dazu, wofür der Provider hier steht, etwa `Familien-Cloud`. Agents sehen sie, sie darf also kein Secret und keine persönlichen Daten enthalten.
- `Zertifikate`: zusätzliche Zertifikate, die nur für diese Adresse gelten, für ein Gerät zu Hause, das sein eigenes ausgestellt hat. {enter} öffnet den Dialog, siehe die Seite zu den Zertifikaten eines Service.

{save} speichert. {back} verlässt das Formular und fragt vorher nach, wenn du etwas getippt hast. Ein geänderter Name zeigt zuerst einen Probelauf, siehe die Seite zum Umbenennen. Hat dein Tresor eine Passphrase, fragt das Speichern danach.

Mehr dazu: `qconnect help configuration`.
