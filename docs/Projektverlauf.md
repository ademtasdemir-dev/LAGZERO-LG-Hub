# Projektverlauf

Zusammenfassung des Chats, in dem der LAGZERO LG Hub entstanden ist (Dezember 2026). Netzwerkadressen, Schlüssel und private Angaben sind weggelassen.

## Ausgangspunkt

Für einen Android-Fernseher gab es schon LAGZERO TV. Gewünscht war dasselbe für einen gerooteten LG mit webOS: Fernsehbild läuft weiter, darunter eine Leiste mit Karten, Kanalliste mit OK, Sender am Handy sortieren, keine Werbung.

Regeln von Anfang an: kein Firmware-Update, kein Werksreset, Tastenbelegung vorher sichern, der LG-Startbildschirm muss jederzeit zurückholbar sein.

## Schritte

1. **Prüfen, nur lesend.** Modell, webOS-Version, Root, Speicher, vorhandene Apps und Tastenbelegung.
2. **Machbarkeit.** Eine Test-App zeigte das Sat-Bild direkt in einer Web-App.
3. **Aufräumen am Fernseher.** Alte Bildschirmschoner-, VPN- und Kodi-Reste entfernt.
4. **LG Hub 1.0.0.** App, Dienst, Handy-Seite, Studio und Installer.
5. **Kodi repariert.** In der ZIP-Auswahl fehlte der USB-Stick, zwei tote Repositories wurden abgeschaltet.
6. **LG Hub 1.1.0.** Emulator mit Fernbedienung, Live-Schalter, Kachel „Apps holen“, Speicher freimachen, schnellere Oberfläche, neue Anleitung.
7. **LG Hub 1.1.1.** Die große Uhr war beim ersten Öffnen zu breit, weil ihre Schrift noch nicht geladen war. Behoben.
8. **LG Hub 1.2.0.** Startet mit der zuletzt eingestellten Lautstärke statt mit 100, räumt beim Ausschalten auf, zeigt Wege für Netflix.

## Entscheidungen und Erkenntnisse

| Thema | Ergebnis |
|---|---|
| LG-Oberfläche ganz löschen | Nein. Sie liegt auf einer schreibgeschützten Systempartition. Ein Eingriff kann den Fernseher unbrauchbar machen. Real belegt sie nur etwa 10 MB Arbeitsspeicher |
| Home-Taste | Über LG Input Hook. Der Weg über die Standard-App von webOS wurde vom System abgelehnt |
| Autostart | Über den Autostart-Ordner des Homebrew Channel, dazu Wecken nach dem Standby |
| App-Updates gingen nicht | Blocker-Apps hatten die LG-Server gesperrt. Gesperrt bleiben nur System-Updates |
| Fernseher wurde langsam | Zu viele Apps im Hintergrund, der ausgelagerte Speicher war voll. Dazu kosteten große durchsichtige Ebenen Bildrate |
| Zeiger vom PC | Künstliche Mausbewegungen löste webOS als „Zurück“ aus. Der Zeiger läuft deshalb über den Dienst des Hubs |
| Fernbedienung im Emulator | Eigenes Design mit den Funktionen einer LG-Fernbedienung, ohne Mikrofon |

## Messwerte am Fernseher

| Was | 1.0.0, Speicher voll | 1.1.0 |
|---|---|---|
| App-Liste öffnen, bis das Bild steht | 323 ms | 91 ms |
| Kanalliste öffnen | 185 ms | 136 ms |
| Rechenzeit je Tastendruck in Listen | 8,5 ms | 2,5 ms |
| Wartezeit vor dem ersten Umschalten | 260 ms | 0 ms |

Je ein Durchlauf, also Richtwerte. Vor der zweiten Messung wurden drei Apps im Hintergrund geschlossen.
