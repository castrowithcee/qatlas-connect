---
title: Zertifikat vertrauen
keywords: [vertrauen, Zertifikat, Frage, freigeben, eigenes Gerät, abbrechen, Tresor, Connections]
---
# Zertifikat vertrauen

Diese Frage kommt, wenn du einen Service speicherst, dessen Zertifikate sich geändert haben und von dem eine Connection ihr Secret aus dem verschlüsselten Tresor liest. Sie nennt die Adresse, den Aussteller und das Ablaufdatum jedes Zertifikats und die Connections, die ein Ja freigibt.

**Nach einem Ja senden diese Connections ihre Secrets an diese Adresse und vertrauen dem gezeigten Zertifikat.** Stimme nur zu, wenn das Zertifikat von deinem eigenen Gerät oder von jemandem stammt, dem du vertraust. Bist du nicht sicher, brich ab.

- {yes} speichert das Formular und gibt die genannten Connections frei.
- {no} oder {back} geht zurück ins Formular. Nichts wird gespeichert und nichts freigegeben.

Die Zeile mit SHA-256 ist der Fingerabdruck des Zertifikats. Vergleiche ihn mit dem, den dein Gerät anzeigt, wenn du sichergehen willst.

Mehr dazu: `qconnect help vault approve`.
