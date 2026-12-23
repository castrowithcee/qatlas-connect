---
title: Schritt 2, Service
keywords: [Service, Basis-URL, Root-Adresse, wiederverwenden, neuer Service, Name]
---
# Schritt 2, Service

Ein **Service** ist eine Instanz eines Systems, etwa die Nextcloud, die auf deinem NAS läuft: der Provider und die Hauptadresse, unter der er erreichbar ist. Mehrere Connections können sich einen Service teilen.

- `Service` listet die Services, die du für diesen Provider schon hast, und am Ende `(neuer Service)`. Wähle mit {left} und {right} oder {enter}. Hast du einen, steht er in der ersten Zeile und ist schon gewählt. {save} ohne neue Wahl nutzt ihn weiter.
- Bei einem vorhandenen Service sagt der Schritt, dass er unverändert genutzt wird. An ihm ändert sich nichts, und die Zeilen darunter bleiben verborgen.
- Bei `(neuer Service)` erscheinen zwei weitere Zeilen:
  - `Name`: ein frei gewählter Kurzname ohne Leerzeichen, etwa `nas`. Andere Stellen verweisen darüber auf den Service.
  - `Basis-URL`: die Hauptadresse der Instanz, mit http oder https und ohne /api, etwa `https://nas.local`. Hat der Provider eine übliche Adresse, ist sie schon eingetragen.
  - Ein Provider mit Serveradressen ergänzt für jede den Servernamen, `Port` und, wo es eine Wahl gibt, `Verschlüsselung`. Trage Name und Port so ein, wie dein Anbieter sie nennt, nie eine ganze Adresse mit `://`. Ein Provider ohne Basis-URL zeigt diese Zeile nicht.

{save} prüft den Schritt und geht zu Schritt 3. Ein Name, den es schon gibt, wird abgelehnt, mit dem Hinweis, stattdessen diesen Service in der ersten Zeile zu wählen. {back} geht zurück zu Schritt 1.

Noch ist nichts gespeichert. Der neue Service wird in Schritt 6 zusammen mit allem anderen geschrieben.

Mehr dazu: `qconnect help configuration`.
