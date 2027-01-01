<p align="center"><img src="docs/logo.png" width="110" alt="Logo von LAGZERO LG Hub"></p>
<h1 align="center">LAGZERO LG Hub</h1>
<p align="center">Eigene, werbefreie Oberfläche für einen gerooteten LG-Fernseher (webOS).<br>Mit Studio und Emulator für Windows. Version 1.6.0 · von Adem Tasdemir</p>

![LG Hub: Das Fernsehbild läuft weiter, darüber liegt die Uhr, unten die Leiste](docs/bilder/leiste.jpg)

> **Stand:** Läuft auf einem LG 55NANO867NA mit webOS 5.6.2 und Homebrew Channel 0.8.0. Andere Modelle sind nicht getestet. Die Bilder hier zeigen den Emulator mit erfundenen Sendern.

## Nur ausprobieren, ohne Fernseher

1. Unter [Releases](../../releases/latest) **`LAGZERO.LG.Hub.Installer.exe`** laden und starten.
2. Auf dem Desktop **LAGZERO LG Hub Emulator** öffnen. Fertig.

![Emulator mit Fernbedienung](docs/bilder/emulator.jpg)

Der Emulator lädt genau die App, die auch auf den Fernseher kommt.

| Was | Wirkung |
|---|---|
| **Demo** | Erfundene Sender und Apps, ganz ohne Fernseher |
| **Mein Fernseher** | Holt echte Sender, Logos und Apps vom eigenen Fernseher |
| **Schalter „Live“** | Jede gespeicherte Änderung geht sofort auf den Fernseher und bleibt dort. Ist er aus, wird sie nachgeholt |
| **Auf den Fernseher bringen** | Einmalig übertragen, was man ausprobiert hat. Fehlt der LG Hub, wird er vorher installiert |
| **Letzte Übertragung rückgängig** | Unter „Mehr“. Der alte Stand wird vor jeder Übertragung am PC gesichert |
| **Echter Fernseher** | Zeigt das echte Bild. Fernbedienung und Maus bedienen dann den Fernseher |

## Auf dem LG-Fernseher installieren

**Nötig:** Root, der Homebrew Channel und daraus die App „LG Input Hook“ für die Home-Taste. Rooten geschieht auf eigenes Risiko und ist hier nicht beschrieben.

**1.** Am Fernseher den Homebrew Channel öffnen und oben rechts auf das Zahnrad gehen.

<img src="docs/bilder/homebrew-zahnrad.jpg" width="640" alt="Zahnrad im Homebrew Channel">

**2.** Links **SSH Server**, **Telnet** und **Block system updates** einschalten, dann **System reboot**. Ein LG-System-Update kann sonst den Root-Zugang löschen.

<img src="docs/bilder/homebrew-einstellungen.jpg" width="640" alt="Schalter im Homebrew Channel">

**3.** Am PC den Installer starten, **LAGZERO LG Hub Studio** öffnen und **„LG Hub installieren“** anklicken.

<img src="docs/bilder/studio-menue.jpg" width="640" alt="Menü des Studios">

**4.** **„Fernseher suchen“** und den eigenen Fernseher anklicken.

<img src="docs/bilder/studio-gefunden.jpg" width="640" alt="Gefundener Fernseher">

**5.** Etwa eine Minute warten, bis alle Zeilen grün sind.

<img src="docs/bilder/studio-installiert.jpg" width="640" alt="Installation abgeschlossen">

**6.** Telnet im Homebrew Channel wieder ausschalten. Es hat kein Passwort und wird nicht mehr gebraucht.

Meldet Windows einen unbekannten Herausgeber: „Weitere Informationen“, dann „Trotzdem ausführen“. Ausführlich steht alles in [`docs/Anleitung.html`](docs/Anleitung.html).

## Handy als Fernbedienung

Die App **`LAGZERO.LG.Fernbedienung.apk`** (Android 8 oder neuer) steuert den Fernseher direkt im WLAN, ohne PC. Zwei Ansichten: die Original-Fernbedienung und eine einfache.

1. APK am Handy laden, antippen und die Installation erlauben.
2. "Fernseher suchen" antippen. Der Fernseher zeigt oben rechts einen Code mit vier Ziffern.
3. Code eingeben, fertig. Die Kopplung bleibt gespeichert.

![Handy-App mit beiden Ansichten](docs/bilder/handy.jpg)

Eigene Tastenbelegungen aus dem Studio gelten auch am Handy. Einschalten geht nur, wenn am Fernseher "TV per WLAN einschalten" erlaubt ist. Mikrofon und Receiver-Taste gehen nicht. Gebaut wird die App mit `handy/bauen.ps1`.

## Was der Hub kann

**Kanäle und Favoriten.** Eigene Listen, sortieren am PC oder per QR-Code am Handy. LG-Favoriten werden übernommen.

![Kanalliste](docs/bilder/kanalliste.jpg)

**Apps holen.** LG Content Store und Homebrew Channel mit einem Klick, dazu die Wege für Netflix.

![Apps holen](docs/bilder/apps-holen.jpg)

**Uhr.** Fünf Layouts, Transparenz, Größe und Datum mit Vorschau.

![Einstellungen der Uhr](docs/bilder/uhr.jpg)

**Beim Ein- und Ausschalten.** Der Fernseher startet mit der Lautstärke, mit der er ausgeschaltet wurde. Beim Ausschalten werden Apps geschlossen und der Zwischenspeicher geleert, Anmeldungen bleiben.

**Dazu:** Begrüßung mit Unterschrift und Klang, HDMI-Eingänge, App-Updates, Speicher freimachen, PIN als Option, Deutsch und Türkisch.

| Taste | Wirkung |
|---|---|
| OK | Kanalliste, Auswahl bestätigen |
| ▲ ▼ oder Kanal +/− | Sender wechseln |
| Zahlen | Direkt zum Sender |
| Gelb / Rot / Blau | In Listen: Favorit / Suchen / In die Leiste |
| Zurück | Leiste ausblenden |
| Home | Zum LG Hub |

## Alles zurück

Im Studio **„Alles zurück“**. LG-Systemdateien werden nie verändert, der LG-Startbildschirm bleibt im Hub unter „Eingänge“ erreichbar.

## Was im Repo liegt

| Ordner | Inhalt |
|---|---|
| `hub/` | App für den Fernseher (HTML, CSS, JavaScript für Chrome 68) |
| `hub/dienst/` | Dienst auf dem Fernseher (Node 8): Sender, Apps, Einstellungen, Handy-Seite, Autostart |
| `studio/` | LAGZERO LG Hub Studio für Windows (Go) |
| `studio/emu.go`, `studio/web/emu*` | Emulator, Fernbedienung und Live-Übertragung |
| `installer/` | Windows-Installer (NSIS) |
| `docs/` | Anleitung, Bilder und [Projektverlauf](docs/Projektverlauf.md) |

## So funktioniert es

- Das Sat-Bild läuft als `service/webos-broadcast` direkt in der App.
- `/var/lib/webosbrew/init.d/60-lagzero-lghub` startet den Dienst. Er merkt, wenn der Fernseher aufwacht, und öffnet den Hub.
- Die Home-Taste (Code 773) läuft über LG Input Hook. Vorher wird die Tastenbelegung gesichert.
- Der Dienst hört auf Port 8780 im Heimnetz. Ohne den Schlüssel aus dem QR-Code antwortet er nicht.
- Das Studio verbindet sich über SSH und erzeugt dafür einen eigenen Schlüssel, der den PC nicht verlässt.

## Selbst bauen

Nötig sind Windows, Node, Go ab 1.22 und NSIS 3.

```powershell
mkdir werkzeuge; cd werkzeuge; npm init -y; npm install @webos-tools/cli@3.2.6; cd ..
.\bauen.ps1
```

Die Ergebnisse liegen in `ausgabe/`.

## Vor einer Veröffentlichung

- `hub/klang/mehter.mp3` ist eine fremde Aufnahme. Sie steckt in der App, im Installer und im Git-Verlauf. Vorher ersetzen und ein neues Repo ohne Verlauf anlegen.
- Eine Lizenz festlegen. Ohne sie darf niemand den Code weiterverwenden.

Fremdteile: [qrcode-generator](https://github.com/kazuhikoarase/qrcode-generator) (MIT), Schrift Inter (SIL Open Font License), `golang.org/x/crypto` und `golang.org/x/sys` (BSD).
