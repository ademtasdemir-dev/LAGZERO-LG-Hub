// Nur im Emulator: ersetzt das Sat-Bild durch ein gemaltes Bild und nimmt Tasten von der Fernbedienung am PC an.
(function () {
  'use strict';
  const oben = window.parent !== window ? window.parent : null, sag = (art, x) => oben && oben.postMessage(Object.assign({ emu: 1, art: art }, x || {}), location.origin);
  const streu = s => { let h = 7; for (const c of String(s)) h = (h * 31 + c.charCodeAt(0)) >>> 0; return h; };
  const stil = document.createElement('style');
  stil.textContent = '.emubild{position:absolute;left:0;top:0;width:1920px;height:1080px;overflow:hidden}.emubild svg{position:absolute;left:-60px;top:-34px;width:2040px;height:1148px;animation:emuzug 34s ease-in-out infinite alternate}@keyframes emuzug{to{transform:translate(50px,20px) scale(1.03)}}@media(prefers-reduced-motion:reduce){.emubild svg{animation:none}}';
  document.head.appendChild(stil);
  function szene(s) {
    const h = streu(s.id), a = [205, 225, 255, 285, 330, 8, 24, 172][h % 8], f = (d, sa, li) => 'hsl(' + ((a + d) % 360) + ',' + sa + '%,' + li + '%)', z = i => ((h >> (i % 24)) % 97) / 97, art = (h >> 5) % 3; let v = '';
    const himmel = '<defs><linearGradient id="h" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="' + f(0, 55, 24) + '"/><stop offset=".62" stop-color="' + f(35, 65, 56) + '"/><stop offset="1" stop-color="' + f(55, 75, 72) + '"/></linearGradient></defs><rect width="2040" height="1148" fill="url(#h)"/><circle cx="' + (500 + z(3) * 1000) + '" cy="430" r="105" fill="' + f(55, 90, 86) + '" opacity=".9"/>';
    if (art === 0) for (let e = 0; e < 4; e++) { let p = 'M0 1148V' + (560 + e * 110); for (let i = 0; i <= 12; i++) p += 'L' + i * 170 + ' ' + (520 + e * 130 - (i % 2 ? 150 : 20) * z(i + e * 5) - (i % 2) * 60); v += '<path d="' + p + 'V1148z" fill="' + f(10 - e * 8, 42, 42 - e * 9) + '"/>'; }
    else if (art === 1) { v = '<rect y="640" width="2040" height="508" fill="' + f(20, 50, 34) + '"/>'; for (let e = 0; e < 9; e++) v += '<path d="M0 ' + (660 + e * 58) + 'q85 -' + (12 + e * 3) + ' 170 0t170 0 170 0 170 0 170 0 170 0 170 0 170 0 170 0 170 0 170 0 170 0V1148H0z" fill="' + f(20 + e * 3, 52, 40 - e * 3) + '" opacity=".75"/>'; v += '<path d="M' + (600 + z(6) * 700) + ' 700h230l-50 62h-130zM' + (700 + z(6) * 700) + ' 690v-190l105 175z" fill="#fff" opacity=".9"/>'; }
    else for (let e = 0; e < 3; e++) for (let i = 0; i < 16; i++) { const b = 150, x = i * 135 - 40 + e * 40, t = 420 + e * 130 - z(i * 3 + e) * 190; v += '<rect x="' + x + '" y="' + t + '" width="' + (b - 26) + '" height="800" fill="' + f(8, 38, 34 - e * 11) + '"/>'; if (e) for (let q = 0; q < 12; q++) if ((h >> ((q + i) % 20)) & 1) v += '<rect x="' + (x + 18 + (q % 3) * 32) + '" y="' + (t + 28 + (q / 3 | 0) * 52) + '" width="17" height="24" fill="' + f(55, 90, 74) + '" opacity=".85"/>'; }
    return '<svg viewBox="0 0 2040 1148" preserveAspectRatio="none">' + himmel + v + '</svg>';
  }
  // Sobald die App einen Sender öffnet, kommt statt des Tuners ein gemaltes Bild
  new MutationObserver(() => {
    const b = document.getElementById('bild'), v = b.querySelector('video'), src = v && v.querySelector('source'); if (!v || v.dataset.emu) return; v.dataset.emu = 1;
    const s = aktuell; if (!s) return; const q = quelle(s), male = () => { if (video !== v || b.querySelector('.emubild')) return; const e = document.createElement('div'); e.className = 'emubild'; e.innerHTML = szene(s); b.appendChild(e); };
    if (!q) { if (s.zu) return; v.dataset.da = 1; if (!s.radio) male(); }
    else src.addEventListener('error', () => { if (video !== v) return; male(); meld('Diese Adresse spielt nur der Fernseher ab, nicht dieser Browser.', 4500); });
  }).observe(document.getElementById('bild'), { childList: true });
  // Startet die App etwas, das es nur auf dem Fernseher gibt, zeigt der Emulator eine Hinweisseite
  const altStart = window.starteApp;
  window.starteApp = function (id, mehr) { const a = D.apps.find(x => x.id === id); altStart(id, mehr); sag('app', { id: id, name: a ? a.name : '', icon: a && a.icon ? BASIS + '/icon?id=' + encodeURIComponent(id) : '' }); };
  window.qr = () => sag('sender');
  const altFrage = window.fenster; window.fenster = function (titel, html, knoepfe, tasten) { if (titel === 'Fernseher neu starten') knoepfe = [[knoepfe[0][0], () => sag('neustart')], knoepfe[1]]; return altFrage(titel, html, knoepfe, tasten); };
  // Lautstärke der Begrüßung folgt der Fernbedienung am PC
  const ton = document.getElementById('mehter'), eig = Object.getOwnPropertyDescriptor(HTMLMediaElement.prototype, 'volume'); let laut = .4, roh = 1;
  Object.defineProperty(ton, 'volume', { get: () => roh, set: v => { roh = v; eig.set.call(ton, Math.max(0, Math.min(1, v * laut * ({ leise: .4, normal: .7, laut: 1 }[K && K.begruessung.klang] || .7)))); } });
  function taste(k, wieder) {
    const ziel = document.activeElement && document.activeElement.id === 'suche' ? document.activeElement : document.body;
    ['keydown', 'keyup'].forEach(n => { const e = new KeyboardEvent(n, { bubbles: true, cancelable: true, repeat: !!wieder }); Object.defineProperty(e, 'keyCode', { get: () => k }); ziel.dispatchEvent(e); });
  }
  window.addEventListener('message', e => {
    if (e.origin !== location.origin || !e.data || !e.data.emu) return; const d = e.data;
    if (d.art === 'taste') { window.focus(); taste(d.k, d.wieder); }
    if (d.art === 'home') { window.focus(); if (K) document.dispatchEvent(new CustomEvent('webOSRelaunch', { detail: {} })); }
    if (d.art === 'rad') document.dispatchEvent(new WheelEvent('wheel', { deltaY: d.y, bubbles: true }));
    if (d.art === 'laut') { laut = d.v; ton.volume = roh; }
    if (d.art === 'start') window.starteApp(d.id);
  });
  // Farbtasten auf der PC-Tastatur, dazu Bild auf/ab und Zahlen direkt. Rest reicht die Seite an die Fernbedienung weiter.
  document.addEventListener('keydown', e => {
    if (!e.isTrusted) return; const f = { F1: 403, F2: 404, F3: 405, F4: 406 }[e.key]; if (f) { e.preventDefault(); e.stopImmediatePropagation(); taste(f); return sag('gedrueckt', { k: f }); }
    if (document.activeElement && document.activeElement.id === 'suche') return; if (/^[+\-mh]$/i.test(e.key) || e.key === 'Home') { e.preventDefault(); return sag('zeichen', { z: e.key }); } sag('gedrueckt', { k: e.keyCode });
  }, true);
  document.addEventListener('pointerdown', () => sag('zeiger'), true);
  sag('bereit');
})();
