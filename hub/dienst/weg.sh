#!/bin/sh
# Alles zurück: Home-Taste und LG-Startbildschirm wie vorher, Autostart weg, Dienst aus. Mit "alles" verschwinden auch App und Daten.
APP=/media/developer/apps/usr/palm/applications/de.lagzero.lghub; DATEN=/var/lib/webosbrew/lagzero-lghub
rm -f /var/lib/webosbrew/init.d/60-lagzero-lghub
[ -f "$DATEN/pid" ] && kill "$(cat "$DATEN/pid")" 2>/dev/null
pkill -f "$APP/dienst/hubd.js" 2>/dev/null; sleep 1
[ -f "$APP/dienst/hubd.js" ] && /usr/bin/node "$APP/dienst/hubd.js" zurueck < /dev/null
if [ "$1" = alles ]; then
  luna-send -w 20000 -n 6 luna://com.webos.appInstallService/dev/remove '{"id":"de.lagzero.lghub","subscribe":true}' < /dev/null > /dev/null 2>&1; sleep 4
  rm -rf "$DATEN"; [ -d "$APP" ] && { echo "FEHLER App noch da"; exit 1; }
fi
echo "OK zurueckgestellt"
