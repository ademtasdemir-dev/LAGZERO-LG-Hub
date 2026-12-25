#!/bin/sh
# Startet den Dienst des LG Hub. Wird beim Hochfahren über /var/lib/webosbrew/init.d aufgerufen und kehrt sofort zurück.
HIER=/media/developer/apps/usr/palm/applications/de.lagzero.lghub/dienst
DATEN=/var/lib/webosbrew/lagzero-lghub
ART="${1:-boot}"
[ -f "$HIER/hubd.js" ] || exit 0
mkdir -p "$DATEN"; chmod 700 "$DATEN"
[ -f "$DATEN/pid" ] && kill "$(cat "$DATEN/pid")" 2>/dev/null
pkill -f "$HIER/hubd.js" 2>/dev/null
[ -f "$DATEN/dienst.log" ] && tail -c 60000 "$DATEN/dienst.log" > "$DATEN/dienst.log.neu" && mv "$DATEN/dienst.log.neu" "$DATEN/dienst.log"
(
  trap '' HUP
  n=0; art="$ART"
  while [ $n -lt 20 ]; do
    /usr/bin/node --max-old-space-size=40 --optimize-for-size "$HIER/hubd.js" "$art" >> "$DATEN/dienst.log" 2>&1 < /dev/null 200>&- &
    k=$!; wait $k; n=$((n+1)); art=weiter; [ -f "$HIER/hubd.js" ] || exit 0; sleep 5
  done
) > /dev/null 2>&1 < /dev/null 200>&- &
echo $! > "$DATEN/pid"
exit 0
