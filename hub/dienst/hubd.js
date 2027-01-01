// LAGZERO LG Hub – kleiner Dienst auf dem Fernseher (webOS, Node 8, läuft als root).
// Er liest Sender und Apps, merkt sich die Einstellungen, liefert die Handy-/PC-Seite und startet den Hub nach dem Einschalten.
'use strict';
const http = require('http'), fs = require('fs'), path = require('path'), crypto = require('crypto'), cp = require('child_process'), os = require('os'), url = require('url');
const VERSION = '1.6.0', APP = 'de.lagzero.lghub', PORT = Number(process.env.HUB_PORT) || 8780;
const TEST = process.env.HUB_TEST || '';                     // Ordner mit Testdaten: dann ohne Fernseher
const DATEN = process.env.HUB_DATEN || '/var/lib/webosbrew/lagzero-lghub';
const HIER = __dirname, APPDIR = path.dirname(HIER);
const TASTEN = '/home/root/.config/lginputhook/keybinds.json', UPDATES = '/mnt/lg/cmn_data/var/palm/data/com.webos.appInstallService/updateInfo';
const HOME_LG = 'com.webos.app.home', HOME_TASTE = '773';

function log() { const z = new Date().toISOString() + ' ' + Array.prototype.join.call(arguments, ' '); console.log(z); }
function lies(p, sonst) { try { return JSON.parse(fs.readFileSync(p, 'utf8')); } catch (e) { return sonst; } }
function schreib(p, o) { fs.writeFileSync(p + '.neu', JSON.stringify(o)); fs.renameSync(p + '.neu', p); }
const warte = ms => new Promise(r => setTimeout(r, ms));

// ---------- Luna ----------
function luna(uri, p, ms) { if (TEST) return Promise.resolve(testLuna(uri, p)); return lunaEinmal(uri, p, ms).then(r => r.leer ? warte(150).then(() => lunaEinmal(uri, p, ms)) : r); }
function lunaEinmal(uri, p, ms) {
  return new Promise(ok => {
    const c = cp.spawn('luna-send', ['-w', String(ms || 6000), '-n', '1', 'luna://' + uri, JSON.stringify(p || {})], { stdio: ['ignore', 'pipe', 'ignore'] });
    const t = []; let aus = false; const uhr = setTimeout(() => c.kill('SIGKILL'), (ms || 6000) + 2000);
    c.stdout.on('data', b => t.push(b));
    const ende = () => { if (aus) return; aus = true; clearTimeout(uhr); try { ok(JSON.parse(Buffer.concat(t).toString('utf8'))); } catch (e) { ok({ returnValue: false, errorText: 'Keine Antwort', leer: !t.length }); } };
    c.on('error', ende); c.on('close', ende);
  });
}
/** Dauerhaft zuhören. Bricht die Verbindung ab, wird sie neu aufgebaut. */
function horch(uri, p, f) {
  if (TEST) return;
  const c = cp.spawn('luna-send', ['-i', 'luna://' + uri, JSON.stringify(p)], { stdio: ['ignore', 'pipe', 'ignore'] }); let rest = '';
  c.stdout.on('data', b => { rest += b.toString('utf8'); const z = rest.split('\n'); rest = z.pop(); z.forEach(s => { if (!s.trim()) return; let j; try { j = JSON.parse(s); } catch (e) { return; } f(j); }); if (rest.length > 200000) rest = ''; });
  c.on('error', () => {}); c.on('close', () => setTimeout(() => horch(uri, p, f), 4000));
}

// ---------- Einstellungen ----------
const STANDARD = {
  version: 1, sprache: 'de',
  uhr: { layout: 'voll', datum: 'lang', transparenz: 70, groesse: 100, sekunden: false, vollbild: false },
  begruessung: { an: true, klang: 'normal' },
  pin: { an: false, salz: '', hash: '' },
  leiste: { zeit: 20, apps: ['youtube.leanback.v4', 'netflix', 'com.disney.disneyplus-prod', 'amazon', 'org.xbmc.kodi', 'com.wbd.stream', 'com.netrtl.tvnow', 'joyn', 'ard.mediathek', 'com.3827031.168353', 'lg.exxen.com', 'tv.stremioorigin.app'] },
  sender: { verschluesselte: true, liste: 'fav', letzter: '' },
  speicher: { auto: false, putzen: true, zu: false }, listen: [], versteckt: [], eigene: [], belegt: {}, autostart: true, homeTaste: false, eingerichtet: false
};
const CONF = path.join(DATEN, 'einstellungen.json'); let K, stand = 1, warter = [], vorne = '';
function mische(a, b) { if (Array.isArray(a) || a === null || typeof a !== 'object') return b === undefined ? a : b; const o = {}; Object.keys(a).forEach(k => o[k] = mische(a[k], b && b[k])); if (b) Object.keys(b).forEach(k => { if (!(k in o)) o[k] = b[k]; }); return o; }
function ladeKonf() { try { fs.mkdirSync(DATEN); } catch (e) {} const x = lies(CONF, null) || lies(CONF + '.alt', null); K = mische(STANDARD, x || {}); }
function speichere() { if (fs.existsSync(CONF)) try { fs.copyFileSync(CONF, CONF + '.alt'); } catch (e) {} schreib(CONF, K); stand++; wecke(); }
function wecke() { const w = warter; warter = []; w.forEach(f => f()); }
const pinHash = (p, s) => crypto.createHash('sha256').update(s + ':' + p).digest('hex');
function oeffentlich() { const o = JSON.parse(JSON.stringify(K)); o.pin = { an: K.pin.an, gesetzt: !!K.pin.hash }; return o; }

const S = (v, n) => String(v === undefined || v === null ? '' : v).replace(/[\u0000-\u001f]/g, ' ').slice(0, n || 200);
const L = (v, n) => Array.isArray(v) ? v.slice(0, n) : [];
const eins = (v, l, s) => l.indexOf(v) >= 0 ? v : s, zahl = (v, a, b, s) => { v = Number(v); return isFinite(v) ? Math.max(a, Math.min(b, Math.round(v))) : s; };
/** Übernimmt nur bekannte Felder in gültigen Grenzen. */
function uebernimm(n) {
  if (n.sprache !== undefined) K.sprache = eins(n.sprache, ['de', 'tr'], K.sprache);
  if (n.uhr) { const u = K.uhr, v = n.uhr; if ('layout' in v) u.layout = eins(v.layout, ['voll', 'gestapelt', 'mitte', 'rechts', 'analog', 'aus'], u.layout); if ('datum' in v) u.datum = eins(v.datum, ['lang', 'kw', 'kurz', 'zahlen', 'aus'], u.datum); if ('transparenz' in v) u.transparenz = zahl(v.transparenz, 0, 95, u.transparenz); if ('groesse' in v) u.groesse = zahl(v.groesse, 40, 100, u.groesse); ['sekunden', 'vollbild'].forEach(k => { if (k in v) u[k] = !!v[k]; }); }
  if (n.begruessung) { if ('an' in n.begruessung) K.begruessung.an = !!n.begruessung.an; if ('klang' in n.begruessung) K.begruessung.klang = eins(n.begruessung.klang, ['aus', 'leise', 'normal', 'laut'], K.begruessung.klang); }
  if (n.leiste) { if ('zeit' in n.leiste) K.leiste.zeit = zahl(n.leiste.zeit, 5, 600, K.leiste.zeit); if ('apps' in n.leiste) K.leiste.apps = L(n.leiste.apps, 40).map(x => S(x, 120)); }
  if (n.sender) { if ('verschluesselte' in n.sender) K.sender.verschluesselte = !!n.sender.verschluesselte; if ('liste' in n.sender) K.sender.liste = S(n.sender.liste, 40); if ('letzter' in n.sender) K.sender.letzter = S(n.sender.letzter, 80); }
  if (n.speicher) ['auto', 'putzen', 'zu'].forEach(k => { if (k in n.speicher) K.speicher[k] = !!n.speicher[k]; });
  if (n.eigene) K.eigene = L(n.eigene, 200).map(e => ({ id: /^e[0-9a-z]{1,16}$/.test(e.id) ? e.id : 'e' + crypto.randomBytes(5).toString('hex'), name: S(e.name, 60), art: eins(e.art, ['stream', 'youtube', 'app'], 'stream'), wert: S(e.wert, 1500) })).filter(e => e.name && pruefQuelle(e.art, e.wert));
  if (n.belegt) { const o = {}; Object.keys(n.belegt).slice(0, 500).forEach(k => { const b = n.belegt[k] || {}, a = eins(b.art, ['stream', 'youtube', 'app'], ''); if (a && pruefQuelle(a, S(b.wert, 1500))) o[S(k, 80)] = { art: a, wert: S(b.wert, 1500) }; }); K.belegt = o; }
  if (n.versteckt) K.versteckt = L(n.versteckt, 3000).map(x => S(x, 80));
  if (n.listen) { const ids = {}; K.listen = L(n.listen, 20).map((l, i) => { let id = /^[a-z0-9]{1,16}$/.test(l.id) ? l.id : 'l' + crypto.randomBytes(4).toString('hex'); if (ids[id]) id = 'l' + crypto.randomBytes(4).toString('hex'); ids[id] = 1; const da = {}; return { id: id, name: S(l.name, 40) || 'Liste ' + (i + 1), sender: L(l.sender, 1500).map(x => S(x, 80)).filter(x => x && !da[x] && (da[x] = 1)) }; }); if (!K.listen.some(l => l.id === 'fav')) K.listen.unshift({ id: 'fav', name: 'Favoriten', sender: [] }); }
}
function pruefQuelle(a, w) { if (a === 'app') return /^[\w.-]{2,120}$/.test(w); if (a === 'youtube') return /^https:\/\/([\w-]+\.)?(youtube\.com|youtu\.be)\/\S+$/.test(w); return /^https?:\/\/[^\s"'<>]+$/.test(w); }

// ---------- Sender ----------
let sender = [], logos = {}, senderZeit = 0, senderLauf = null;
function klein(l) {
  logos = {}; return l.filter(c => !c.Invisible && !c.skipped && (c.TV || c.Radio) && /[^\s.?]/.test(c.channelName || '')).map(c => { if (c.imgUrl && c.imgUrl.indexOf('/mnt/lg/') === 0) logos[c.channelId] = c.imgUrl; return { id: c.channelId, n: Number(c.channelNumber) || 0, name: S(c.channelName, 60).trim() || '?', sat: /TURK/i.test(c.satelliteName) ? 'T' : /ASTRA/i.test(c.satelliteName) ? 'A' : S(c.satelliteName, 12), radio: c.Radio ? 1 : 0, hd: c.HDTV ? 1 : 0, zu: c.scrambled ? 1 : 0, logo: logos[c.channelId] ? 1 : 0, f: c.favoriteGroup && c.favoriteGroup.length ? c.favoriteIdxA : 0 }; });
}
function ladeSender(neu) {
  if (!neu && sender.length && Date.now() - senderZeit < 6 * 3600e3) return Promise.resolve(sender);
  if (senderLauf) return senderLauf;
  return senderLauf = luna('com.webos.service.apiadapter/tv/getChannelList', {}, 12000).then(r => {
    senderLauf = null; if (!r || !Array.isArray(r.channelList) || !r.channelList.length) { log('Senderliste leer:', S(r && r.errorText)); return sender; }
    const k = klein(r.channelList); senderZeit = Date.now(); const anders = JSON.stringify(k) !== JSON.stringify(sender); sender = k; if (anders) { schreib(path.join(DATEN, 'sender.json'), { s: sender, l: logos }); stand++; }
    if (!K.listen.length) { K.listen = [{ id: 'fav', name: 'Favoriten', sender: lgFavoriten() }]; if (!K.sender.letzter) K.sender.letzter = K.listen[0].sender[0] || (sender[0] && sender[0].id) || ''; speichere(); log('LG-Favoriten übernommen:', K.listen[0].sender.length); }
    return sender;
  });
}
const lgFavoriten = () => sender.filter(c => c.f).sort((a, b) => a.f - b.f).map(c => c.id);
const programme = {};
function programm(id) {
  const p = programme[id], j = Date.now(); if (p && (p.bis > j || p.geholt > j - 60000)) return Promise.resolve(p);
  return luna('com.webos.service.apiadapter/tv/getChannelCurrentProgramInfo', { channelId: id }, 4000).then(r => { const z = s => { const a = String(s || '').split(',').map(Number); return a.length > 4 ? new Date(a[0], a[1] - 1, a[2], a[3], a[4]).getTime() : 0; }; const o = r.returnValue && r.programName ? { name: S(r.programName, 120), text: S(r.description, 400), von: z(r.localStartTime), bis: z(r.localEndTime), geholt: j } : { name: '', bis: 0, geholt: j }; programme[id] = o; const k = Object.keys(programme); if (k.length > 300) delete programme[k[0]]; return o; });
}

// ---------- Apps ----------
let apps = [], icons = {}, appZeit = 0;
const WEG = [APP, 'de.lagzero.lghub.test'];
function ladeApps(neu) {
  if (!neu && apps.length && Date.now() - appZeit < 20000) return Promise.resolve(apps);
  return Promise.all([luna('com.webos.applicationManager/listLaunchPoints', {}, 9000), luna('com.webos.applicationManager/listApps', {}, 9000)]).then(r => {
    const info = {}; ((r[1] && r[1].apps) || []).forEach(a => info[a.id] = a); const da = {}, l = [];
    ((r[0] && r[0].launchPoints) || []).forEach(a => {
      if (WEG.indexOf(a.id) >= 0 || da[a.id]) return; da[a.id] = 1; const i = info[a.id] || {}, d = i.folderPath || '';
      const wege = [i.extraLargeIcon, i.mediumLargeIcon, a.largeIcon, i.largeIcon, a.icon, i.icon].filter(Boolean).map(p => p[0] === '/' ? p : path.join(d, p)); let w = '';
      if (TEST) { const t = path.join(TEST, 'icons', a.id + '.png'); if (fs.existsSync(t)) w = t; } else w = wege.find(p => { try { return fs.statSync(p).isFile(); } catch (e) { return false; } }) || '';
      icons[a.id] = w; l.push({ id: a.id, name: S(a.title, 60) || a.id, farbe: /^#[0-9a-f]{6}$/i.test(a.iconColor) ? a.iconColor : '', icon: w ? 1 : 0, version: S(i.version, 30), system: a.systemApp ? 1 : 0 });
    });
    if (l.length) { l.sort((a, b) => a.name.localeCompare(b.name, 'de', { sensitivity: 'base' })); const anders = JSON.stringify(l) !== JSON.stringify(apps); apps = l; appZeit = Date.now(); if (anders) stand++; }
    return apps;
  });
}
function eingaenge() { return luna('com.webos.service.eim/getAllInputStatus', {}, 5000).then(r => ((r && r.devices) || []).map(d => ({ id: S(d.appId, 80), name: S(d.label, 40), an: d.hdmiPlugIn || d.activate ? 1 : 0 })).filter(d => /^com\.webos\.app\.(hdmi|externalinput)/.test(d.id))); }
function starte(id, params) { const p = { id: id }; if (params) p.params = params; return luna('com.webos.applicationManager/launch', p, 8000).then(r => ({ ok: !!r.returnValue, fehler: r.returnValue ? '' : S(r.errorText, 200) })); }

// ---------- App-Updates ----------
let update = { laeuft: false, schritte: [] };
const offen = () => (TEST ? [{ id: 'amazon' }] : lies(UPDATES, []) || []).map(u => u.id).filter(Boolean);
/** Früher haben zwei Blocker die LG-Server für App-Updates gesperrt. Hier steht, ob das gerade wieder so ist. */
function gesperrt() { try { return /^\s*(0\.0\.0\.0|127\.0\.0\.1|::1?)\s.*lgtvsdp\.com/m.test(fs.readFileSync('/etc/hosts', 'utf8')); } catch (e) { return false; } }
function aktualisiere(id) {
  return new Promise(ok => {
    if (TEST) return setTimeout(() => ok(true), 1500);
    const c = cp.spawn('luna-send', ['-i', 'luna://com.webos.appInstallService/install', JSON.stringify({ id: id, subscribe: true })], { stdio: ['ignore', 'pipe', 'ignore'] }); let rest = '', aus = false;
    const ende = g => { if (aus) return; aus = true; clearTimeout(uhr); c.kill(); ok(g); }, uhr = setTimeout(() => ende(false), 8 * 60000);
    c.stdout.on('data', b => { rest += b; const z = rest.split('\n'); rest = z.pop(); z.forEach(s => { let j; try { j = JSON.parse(s); } catch (e) { return; } const d = j.details || {}, st = String(d.state || ''); const q = update.schritte.find(x => x.id === id); if (q && d.progress !== undefined) q.prozent = Number(d.progress) || 0; if (st === 'installed') ende(true); else if (/failed|error|cancel/i.test(st) || j.returnValue === false || d.errorCode) ende(false); }); });
    c.on('close', () => ende(false)); c.on('error', () => ende(false));
  });
}
function alleUpdates() {
  if (update.laeuft) return; const l = offen(); update = { laeuft: true, schritte: l.map(id => ({ id: id, name: (apps.find(a => a.id === id) || {}).name || id, prozent: 0, fertig: 0 })) };
  (function weiter(i) { if (i >= l.length) { update.laeuft = false; return ladeApps(true); } aktualisiere(l[i]).then(g => { update.schritte[i].fertig = g ? 1 : -1; log('Update', l[i], g ? 'fertig' : 'nicht geklappt'); weiter(i + 1); }); })(0);
}

// ---------- Arbeitsspeicher ----------
/** Schließt normale Apps im Hintergrund. Teile von LG (com.webos, com.palm, com.lge), Homebrew und die App im Vordergrund bleiben. */
function aufraeumen(aus) {
  if (TEST) return Promise.resolve(['Test-App']);
  return luna('com.webos.applicationManager/running', {}, 4000).then(r => { const l = ((r && r.running) || []).map(a => String(a.id || '')).filter(id => id && id !== APP && (aus || id !== vorne) && !/^(com\.(webos|palm|lge)\.|org\.webosbrew\.)/.test(id)); return l.reduce((p, id) => p.then(z => aus && !aus() ? z : luna('com.webos.applicationManager/closeByAppId', { id: id }, 4000).then(a => a.returnValue ? z.concat((apps.find(x => x.id === id) || {}).name || id) : z)), Promise.resolve([])); }).then(z => { if (z.length) log('Speicher frei gemacht:', z.join(', ')); return z; });
}
/** Knapp heißt: unter 260 MB verfügbar oder die Auslagerung ist zu zwei Dritteln voll. */
function knapp() { try { const m = {}; fs.readFileSync('/proc/meminfo', 'utf8').replace(/^(\w+):\s+(\d+)/gm, (a, k, v) => { m[k] = Number(v) / 1024; }); return m.MemAvailable < 260 || m.SwapFree < m.SwapTotal / 3; } catch (e) { return false; } }
let raumU = 0; function raumWache() { clearTimeout(raumU); if (K.speicher.auto && vorne === APP) raumU = setTimeout(() => { if (K.speicher.auto && vorne === APP && knapp()) aufraeumen(); }, 20000); }

/** Beim Verlassen einer App (zurück zum LG Hub oder zum LG-Startbildschirm) wird sie beendet. LG-Apps, Homebrew, Eingänge und Live-TV bleiben. */
const TASTENCODE = path.join(DATEN, 'tastencodes.json'), TASTENSTANDARD = { netflix: 1037, movies: 1083, prime: 1038, rot: 398, gruen: 399, gelb: 400, blau: 401, guide: 362, play: 207, pause: 119 };
const GESCHUETZT = /^(com\.(webos|palm|lge)\.|org\.webosbrew\.)/; let zuU = 0;
function verlassen(alt, neu) {
  clearTimeout(zuU); if (TEST || !K.speicher.zu || !alt || alt === APP || alt === neu || GESCHUETZT.test(alt)) return;
  if (neu !== APP && !/^com\.webos\.app\.(home|fullhome)$/.test(neu)) return;
  zuU = setTimeout(() => { if (vorne !== neu) return; luna('com.webos.applicationManager/closeByAppId', { id: alt }, 4000).then(a => { if (a && a.returnValue) log('App beim Verlassen geschlossen:', (apps.find(x => x.id === alt) || {}).name || alt); }); }, 1500);
}

// ---------- Home-Taste ----------
/** Home-Taste über LG Input Hook. Alle anderen Belegungen bleiben unangetastet, vorher wird gesichert. */
function homeTaste(an) {
  if (TEST) return !!an; const da = fs.existsSync(TASTEN), t = da ? lies(TASTEN, null) : {}; if (t === null) { log('Tastenbelegung unlesbar, nichts geändert'); return false; }
  const jetzt = !!(t[HOME_TASTE] && t[HOME_TASTE].id === APP); if (jetzt === !!an) return jetzt;
  if (da) { const s = path.join(DATEN, 'tasten-vorher.json'); if (!fs.existsSync(s)) fs.copyFileSync(TASTEN, s); }
  if (an) { if (t[HOME_TASTE]) schreib(path.join(DATEN, 'home-vorher.json'), t[HOME_TASTE]); t[HOME_TASTE] = { action: 'launch', id: APP }; }
  else { const v = lies(path.join(DATEN, 'home-vorher.json'), null); if (v) t[HOME_TASTE] = v; else delete t[HOME_TASTE]; }
  try { fs.mkdirSync(path.dirname(TASTEN)); } catch (e) {} fs.writeFileSync(TASTEN, JSON.stringify(t)); log('Home-Taste', an ? 'auf LG Hub' : 'wieder wie vorher'); return !!an;
}
const hookDa = () => TEST ? true : fs.existsSync('/media/developer/apps/usr/palm/services/org.webosbrew.inputhook.service');
function homeApp(an) { return luna('com.webos.settingsservice/setSystemSettings', { category: 'general', settings: { defaultApps: { home: an ? APP : HOME_LG } } }, 5000); }

// ---------- Lautstärke ----------
/** Merkt sich die Lautstärke, mit der ausgeschaltet wurde. Nach einem Neustart meldet webOS manchmal 100, das wird sofort zurückgestellt. Nur für die eigenen Lautsprecher. */
const TON = path.join(DATEN, 'ton.json'); let ton = { gut: -1, platte: -1, start: 0, u: 0 }, gehtAus = false;
const tonLies = () => luna('com.webos.service.audio/master/getVolume', {}, 3000).then(r => r && r.volumeStatus);
const tonGilt = s => !!s && s.soundOutput === 'tv_speaker' && typeof s.volume === 'number';
const tonStelle = () => luna('com.webos.audio/setVolume', { volume: ton.gut }, 3000);
function tonSichern() { clearTimeout(ton.u); if (ton.gut < 0 || ton.gut === ton.platte) return; try { schreib(TON, { v: ton.gut }); ton.platte = ton.gut; } catch (e) { log('ton.json:', e.message); } }
function tonNeu(s) {
  if (!tonGilt(s) || gehtAus || (zustand && zustand !== 'Active')) return Promise.resolve(); const v = s.volume; if (v === ton.gut) return Promise.resolve();
  if (Date.now() < ton.start && ton.gut >= 0 && Math.abs(v - ton.gut) > 8) { log('Lautstärke nach dem Einschalten', v, '->', ton.gut); return tonStelle(); }   // ein Sprung, kein Tastendruck
  ton.gut = v; clearTimeout(ton.u); ton.u = setTimeout(tonSichern, 1500); return Promise.resolve();
}
function tonStart(ms) { if (ton.gut < 0) return; ton.start = Date.now() + ms; (function schau() { if (Date.now() < ton.start) tonLies().then(tonNeu).then(() => setTimeout(schau, 2000)); })(); }
/** Vor dem Klang der Begrüßung: erst muss die Lautstärke stimmen. */
function klangAn() { if (K.begruessung.klang === 'aus') return Promise.resolve({ spielen: false }); return tonLies().then(tonNeu).then(() => ({ spielen: true })); }

// ---------- Aufräumen beim Ausschalten ----------
/** Schließt alle normalen Apps und leert den Zwischenspeicher. Cookies, Anmeldungen und gespeicherte Daten der Apps bleiben. Geht der Fernseher dabei wieder an, hört es sofort auf. */
let geputzt = false; const WERBUNG = '/mnt/lg/cmn_data/admanager/cache';
function feierabend() {
  tonSichern(); if (geputzt || TEST) return; geputzt = true; if (!K.speicher.putzen) return; const aus = () => gehtAus || zustand !== 'Active', t0 = Date.now();
  aufraeumen(aus).then(() => aus() && luna('com.palm.webappmanager/clearBrowsingData', { types: ['cache'] }, 6000)).then(r => { if (!aus()) return log('Aufräumen abgebrochen, der Fernseher ist wieder an'); let n = 0; try { fs.readdirSync(WERBUNG).forEach(f => { const p = path.join(WERBUNG, f); if (fs.lstatSync(p).isFile()) { fs.unlinkSync(p); n++; } }); } catch (e) {} log('Aufgeräumt beim Ausschalten: Zwischenspeicher', r && r.returnValue ? 'leer' : 'nicht geleert', '· Werbebilder', n, '·', Date.now() - t0, 'ms'); });
}

// ---------- Netz ----------
let TOKEN = '';
function token() { const p = path.join(DATEN, 'schluessel'); try { TOKEN = fs.readFileSync(p, 'utf8').trim(); } catch (e) {} if (!/^[0-9a-f]{24}$/.test(TOKEN)) { TOKEN = crypto.randomBytes(12).toString('hex'); fs.writeFileSync(p, TOKEN, { mode: 0o600 }); } if (!TEST) try { fs.writeFileSync(path.join(APPDIR, 'schluessel.js'), 'window.HUB_SCHLUESSEL="' + TOKEN + '";'); } catch (e) { log('schluessel.js:', e.message); } }
function adresse() { const n = os.networkInterfaces(); let r = ''; ['eth0', 'wlan0'].concat(Object.keys(n)).forEach(k => (n[k] || []).forEach(a => { if (!r && a.family === 'IPv4' && !a.internal) r = a.address; })); return r || '127.0.0.1'; }
const gleich = (a, b) => { const x = Buffer.from(String(a)), y = Buffer.from(String(b)); return x.length === y.length && crypto.timingSafeEqual(x, y); };
let fehlversuche = 0, sperre = 0, zeig = { n: 0 };

// ---------- Fernbedienung am Handy ----------
const FERN = { ein: 116, hoch: 103, runter: 108, links: 105, rechts: 106, ok: 28, zurueck: 412, lauter: 115, leiser: 114, stumm: 113, rot: 398, gruen: 399, gelb: 400, blau: 401, info: 358, punkte: 358, kplus: 402, kminus: 403, play: 207, pause: 119, zahn: 139, liste: 395, guide: 362, netflix: 1037, prime: 1038, movies: 1083, z1: 2, z2: 3, z3: 4, z4: 5, z5: 6, z6: 7, z7: 8, z8: 9, z9: 10, z0: 11 };
let fernFd = -1, fernReihe = Promise.resolve(), fernName = '';
function fernTipp(code) {   // schreibt einen Tastendruck in das Eingabegeraet der LG-Fernbedienung
  const S = process.arch === 'arm' ? 16 : 24, ev = (t, c, v) => { const b = Buffer.alloc(S), d = Date.now(); b.writeUInt32LE(Math.floor(d / 1000), 0); b.writeUInt32LE(d % 1000 * 1000, S === 16 ? 4 : 8); b.writeUInt16LE(t, S - 8); b.writeUInt16LE(c, S - 6); b.writeInt32LE(v, S - 4); return b; };
  const schick = v => { if (fernFd < 0) fernFd = fs.openSync('/dev/input/event1', 'w'); try { fs.writeSync(fernFd, ev(1, code, v)); fs.writeSync(fernFd, ev(0, 0, 0)); } catch (e) { try { fs.closeSync(fernFd); } catch (x) {} fernFd = -1; throw e; } };
  const lauf = fernReihe.then(() => { if (!TEST) schick(1); return warte(45); }).then(() => { if (!TEST) schick(0); return warte(12); }); fernReihe = lauf.catch(() => {}); return lauf;
}
function fernInfo() {
  const n = os.networkInterfaces(), macs = []; Object.keys(n).forEach(k => n[k].forEach(a => { if (!a.internal && a.mac && a.mac !== '00:00:00:00:00:00' && macs.indexOf(a.mac) < 0) macs.push(a.mac); }));
  const da = ['youtube.leanback.v4', 'org.xbmc.kodi', 'netflix', 'amazon', 'com.disney.disneyplus-prod', 'joyn'].map(id => apps.find(a => a.id === id)).filter(Boolean).slice(0, 4).map(a => ({ id: a.id, name: a.name }));
  return (fernName ? Promise.resolve() : luna('com.webos.service.tv.systemproperty/getSystemInfo', { keys: ['modelName'] }, 4000).then(r => { if (r && r.modelName) fernName = 'LG ' + S(r.modelName, 40); })).then(() => ({ ok: true, version: VERSION, an: !zustand || (zustand === 'Active' && !gehtAus), name: fernName || 'LG-Fernseher', macs: macs, apps: da }));
}
function fernTaste(t) {
  const fertig = p => p.then(r => r && r.ok === false ? { ok: false, fehler: r.fehler || 'Das hat nicht geklappt.' } : { ok: true }), belegt = lies(TASTEN, {}) || {};
  if (t.slice(0, 4) === 'app:') return fertig(Promise.resolve(API.start({}, { id: t.slice(4) })));
  if (t === 'home') return fertig(starte((belegt['773'] && belegt['773'].id) || 'com.webos.app.home'));
  if (t === 'quelle') return luna('com.webos.surfacemanager/showInputPicker', {}, 4000).then(() => ({ ok: true }));
  if (!Object.prototype.hasOwnProperty.call(FERN, t)) return { ok: false, fehler: 'Diese Taste kennt der Fernseher nicht.' };
  const b = belegt[FERN[t]]; if (b && b.action === 'launch' && b.id) return fertig(starte(b.id));   // eigene Belegung gilt auch am Handy
  if (t === 'netflix' || t === 'prime') return fertig(Promise.resolve(API.start({}, { id: t === 'prime' ? 'amazon' : 'netflix' })));
  return fernTipp(FERN[t]).then(() => ({ ok: true }));
}
// Kopplung: Der Fernseher zeigt einen Code. Nur wer davor sitzt, bekommt den Schluessel. 2 Minuten gueltig, 5 Versuche.
let kopp = null, koppZeit = 0;
function koppeln(b) {
  const jetzt = Date.now();
  if (b.code === undefined) {
    if (jetzt - koppZeit < 4000) return { ok: false, fehler: 'Bitte ein paar Sekunden warten und noch einmal versuchen.' };
    koppZeit = jetzt; const c = kopp = { code: String(1000 + crypto.randomBytes(4).readUInt32LE(0) % 9000), bis: jetzt + 120000, rest: 5 };
    const zeig = () => luna('com.webos.notification/createToast', { sourceId: APP, message: 'LG Fernbedienung: Code ' + c.code + ' am Handy eingeben' }, 4000);
    [8000, 16000, 24000].forEach(ms => setTimeout(() => { if (kopp === c) zeig(); }, ms));
    return zeig().then(r => r && r.returnValue ? { ok: true } : { ok: false, fehler: 'Der Fernseher kann den Code gerade nicht zeigen. Ist er an?' });
  }
  if (!kopp || kopp.bis < jetzt) { kopp = null; return { ok: false, fehler: 'Der Code ist abgelaufen. Bitte einen neuen zeigen lassen.' }; }
  if (!gleich(S(b.code, 10), kopp.code)) { if (--kopp.rest < 1) kopp = null; return { ok: false, fehler: kopp ? 'Der Code stimmt nicht.' : 'Zu oft falsch. Bitte einen neuen Code zeigen lassen.' }; }
  kopp = null; log('Handy gekoppelt'); return fernInfo().then(i => Object.assign(i, { schluessel: TOKEN }));
}
const API = {
  fern: () => fernInfo(),
  taste: (q, b) => fernTaste(S(b.t, 130)),
  daten: () => Promise.all([ladeSender(), ladeApps()]).then(() => ({ stand: stand, version: VERSION, konf: oeffentlich(), sender: sender, apps: apps, adresse: adresse(), port: PORT, hook: hookDa() })),
  stand: q => new Promise(ok => { const fertig = () => ok({ stand: stand, vorne: vorne === APP || !vorne, zeiger: zeig }); if (Number(q.s) !== stand || (q.z !== undefined && Number(q.z) !== zeig.n) || (q.v !== undefined && (q.v === '1') !== (vorne === APP || !vorne))) return fertig(); let u; const f = () => { clearTimeout(u); fertig(); }; warter.push(f); u = setTimeout(() => { const i = warter.indexOf(f); if (i >= 0) warter.splice(i, 1); fertig(); }, 25000); }),
  speichern: (q, b) => { uebernimm(b); speichere(); return { ok: true, stand: stand, konf: oeffentlich() }; },
  merken: (q, b) => { uebernimm({ sender: b.sender || {} }); clearTimeout(API.t); API.t = setTimeout(() => schreib(CONF, K), 4000); return { ok: true }; },
  programm: q => programm(S(q.id, 80)),
  programme: (q, b) => { const l = L(b.ids, 12).map(x => S(x, 80)), o = {}; return l.reduce((p, id) => p.then(() => programm(id)).then(r => { o[id] = r; }), Promise.resolve()).then(() => o); },
  apps: () => ladeApps(true).then(a => ({ apps: a })),
  eingaenge: () => eingaenge().then(l => ({ liste: l })),
  start: (q, b) => { const id = S(b.id, 120); const erlaubt = apps.some(a => a.id === id) || /^com\.webos\.app\.(hdmi[1-4]|externalinput\.[\w]+|livetv|home|discovery)$/.test(id) || id === 'com.palm.app.settings' || id === 'org.webosbrew.hbchannel'; if (!erlaubt) return { ok: false, fehler: 'Diese App ist nicht installiert.' }; let p; if (b.youtube && pruefQuelle('youtube', S(b.youtube, 1500))) p = { contentTarget: S(b.youtube, 1500) }; if (id === 'com.webos.app.discovery' && /^[\w.-]{2,80}$/.test(b.laden || '')) p = { query: 'category/GAME_APPS/' + b.laden }; return starte(id, p); },
  senderneu: () => ladeSender(true).then(() => ({ ok: true, anzahl: sender.length })),
  lgfavoriten: () => ladeSender(true).then(() => ({ sender: lgFavoriten() })),
  updates: () => ({ offen: offen().map(id => ({ id: id, name: (apps.find(a => a.id === id) || {}).name || id })), laeuft: update.laeuft, schritte: update.schritte, gesperrt: gesperrt() }),
  updatesstart: () => { alleUpdates(); return { ok: true }; },
  pin: (q, b) => { if (!K.pin.an || !K.pin.hash) return { ok: true }; if (Date.now() < sperre) return { ok: false, warten: Math.ceil((sperre - Date.now()) / 1000) }; const g = gleich(pinHash(S(b.pin, 8), K.pin.salz), K.pin.hash); if (g) fehlversuche = 0; else if (++fehlversuche >= 5) { fehlversuche = 0; sperre = Date.now() + 60000; } return { ok: g }; },
  pinsetzen: (q, b) => { if (b.an === false) { K.pin = { an: false, salz: '', hash: '' }; } else { if (!/^\d{4}$/.test(b.pin)) return { ok: false, fehler: 'Die PIN hat vier Ziffern.' }; const s = crypto.randomBytes(8).toString('hex'); K.pin = { an: true, salz: s, hash: pinHash(b.pin, s) }; } speichere(); return { ok: true, konf: oeffentlich() }; },
  hometaste: (q, b) => { if (b.an && !hookDa()) return { ok: false, fehler: 'Dafür fehlt „LG Input Hook“ aus dem Homebrew Channel.' }; const an = homeTaste(!!b.an); K.homeTaste = an; speichere(); return { ok: an === !!b.an, konf: oeffentlich() }; },
  tastenlies: () => ({ ok: true, codes: Object.assign({}, TASTENSTANDARD, lies(TASTENCODE, {}) || {}), belegt: lies(TASTEN, {}) || {} }),
  tastesetzen: (q, b) => {
    const code = parseInt(b.code, 10), ziel = String(b.ziel || '');
    if (!(code > 0)) return { ok: false, fehler: 'Diese Taste ist noch nicht angelernt.' };
    if (code === 773) return { ok: false, fehler: 'Die Home-Taste stellst du unter "Home-Taste und Autostart" ein.' };
    if (ziel && !/^[A-Za-z0-9._-]{2,120}$/.test(ziel)) return { ok: false, fehler: 'Unbekanntes Ziel.' };
    if (TEST) return { ok: true, belegt: {} };
    const da = fs.existsSync(TASTEN), t = da ? lies(TASTEN, null) : {};
    if (t === null) return { ok: false, fehler: 'Die Tastenbelegung ist unlesbar, ich habe nichts ge\u00e4ndert.' };
    if (da) { const s = path.join(DATEN, 'tasten-vor-studio.json'); if (!fs.existsSync(s)) fs.copyFileSync(TASTEN, s); }
    if (ziel) t[code] = { action: 'launch', id: ziel }; else delete t[code];
    try { fs.mkdirSync(path.dirname(TASTEN)); } catch (e) {}
    fs.writeFileSync(TASTEN, JSON.stringify(t)); log('Taste', code, ziel ? 'auf ' + ziel : 'frei');
    return { ok: true, belegt: t };
  },
  tastenzurueck: () => {
    const alt = lies(path.join(DATEN, 'tasten-vor-studio.json'), null), t = lies(TASTEN, {}) || {};
    if (!alt) return { ok: false, fehler: 'Hier wurde noch nichts ge\u00e4ndert, es gibt nichts zur\u00fcckzusetzen.' };
    if (t['773']) alt['773'] = t['773']; else delete alt['773'];
    if (!TEST) fs.writeFileSync(TASTEN, JSON.stringify(alt)); log('Tastenbelegung zur\u00fcckgesetzt'); return { ok: true, belegt: alt };
  },
  tastelernen: (q, b) => new Promise(ende => {
    const js = "const fs=require('fs'),S=process.arch==='arm'?16:24;['event1','event3','event4','event5','event6','event7'].forEach(d=>{try{const fd=fs.openSync('/dev/input/'+d,'r'),b=Buffer.alloc(S*16),rd=()=>fs.read(fd,b,0,b.length,null,(e,n)=>{if(e||!n)return;for(let o=0;o+S<=n;o+=S){const ty=b.readUInt16LE(o+S-8),co=b.readUInt16LE(o+S-6),v=b.readInt32LE(o+S-4);if(ty===1&&v===1&&(co<272||co>274)){console.log(co);process.exit(0)}}rd()});rd()}catch(e){}});setTimeout(()=>process.exit(1),11000)";
    cp.execFile(process.execPath, ['-e', js], { env: Object.assign({}, process.env, { UV_THREADPOOL_SIZE: '16' }), timeout: 14000 }, (e, out) => {
      const c = parseInt(String(out).trim(), 10);
      if (!(c > 0)) return ende({ ok: false, fehler: 'Es kam keine Taste an. Bitte noch einmal und dann sofort die Taste dr\u00fccken. Tasten, die schon belegt sind, kann ich nicht anlernen.' });
      if (/^[a-z0-9]{2,20}$/.test(String(b.id || ''))) { const m = lies(TASTENCODE, {}) || {}; m[b.id] = c; schreib(TASTENCODE, m); }
      ende({ ok: true, code: c });
    });
  }),
  starttonlies: () => luna('com.webos.service.settings/getSystemSettings', { category: 'sound', keys: ['startupSound'] }, 4000).then(r => ({ ok: !!(r && r.returnValue), an: !(r && r.settings && r.settings.startupSound === 'off') })),
  startton: (q, b) => luna('com.webos.service.settings/setSystemSettings', { category: 'sound', settings: { startupSound: b.an ? 'on' : 'off' } }, 4000).then(r => { const ok = !!(r && r.returnValue); if (ok) log('Startmelodie des Fernsehers', b.an ? 'an' : 'aus'); return ok ? { ok: true } : { ok: false, fehler: 'Der Fernseher hat die Einstellung nicht angenommen.' }; }),
  autostart: (q, b) => { K.autostart = !!b.an; speichere(); return { ok: true, konf: oeffentlich() }; },
  klang: (q, b) => b.an ? klangAn() : { spielen: false },
  aufraeumen: () => aufraeumen().then(l => ({ ok: true, zu: l.join(', ') })),
  // Zeiger vom PC: nur innerhalb des LG Hub
  zeiger: (q, b) => { if (vorne && vorne !== APP) return { ok: false, fehler: 'Der Zeiger vom PC geht nur im LG Hub. In anderen Apps nimm die Pfeiltasten.' }; zeig = { n: zeig.n + 1, x: zahl(b.x, 0, 1919, 0), y: zahl(b.y, 0, 1079, 0), k: b.k ? 1 : 0 }; wecke(); return { ok: true }; },
  neustart: () => { setTimeout(() => luna('com.webos.service.sleep/shutdown/machineReboot', { reason: 'remoteKey' }), 800); return { ok: true }; }
};
const TYP = { '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.webp': 'image/webp', '.svg': 'image/svg+xml', '.gif': 'image/gif', '.js': 'application/javascript; charset=utf-8' };
function antwort(r, code, typ, b, h) { const k = Object.assign({ 'Content-Type': typ, 'Content-Length': Buffer.byteLength(b), 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'no-referrer' }, h || {}); r.writeHead(code, k); r.end(b); }
const json = (r, o, c) => antwort(r, c || 200, 'application/json; charset=utf-8', JSON.stringify(o));
function datei(r, p) { fs.readFile(p, (e, b) => { if (e) return antwort(r, 404, 'text/plain', ''); let t = TYP[path.extname(p).toLowerCase()] || 'image/png'; if (b[0] === 0xff && b[1] === 0xd8) t = 'image/jpeg'; antwort(r, 200, t, b, { 'Cache-Control': 'max-age=86400' }); }); }

const server = http.createServer((q, r) => {
  const u = url.parse(q.url, true), teil = u.pathname.split('/').filter(Boolean), herkunft = q.headers.origin || '';
  // Nur die eigene App (file://) darf von einer anderen Herkunft aus lesen. Ohne Schlüssel gibt es ohnehin nichts.
  if (herkunft === 'file://' || herkunft === 'null') { r.setHeader('Access-Control-Allow-Origin', herkunft); r.setHeader('Access-Control-Allow-Headers', 'X-Schluessel, Content-Type'); r.setHeader('Access-Control-Max-Age', '86400'); }
  if (q.method === 'OPTIONS') { r.writeHead(204); return r.end(); }
  if (teil[0] === 'lebt') return json(r, { hub: VERSION });
  if (teil[0] === 'koppeln' && q.method === 'POST' && q.headers['x-koppeln'] === '1' && !herkunft) {   // nur die App, keine Webseite
    let t = ''; q.on('data', b => { t += b; if (t.length > 500) q.destroy(); });
    return q.on('end', () => { let b = {}; try { b = JSON.parse(t || '{}') || {}; } catch (e) {} Promise.resolve().then(() => koppeln(b)).then(o => json(r, o)).catch(e => { log('Fehler koppeln', e.stack); json(r, { ok: false, fehler: 'Das hat nicht geklappt.' }, 500); }); });
  }
  // Adressen: /h/<Schlüssel>/…
  const key = q.headers['x-schluessel'] || (teil[0] === 'h' ? teil[1] : ''); if (!key || !gleich(key, TOKEN)) return antwort(r, 403, 'text/html; charset=utf-8', '<!doctype html><meta charset="utf-8"><meta name="viewport" content="width=device-width"><body style="font:18px system-ui;background:#0b0d11;color:#eee;padding:30px">Dieser Link gilt nicht mehr. Bitte den QR-Code am Fernseher neu scannen.');
  const w = teil[0] === 'h' ? teil.slice(2) : teil;
  if (!w.length) { if (!/\/$/.test(u.pathname)) { r.writeHead(302, { Location: u.pathname + '/' }); return r.end(); } return fs.readFile(path.join(HIER, 'handy.html'), (e, b) => e ? antwort(r, 500, 'text/plain', 'Seite fehlt') : antwort(r, 200, 'text/html; charset=utf-8', b)); }
  if (w[0] === 'icon' && icons[u.query.id]) return datei(r, icons[u.query.id]);
  if (w[0] === 'logo' && logos[u.query.id]) return datei(r, TEST ? path.join(TEST, 'logos', u.query.id + '.png') : logos[u.query.id]);
  if (w[0] === 'marke') return datei(r, path.join(APPDIR, 'bilder', 'logo.png'));
  if (w[0] === 'api' && Object.prototype.hasOwnProperty.call(API, w[1]) && typeof API[w[1]] === 'function') {
    const t = []; let g = 0; q.on('data', b => { g += b.length; if (g > 2e6) { q.destroy(); return; } t.push(b); });
    return q.on('end', () => { let b = {}; if (g) { try { b = JSON.parse(Buffer.concat(t).toString('utf8')); } catch (e) { return json(r, { fehler: 'Unlesbar' }, 400); } } Promise.resolve().then(() => API[w[1]](u.query, b && typeof b === 'object' ? b : {})).then(o => json(r, o)).catch(e => { log('Fehler', w[1], e.stack); json(r, { fehler: 'Das hat nicht geklappt.' }, 500); }); });
  }
  antwort(r, 404, 'text/plain', '');
});
server.keepAliveTimeout = 5000;

// ---------- Einschalten ----------
let zustand = '';
function wache() {
  horch('com.webos.service.tvpower/power/getPowerState', { subscribe: true }, j => {
    const s = j.state || ''; if (!s) return; gehtAus = s === 'Active' && /Power Off|Suspend|Standby/i.test(j.processing || ''); if (s === zustand) { if (gehtAus) feierabend(); else if (s === 'Active') geputzt = false; return; } const vor = zustand; zustand = s; log('Zustand:', vor || '-', '->', s, j.processing ? '(' + j.processing + ')' : '');
    if (s === 'Active' && !gehtAus) geputzt = false; else feierabend(); if (s === 'Active' && vor) tonStart(15000);
    if (s === 'Active' && /Suspend|Active Standby|Power Off|Prepare/i.test(vor) && K.autostart) { senderZeit = 0; hochSicher(0); }
  });
}
function hoch(ms) { return warte(ms).then(() => starte(APP, { grund: 'einschalten' })).then(r => { log('Hub gestartet:', r.ok, r.fehler); return r; }); }
/** Direkt nach dem Aufwachen drängelt sich manchmal der letzte Eingang vor. Dann noch einmal. */
function hochSicher(n) { hoch(n ? 1200 : 250).then(() => warte(1600)).then(() => { if (vorne !== APP && n < 3) hochSicher(n + 1); }); }
function anfang(n) {   // nach dem Hochfahren kann der App-Verwalter noch beschäftigt sein
  if (!K.autostart || TEST || process.argv[2] !== 'boot') return; hoch(n ? 2500 : 300).then(r => { if (!r.ok && n < 12) anfang(n + 1); });
}

function testLuna(uri, p) {
  if (/getChannelList/.test(uri)) return lies(path.join(TEST, 'channels.json')); if (/listLaunchPoints/.test(uri)) return lies(path.join(TEST, 'launchpoints.json')); if (/listApps/.test(uri)) return lies(path.join(TEST, 'apps.json')); if (/getAllInputStatus/.test(uri)) return lies(path.join(TEST, 'inputs.json'));
  if (/CurrentProgramInfo/.test(uri)) { const d = new Date(), f = x => [x.getFullYear(), x.getMonth() + 1, x.getDate(), x.getHours(), x.getMinutes(), 0].join(','); return { returnValue: true, programName: 'Testsendung mit etwas längerem Namen', description: '', localStartTime: f(new Date(d - 20 * 60000)), localEndTime: f(new Date(+d + 25 * 60000)) }; }
  if (/getVolume/.test(uri)) return { returnValue: true, volume: 12 }; return { returnValue: true };
}

process.on('uncaughtException', e => log('Unerwartet:', e.stack)); process.on('unhandledRejection', e => log('Unerwartet:', e && e.stack));
ladeKonf();
if (process.argv[2] === 'zurueck') { homeTaste(false); K.homeTaste = false; schreib(CONF, K); log('Alles zurückgestellt'); process.exit(0); } else {
token(); { const a = lies(path.join(DATEN, 'sender.json'), null); if (a && a.s) { sender = a.s; logos = a.l || {}; } }
try { fs.unlinkSync(path.join(DATEN, 'laut.json')); } catch (e) {}   // Rest aus 1.1
ton.gut = ton.platte = zahl(lies(TON, {}).v, 0, 100, -1); if (process.argv[2] === 'boot') tonStart(45000);
server.on('error', e => { log('Netz:', e.message); process.exit(1); });
server.listen(PORT, () => {
  log('LG Hub Dienst', VERSION, 'auf Port', PORT);
  if (K.homeTaste && hookDa()) homeTaste(true);
  wache(); horch('com.webos.service.audio/master/getVolume', { subscribe: true }, j => tonNeu(j.volumeStatus)); horch('com.webos.applicationManager/getForegroundAppInfo', { subscribe: true }, j => { if (typeof j.appId !== 'string' || j.appId === vorne) return; const alt = vorne; vorne = j.appId; wecke(); raumWache(); verlassen(alt, vorne); }); anfang(0); (function versuch(n) { ladeSender(true).then(() => { if (!sender.length && n < 20) setTimeout(() => versuch(n + 1), 5000); }); })(0); ladeApps(true);
});
}
