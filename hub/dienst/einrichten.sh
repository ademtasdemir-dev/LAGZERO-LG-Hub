#!/bin/sh
# Nach dem Installieren einmal als root: Rechte setzen, Autostart anlegen, Dienst starten.
APP=/media/developer/apps/usr/palm/applications/de.lagzero.lghub
[ -d "$APP" ] || { echo "FEHLER App fehlt"; exit 1; }
chown -R 0:0 "$APP"; find "$APP" -type d -exec chmod 755 {} +; find "$APP" -type f -exec chmod 644 {} +; chmod 755 "$APP"/dienst/*.sh
mkdir -p /var/lib/webosbrew/init.d
ln -sfn "$APP/dienst/start.sh" /var/lib/webosbrew/init.d/60-lagzero-lghub
"$APP/dienst/start.sh" hand
i=0; while [ $i -lt 20 ]; do sleep 1; if curl -s -m 2 http://127.0.0.1:8780/lebt | grep -q hub; then echo "OK Dienst laeuft"; exit 0; fi; i=$((i+1)); done
echo "FEHLER Dienst antwortet nicht"; tail -5 /var/lib/webosbrew/lagzero-lghub/dienst.log; exit 1
