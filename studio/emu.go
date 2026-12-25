// Emulator: dieselbe App wie auf dem Fernseher, nur am PC. Er läuft mit Demo-Daten oder mit den Sendern und Apps des eigenen Fernsehers.
// Gespeichert wird zuerst am PC. Ist „Live“ an, geht jede gespeicherte Änderung sofort an den Fernseher und bleibt dort.
package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"hash/fnv"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- Die App aus dem Paket ----------

var hubDateien = map[string][]byte{}

func packeAus() error {
	b := ipk
	if len(b) < 8 || string(b[:8]) != "!<arch>\n" {
		return errors.New("Paket unlesbar")
	}
	for p := 8; p+60 <= len(b); {
		name := strings.TrimRight(strings.TrimSpace(string(b[p:p+16])), "/")
		n, err := strconv.Atoi(strings.TrimSpace(string(b[p+48 : p+58])))
		if err != nil || p+60+n > len(b) {
			return errors.New("Paket unlesbar")
		}
		inhalt := b[p+60 : p+60+n]
		p += 60 + n + n%2
		if name != "data.tar.gz" {
			continue
		}
		g, err := gzip.NewReader(bytes.NewReader(inhalt))
		if err != nil {
			return err
		}
		t := tar.NewReader(g)
		for {
			h, err := t.Next()
			if err == io.EOF {
				return nil
			}
			if err != nil {
				return err
			}
			if _, rest, ok := strings.Cut(h.Name, "applications/de.lagzero.lghub/"); ok && h.Typeflag == tar.TypeReg {
				if hubDateien[rest], err = io.ReadAll(t); err != nil {
					return err
				}
			}
		}
	}
	return errors.New("Paket unvollständig")
}

// ---------- Einstellungen, gleiche Regeln wie im Dienst auf dem Fernseher ----------

type Quelle struct {
	Art  string `json:"art"`
	Wert string `json:"wert"`
}
type Liste struct {
	Id     string   `json:"id"`
	Name   string   `json:"name"`
	Sender []string `json:"sender"`
}
type Eigen struct {
	Id   string `json:"id"`
	Name string `json:"name"`
	Art  string `json:"art"`
	Wert string `json:"wert"`
}
type HubKonf struct {
	Version int    `json:"version"`
	Sprache string `json:"sprache"`
	Uhr     struct {
		Layout      string `json:"layout"`
		Datum       string `json:"datum"`
		Transparenz int    `json:"transparenz"`
		Groesse     int    `json:"groesse"`
		Sekunden    bool   `json:"sekunden"`
		Vollbild    bool   `json:"vollbild"`
	} `json:"uhr"`
	Begruessung struct {
		An    bool   `json:"an"`
		Klang string `json:"klang"`
	} `json:"begruessung"`
	Pin struct {
		An      bool `json:"an"`
		Gesetzt bool `json:"gesetzt"`
	} `json:"pin"`
	Leiste struct {
		Zeit int      `json:"zeit"`
		Apps []string `json:"apps"`
	} `json:"leiste"`
	Sender struct {
		Verschluesselte bool   `json:"verschluesselte"`
		Liste           string `json:"liste"`
		Letzter         string `json:"letzter"`
	} `json:"sender"`
	Speicher struct {
		Auto   bool `json:"auto"`
		Putzen bool `json:"putzen"`
	} `json:"speicher"`
	Listen       []Liste           `json:"listen"`
	Versteckt    []string          `json:"versteckt"`
	Eigene       []Eigen           `json:"eigene"`
	Belegt       map[string]Quelle `json:"belegt"`
	Autostart    bool              `json:"autostart"`
	HomeTaste    bool              `json:"homeTaste"`
	Eingerichtet bool              `json:"eingerichtet"`
}

func kopie(k HubKonf) (n HubKonf) { b, _ := json.Marshal(k); json.Unmarshal(b, &n); return }

func eins(v, sonst string, l ...string) string {
	for _, x := range l {
		if v == x {
			return v
		}
	}
	return sonst
}
func grenze(v, a, b int) int { return max(a, min(b, v)) }
func kurz(s string, n int) string {
	r := []rune(strings.Map(func(c rune) rune {
		if c < 32 {
			return ' '
		}
		return c
	}, s))
	if len(r) > n {
		r = r[:n]
	}
	return string(r)
}
func kennung(v string) string { b := make([]byte, 5); rand.Read(b); return v + hex.EncodeToString(b) }

var (
	musterApp = regexp.MustCompile(`^[\w.-]{2,120}$`)
	musterYt  = regexp.MustCompile(`^https://([\w-]+\.)?(youtube\.com|youtu\.be)/\S+$`)
	musterWeb = regexp.MustCompile(`^https?://[^\s"'<>]+$`)
	musterEig = regexp.MustCompile(`^e[0-9a-z]{1,16}$`)
	musterLi  = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
)

func gültig(q Quelle) bool {
	switch q.Art {
	case "app":
		return musterApp.MatchString(q.Wert)
	case "youtube":
		return musterYt.MatchString(q.Wert)
	case "stream":
		return musterWeb.MatchString(q.Wert)
	}
	return false
}

// Übernimmt nur bekannte Felder in gültigen Grenzen.
func übernimm(alt HubKonf, teil []byte) (HubKonf, error) {
	roh := map[string]json.RawMessage{}
	if err := json.Unmarshal(teil, &roh); err != nil {
		return alt, errors.New("Unlesbar")
	}
	for _, k := range []string{"version", "pin", "autostart", "homeTaste", "eingerichtet"} {
		delete(roh, k)
	}
	n := kopie(alt)
	// Listen werden ersetzt, nicht gemischt
	if _, ok := roh["listen"]; ok {
		n.Listen = nil
	}
	if _, ok := roh["eigene"]; ok {
		n.Eigene = nil
	}
	if _, ok := roh["belegt"]; ok {
		n.Belegt = nil
	}
	if _, ok := roh["versteckt"]; ok {
		n.Versteckt = nil
	}
	b, _ := json.Marshal(roh)
	if err := json.Unmarshal(b, &n); err != nil {
		return alt, errors.New("Unlesbar")
	}
	return ordentlich(n, alt), nil
}

func ordentlich(n, alt HubKonf) HubKonf {
	n.Sprache = eins(n.Sprache, alt.Sprache, "de", "tr")
	n.Uhr.Layout = eins(n.Uhr.Layout, alt.Uhr.Layout, "voll", "gestapelt", "mitte", "rechts", "analog", "aus")
	n.Uhr.Datum = eins(n.Uhr.Datum, alt.Uhr.Datum, "lang", "kw", "kurz", "zahlen", "aus")
	n.Uhr.Transparenz, n.Uhr.Groesse = grenze(n.Uhr.Transparenz, 0, 95), grenze(n.Uhr.Groesse, 40, 100)
	n.Begruessung.Klang = eins(n.Begruessung.Klang, alt.Begruessung.Klang, "aus", "leise", "normal", "laut")
	n.Leiste.Zeit = grenze(n.Leiste.Zeit, 5, 600)
	n.Sender.Liste, n.Sender.Letzter = kurz(n.Sender.Liste, 40), kurz(n.Sender.Letzter, 80)
	apps := []string{}
	for _, a := range n.Leiste.Apps {
		if len(apps) < 40 && a != "" {
			apps = append(apps, kurz(a, 120))
		}
	}
	n.Leiste.Apps = apps
	eigene := []Eigen{}
	for _, e := range n.Eigene {
		e.Name, e.Wert = kurz(e.Name, 60), kurz(e.Wert, 1500)
		if !musterEig.MatchString(e.Id) {
			e.Id = kennung("e")
		}
		if e.Name != "" && len(eigene) < 200 && gültig(Quelle{e.Art, e.Wert}) {
			eigene = append(eigene, e)
		}
	}
	n.Eigene = eigene
	belegt := map[string]Quelle{}
	for k, q := range n.Belegt {
		if len(belegt) < 500 && gültig(q) {
			belegt[kurz(k, 80)] = q
		}
	}
	n.Belegt = belegt
	versteckt := []string{}
	for _, v := range n.Versteckt {
		if len(versteckt) < 3000 {
			versteckt = append(versteckt, kurz(v, 80))
		}
	}
	n.Versteckt = versteckt
	listen, ids := []Liste{}, map[string]bool{}
	for i, l := range n.Listen {
		if len(listen) >= 20 {
			break
		}
		if !musterLi.MatchString(l.Id) || ids[l.Id] {
			l.Id = kennung("l")
		}
		ids[l.Id] = true
		if l.Name = kurz(l.Name, 40); l.Name == "" {
			l.Name = "Liste " + strconv.Itoa(i+1)
		}
		s, da := []string{}, map[string]bool{}
		for _, x := range l.Sender {
			if x = kurz(x, 80); x != "" && !da[x] && len(s) < 1500 {
				da[x] = true
				s = append(s, x)
			}
		}
		l.Sender = s
		listen = append(listen, l)
	}
	if !ids["fav"] {
		listen = append([]Liste{{"fav", "Favoriten", []string{}}}, listen...)
	}
	n.Listen = listen
	return n
}

// Bereiche, die sich zwischen PC und Fernseher vergleichen und übertragen lassen
var bereiche = []struct{ id, name string }{{"sprache", "Sprache"}, {"uhr", "Uhr"}, {"begruessung", "Begrüßung"}, {"leiste", "Leiste"}, {"sender", "Verschlüsselte Sender"}, {"speicher", "Speicher"}, {"listen", "Favoritenlisten"}, {"versteckt", "Ausgeblendete Sender"}, {"eigene", "Eigene Sender"}, {"belegt", "Selbst belegte Sender"}, {"autostart", "Autostart"}, {"homeTaste", "Home-Taste"}}

func bereich(k *HubKonf, id string) any {
	switch id {
	case "sprache":
		return k.Sprache
	case "uhr":
		return k.Uhr
	case "begruessung":
		return k.Begruessung
	case "leiste":
		return k.Leiste
	case "sender":
		return M{"verschluesselte": k.Sender.Verschluesselte}
	case "speicher":
		return k.Speicher
	case "listen":
		return k.Listen
	case "versteckt":
		return k.Versteckt
	case "eigene":
		return k.Eigene
	case "belegt":
		return k.Belegt
	case "autostart":
		return k.Autostart
	}
	return k.HomeTaste
}
func nimmBereich(z, q *HubKonf, id string) {
	q2 := kopie(*q)
	switch id {
	case "sprache":
		z.Sprache = q2.Sprache
	case "uhr":
		z.Uhr = q2.Uhr
	case "begruessung":
		z.Begruessung = q2.Begruessung
	case "leiste":
		z.Leiste = q2.Leiste
	case "sender":
		z.Sender.Verschluesselte = q2.Sender.Verschluesselte
	case "speicher":
		z.Speicher = q2.Speicher
	case "listen":
		z.Listen = q2.Listen
	case "versteckt":
		z.Versteckt = q2.Versteckt
	case "eigene":
		z.Eigene = q2.Eigene
	case "belegt":
		z.Belegt = q2.Belegt
	case "autostart":
		z.Autostart = q2.Autostart
	case "homeTaste":
		z.HomeTaste = q2.HomeTaste
	}
}
func anders(a, b *HubKonf) []string {
	l := []string{}
	for _, x := range bereiche {
		if !reflect.DeepEqual(bereich(a, x.id), bereich(b, x.id)) {
			l = append(l, x.id)
		}
	}
	return l
}

// ---------- Zustand ----------

type Raum struct { // ein Datenbestand: Demo oder eigener Fernseher
	Konf      HubKonf          `json:"konf"`
	Basis     HubKonf          `json:"basis"` // zuletzt bekannter Stand am Fernseher
	Sender    []map[string]any `json:"sender"`
	Apps      []map[string]any `json:"apps"`
	Eingaenge []map[string]any `json:"eingaenge"`
	Version   string           `json:"version"`
	PinAn     bool             `json:"pinAn"`
	PinHash   string           `json:"pinHash"`
	Da        bool             `json:"da"`
}

var (
	emu = struct {
		sync.Mutex
		demo, tv       Raum
		beiTv, live    bool
		stand, tvStand int
		vorne          string
		wecker         chan struct{}
		da             bool // Dienst auf dem Fernseher antwortet
		fehler         string
		sicherung      string
		gesehen        time.Time
		tvKey, tvKeyIp string
	}{stand: 1, wecker: make(chan struct{})}
	schreibt sync.Mutex // immer nur eine Übertragung zur Zeit
)

const hubApp = "de.lagzero.lghub"

func emuOrdner() string {
	d := filepath.Join(ordner(), "emulator")
	os.MkdirAll(filepath.Join(d, "bilder"), 0o755)
	return d
}
func raum() *Raum {
	if emu.beiTv {
		return &emu.tv
	}
	return &emu.demo
}
func sichere() { // mit Sperre aufrufen
	n := "demo.json"
	if emu.beiTv {
		n = "fernseher.json"
	}
	schreibe(filepath.Join(emuOrdner(), n), raum())
	schreibe(filepath.Join(emuOrdner(), "wahl.json"), M{"tv": emu.beiTv, "live": emu.live})
}
func schreibe(p string, o any) error {
	b, err := json.Marshal(o)
	if err != nil {
		return err
	}
	if err = os.WriteFile(p+".neu", b, 0o600); err != nil {
		return err
	}
	return os.Rename(p+".neu", p)
}
func liesJson(p string, z any) bool {
	b, err := os.ReadFile(p)
	return err == nil && json.Unmarshal(b, z) == nil
}
func neuerStand() { emu.stand++; close(emu.wecker); emu.wecker = make(chan struct{}) } // mit Sperre aufrufen

func ladeEmu() {
	emu.Lock()
	defer emu.Unlock()
	emu.demo = demoRaum()
	var alt Raum
	if liesJson(filepath.Join(emuOrdner(), "demo.json"), &alt) && alt.Da {
		emu.demo.Konf, emu.demo.PinAn, emu.demo.PinHash = ordentlich(alt.Konf, emu.demo.Konf), alt.PinAn, alt.PinHash
	}
	liesJson(filepath.Join(emuOrdner(), "fernseher.json"), &emu.tv)
	var w struct{ Tv, Live bool }
	mu.Lock()
	bekannt := merk.Ip != ""
	mu.Unlock()
	if liesJson(filepath.Join(emuOrdner(), "wahl.json"), &w) {
		emu.beiTv, emu.live = w.Tv && emu.tv.Da, w.Live && w.Tv && emu.tv.Da
	} else {
		emu.beiTv = bekannt && emu.tv.Da
	}
}

// ---------- Fernseher ----------

var tvNetz = &http.Client{Timeout: 45 * time.Second}

func tvKey(neu bool) (string, string, error) {
	mu.Lock()
	ip := merk.Ip
	mu.Unlock()
	if t := os.Getenv("LAGZERO_TEST_DIENST"); t != "" && os.Getenv("LAGZERO_TEST") != "" { // nur für Tests ohne Fernseher: Adresse|Schlüssel
		a, k, _ := strings.Cut(t, "|")
		return a, k, nil
	}
	if ip == "" {
		return "", "", errors.New("Noch kein Fernseher verbunden")
	}
	emu.Lock()
	k := emu.tvKey
	if emu.tvKeyIp != ip {
		k = ""
	}
	emu.Unlock()
	if k == "" || neu {
		o, err := shell("cat " + daten + "/schluessel")
		if err != nil || !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(o) {
			return "", "", errors.New("Auf dem Fernseher ist der LG Hub noch nicht eingerichtet oder der Fernseher ist aus.")
		}
		k = o
		emu.Lock()
		emu.tvKey, emu.tvKeyIp = k, ip
		emu.Unlock()
	}
	return "http://" + ip + ":8780", k, nil
}

func tvHol(weg string, senden any) ([]byte, string, error) {
	for n := 0; ; n++ {
		a, k, err := tvKey(n > 0)
		if err != nil {
			return nil, "", err
		}
		art, r := "GET", io.Reader(nil)
		if senden != nil {
			b, _ := json.Marshal(senden)
			art, r = "POST", bytes.NewReader(b)
		}
		q, err := http.NewRequest(art, a+weg, r)
		if err != nil {
			return nil, "", err
		}
		q.Header.Set("X-Schluessel", k)
		w, err := tvNetz.Do(q)
		if err != nil {
			return nil, "", errors.New("Der Fernseher antwortet nicht.")
		}
		b, err := io.ReadAll(io.LimitReader(w.Body, 12<<20))
		w.Body.Close()
		if w.StatusCode == 403 && n == 0 {
			continue
		}
		if err != nil || w.StatusCode != 200 {
			return nil, "", errors.New("Der Fernseher antwortet nicht richtig (" + strconv.Itoa(w.StatusCode) + ").")
		}
		return b, w.Header.Get("Content-Type"), nil
	}
}
func tvApi(name string, senden, ziel any) error {
	b, _, err := tvHol("/api/"+name, senden)
	if err != nil {
		return err
	}
	if ziel == nil {
		return nil
	}
	return json.Unmarshal(b, ziel)
}

type tvDaten struct {
	Stand   int              `json:"stand"`
	Version string           `json:"version"`
	Konf    HubKonf          `json:"konf"`
	Sender  []map[string]any `json:"sender"`
	Apps    []map[string]any `json:"apps"`
}

// Holt den Stand vom Fernseher. Was am PC schon anders gespeichert ist, bleibt, außer bei alles=true.
func holeTv(alles bool) error {
	var d tvDaten
	if err := tvApi("daten", nil, &d); err != nil {
		return err
	}
	if len(d.Sender) == 0 && len(d.Apps) == 0 {
		return errors.New("Der Fernseher liest seine Sender noch ein. Bitte gleich noch einmal versuchen.")
	}
	var e struct {
		Liste []map[string]any `json:"liste"`
	}
	tvApi("eingaenge", nil, &e)
	emu.Lock()
	defer emu.Unlock()
	r, neu := &emu.tv, ordentlich(d.Konf, d.Konf)
	if !r.Da || alles {
		letzter, liste := r.Konf.Sender.Letzter, r.Konf.Sender.Liste
		r.Konf = kopie(neu)
		if letzter != "" {
			r.Konf.Sender.Letzter, r.Konf.Sender.Liste = letzter, liste
		}
	} else {
		for _, b := range bereiche {
			if reflect.DeepEqual(bereich(&r.Konf, b.id), bereich(&r.Basis, b.id)) {
				nimmBereich(&r.Konf, &neu, b.id)
			}
		}
	}
	r.Basis, r.Sender, r.Apps, r.Version, r.Da = neu, d.Sender, d.Apps, d.Version, true
	if len(e.Liste) > 0 {
		r.Eingaenge = e.Liste
	}
	emu.tvStand, emu.da, emu.fehler = d.Stand, true, ""
	if emu.beiTv {
		sichere()
	} else {
		schreibe(filepath.Join(emuOrdner(), "fernseher.json"), r)
	}
	neuerStand()
	return nil
}

// Sichert den Stand des Fernsehers am PC, bevor der Emulator ihn ändert
func sichereTv() error {
	var d tvDaten
	if err := tvApi("daten", nil, &d); err != nil {
		return err
	}
	o := filepath.Join(emuOrdner(), "sicherung")
	os.MkdirAll(o, 0o755)
	p := filepath.Join(o, "fernseher-"+time.Now().Format("2006-01-02-150405")+".json")
	if err := schreibe(p, d.Konf); err != nil {
		return errors.New("Die Sicherung am PC ließ sich nicht schreiben. Es wurde nichts übertragen.")
	}
	emu.Lock()
	emu.sicherung = p
	emu.Unlock()
	return nil
}

// Schreibt die genannten Bereiche auf den Fernseher und merkt sich, was er wirklich übernommen hat
func schickeTv(k *HubKonf, ids []string, nurLeisteZeit bool) error {
	if len(ids) == 0 {
		return nil
	}
	paket, letzte := M{}, (*Antwort2)(nil)
	for _, id := range ids {
		switch {
		case id == "autostart" || id == "homeTaste":
			var a Antwort2
			if err := tvApi(strings.ToLower(id), M{"an": bereich(k, id)}, &a); err != nil {
				return err
			}
			if !a.Ok {
				return errors.New(a.Fehler)
			}
			letzte = &a
		case id == "leiste" && nurLeisteZeit:
			paket[id] = M{"zeit": k.Leiste.Zeit}
		default:
			paket[id] = bereich(k, id)
		}
	}
	if len(paket) > 0 {
		var a Antwort2
		if err := tvApi("speichern", paket, &a); err != nil {
			return err
		}
		if !a.Ok {
			return errors.New("Der Fernseher hat die Änderung nicht angenommen.")
		}
		letzte = &a
	}
	emu.Lock()
	defer emu.Unlock()
	neu := ordentlich(letzte.Konf, letzte.Konf)
	if letzte.Stand > 0 {
		emu.tvStand = letzte.Stand
	}
	if emu.tv.Da {
		for _, id := range ids {
			// Zwischendurch weitergeändert? Dann bleibt der neuere Stand am PC stehen und geht als Nächstes raus.
			if reflect.DeepEqual(bereich(&emu.tv.Konf, id), bereich(k, id)) {
				nimmBereich(&emu.tv.Konf, &neu, id)
			}
		}
		emu.tv.Basis = neu
	}
	emu.fehler = ""
	return nil
}

type Antwort2 struct {
	Ok     bool    `json:"ok"`
	Fehler string  `json:"fehler"`
	Stand  int     `json:"stand"`
	Konf   HubKonf `json:"konf"`
}

// Überträgt alles, was am PC anders gespeichert ist
func gleicheAb() error {
	schreibt.Lock()
	defer schreibt.Unlock()
	emu.Lock()
	k, ids := kopie(emu.tv.Konf), anders(&emu.tv.Konf, &emu.tv.Basis)
	emu.Unlock()
	if len(ids) == 0 {
		return nil
	}
	err := schickeTv(&k, ids, false)
	emu.Lock()
	defer emu.Unlock()
	if err != nil {
		emu.fehler = err.Error()
	}
	sichere()
	return err
}

// Zwei Wächter: Ist der Fernseher da? Und hat sich dort etwas geändert?
func emuWächter() {
	offenIst := func() bool { emu.Lock(); defer emu.Unlock(); return time.Since(emu.gesehen) < 12*time.Second }
	go func() {
		c := http.Client{Timeout: 2 * time.Second}
		for ; ; time.Sleep(2500 * time.Millisecond) {
			if !offenIst() {
				continue
			}
			a := ""
			if t := os.Getenv("LAGZERO_TEST_DIENST"); t != "" && os.Getenv("LAGZERO_TEST") != "" {
				a, _, _ = strings.Cut(t, "|")
			} else {
				mu.Lock()
				if merk.Ip != "" {
					a = "http://" + merk.Ip + ":8780"
				}
				mu.Unlock()
			}
			da := false
			if a != "" {
				if r, err := c.Get(a + "/lebt"); err == nil {
					da = r.StatusCode == 200
					r.Body.Close()
				}
			}
			emu.Lock()
			emu.da = da
			nach := da && emu.live && emu.beiTv && len(anders(&emu.tv.Konf, &emu.tv.Basis)) > 0
			emu.Unlock()
			if nach { // war der Fernseher aus, wird jetzt nachgeholt
				gleicheAb()
			}
		}
	}()
	for ; ; time.Sleep(700 * time.Millisecond) {
		emu.Lock()
		los, s := emu.da && emu.beiTv && emu.tv.Da, emu.tvStand
		emu.Unlock()
		if !los || !offenIst() {
			time.Sleep(time.Second)
			continue
		}
		var a struct {
			Stand int `json:"stand"`
		}
		if err := tvApi("stand?s="+strconv.Itoa(s), nil, &a); err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		schreibt.Lock()
		emu.Lock()
		s = emu.tvStand
		emu.Unlock()
		if a.Stand != s {
			holeTv(false)
		}
		schreibt.Unlock()
	}
}

// ---------- Befehle der Emulator-Seite ----------

func namen(ids []string) []string {
	l := []string{}
	for _, b := range bereiche {
		for _, i := range ids {
			if i == b.id {
				l = append(l, b.name)
			}
		}
	}
	return l
}

func emuStand() M {
	mu.Lock()
	name, bekannt := merk.Name, merk.Ip != ""
	mu.Unlock()
	emu.Lock()
	defer emu.Unlock()
	emu.gesehen = time.Now()
	q := "demo"
	if emu.beiTv {
		q = "tv"
	}
	d := []string{}
	if emu.tv.Da {
		d = namen(anders(&emu.tv.Konf, &emu.tv.Basis))
	}
	k := &raum().Konf
	apps := []M{}
	for _, id := range k.Leiste.Apps {
		for _, a := range raum().Apps {
			if a["id"] == id && len(apps) < 4 {
				apps = append(apps, M{"id": id, "name": a["name"]})
			}
		}
	}
	return M{"quelle": q, "live": emu.live, "da": emu.da, "bekannt": bekannt || os.Getenv("LAGZERO_TEST_DIENST") != "", "geholt": emu.tv.Da, "name": name, "anders": d, "fehler": emu.fehler, "sicherung": emu.sicherung != "", "apps": apps, "sender": len(raum().Sender), "vorne": emu.vorne}
}

func emuBefehl(n string, p map[string]string) (any, error) {
	switch n {
	case "emustand":
		return emuStand(), nil
	case "emuquelle":
		if p["q"] == "tv" {
			if err := holeTv(false); err != nil {
				emu.Lock()
				geht := emu.tv.Da
				emu.Unlock()
				if !geht {
					return nil, err
				}
			}
		}
		emu.Lock()
		emu.beiTv = p["q"] == "tv"
		if !emu.beiTv {
			emu.live = false
		}
		emu.vorne = ""
		sichere()
		neuerStand()
		emu.Unlock()
		return emuStand(), nil
	case "emulive":
		if p["an"] != "ja" {
			emu.Lock()
			emu.live, emu.fehler = false, ""
			sichere()
			emu.Unlock()
			return emuStand(), nil
		}
		emu.Lock()
		ok := emu.beiTv
		emu.Unlock()
		if !ok {
			return nil, errors.New("Dafür zuerst oben „Mein Fernseher“ wählen.")
		}
		if err := sichereTv(); err != nil {
			return nil, err
		}
		if err := holeTv(p["stand"] == "tv"); err != nil {
			return nil, err
		}
		emu.Lock()
		if d := anders(&emu.tv.Konf, &emu.tv.Basis); len(d) > 0 && p["stand"] != "pc" {
			emu.Unlock()
			return M{"frage": namen(d)}, nil
		}
		emu.live = true
		sichere()
		emu.Unlock()
		if err := gleicheAb(); err != nil {
			return nil, err
		}
		return emuStand(), nil
	case "emuholen":
		if err := holeTv(true); err != nil {
			return nil, err
		}
		return emuStand(), nil
	case "emubringen": // einmalig übertragen, auch aus der Demo
		if err := sichereTv(); err != nil {
			return nil, err
		}
		emu.Lock()
		beiTv, k := emu.beiTv, kopie(emu.demo.Konf)
		emu.Unlock()
		if beiTv {
			if err := holeTv(false); err != nil {
				return nil, err
			}
			if err := gleicheAb(); err != nil {
				return nil, err
			}
			return emuStand(), nil
		}
		schreibt.Lock()
		err := schickeTv(&k, []string{"sprache", "uhr", "begruessung", "leiste"}, true)
		schreibt.Unlock()
		if err != nil {
			return nil, err
		}
		return emuStand(), holeTv(false)
	case "emuzurueck":
		emu.Lock()
		s := emu.sicherung
		emu.live = false
		emu.Unlock()
		var k HubKonf
		if s == "" || !liesJson(s, &k) {
			return nil, errors.New("Es gibt noch keine Sicherung.")
		}
		k = ordentlich(k, k)
		schreibt.Lock()
		ids := []string{}
		var d tvDaten
		err := tvApi("daten", nil, &d)
		if err == nil {
			j := ordentlich(d.Konf, d.Konf)
			ids = anders(&k, &j)
			err = schickeTv(&k, ids, false)
		}
		schreibt.Unlock()
		if err != nil {
			return nil, err
		}
		return emuStand(), holeTv(true)
	case "emuvorne":
		emu.Lock()
		emu.vorne = ""
		neuerStand()
		emu.Unlock()
		return M{}, nil
	case "emuneu": // Demo auf Anfang
		emu.Lock()
		emu.demo = demoRaum()
		if !emu.beiTv {
			sichere()
			neuerStand()
		}
		emu.Unlock()
		return emuStand(), nil
	}
	return nil, errors.New("Unbekannt")
}

// ---------- Dienst für die App im Emulator ----------

func pinHash(p string) string {
	h := sha256.Sum256([]byte("lagzero-emulator:" + p))
	return hex.EncodeToString(h[:])
}

func öffentlich() HubKonf { // mit Sperre aufrufen
	r := raum()
	k := kopie(r.Konf)
	if emu.live {
		k.Pin = r.Basis.Pin
	} else {
		k.Pin.An, k.Pin.Gesetzt = r.PinAn, r.PinHash != ""
	}
	return k
}

func emuApi(n string, q url.Values, roh []byte) (any, error) {
	var b struct {
		Id, Pin, Youtube string
		An               *bool
		Ids              []string
		Sender           json.RawMessage
	}
	if len(roh) > 0 {
		if json.Unmarshal(roh, &b) != nil {
			return nil, errors.New("Unlesbar")
		}
	}
	emu.Lock()
	beiTv, live, da := emu.beiTv, emu.live, emu.da
	emu.Unlock()
	ist := func(x *bool) bool { return x != nil && *x }
	switch n {
	case "daten":
		emu.Lock()
		defer emu.Unlock()
		r := raum()
		return M{"stand": emu.stand, "version": version, "konf": öffentlich(), "sender": r.Sender, "apps": r.Apps, "adresse": "127.0.0.1", "port": 0, "hook": true}, nil
	case "stand":
		s, _ := strconv.Atoi(q.Get("s"))
		ende := time.After(20 * time.Second)
		for {
			emu.Lock()
			st, vo, w := emu.stand, emu.vorne == "", emu.wecker
			emu.Unlock()
			letzter = time.Now()
			if st != s || (q.Has("v") && (q.Get("v") == "1") != vo) {
				return M{"stand": st, "vorne": vo}, nil
			}
			select {
			case <-w:
			case <-ende:
				return M{"stand": st, "vorne": vo}, nil
			}
		}
	case "speichern", "merken":
		if n == "merken" {
			roh, _ = json.Marshal(M{"sender": b.Sender})
		}
		emu.Lock()
		r := raum()
		k, err := übernimm(r.Konf, roh)
		if err != nil {
			emu.Unlock()
			return nil, err
		}
		r.Konf, r.Da = k, true
		sichere()
		if n == "speichern" {
			neuerStand()
		}
		a := M{"ok": true, "stand": emu.stand, "konf": öffentlich()}
		emu.Unlock()
		if n == "speichern" && live {
			go gleicheAb()
		}
		return a, nil
	case "programm":
		if beiTv {
			var x M
			if da && tvApi("programm?id="+url.QueryEscape(q.Get("id")), nil, &x) == nil {
				return x, nil
			}
			return M{"name": "", "bis": 0}, nil
		}
		return demoProgramm(q.Get("id")), nil
	case "programme":
		o := M{}
		for i, id := range b.Ids {
			if i < 12 && !beiTv {
				o[id] = demoProgramm(id)
			}
		}
		return o, nil
	case "apps":
		emu.Lock()
		defer emu.Unlock()
		return M{"apps": raum().Apps}, nil
	case "eingaenge":
		emu.Lock()
		defer emu.Unlock()
		l := raum().Eingaenge
		if l == nil {
			l = []map[string]any{}
		}
		return M{"liste": l}, nil
	case "start":
		emu.Lock()
		defer emu.Unlock()
		for _, a := range raum().Apps {
			if a["id"] == b.Id {
				emu.vorne = b.Id
				neuerStand()
				return M{"ok": true}, nil
			}
		}
		if regexp.MustCompile(`^(org\.webosbrew\.hbchannel|com\.(webos\.app\.(hdmi[1-4]|externalinput\.\w+|livetv|home|discovery)|palm\.app\.settings))$`).MatchString(b.Id) {
			emu.vorne = b.Id
			neuerStand()
			return M{"ok": true}, nil
		}
		return M{"ok": false, "fehler": "Diese App ist nicht installiert."}, nil
	case "senderneu":
		if beiTv {
			if err := holeTv(false); err != nil {
				return nil, err
			}
		}
		return M{"ok": true}, nil
	case "lgfavoriten":
		if beiTv {
			var x M
			return &x, tvApi("lgfavoriten", nil, &x)
		}
		return M{"sender": demoRaum().Konf.Listen[0].Sender}, nil
	case "updates":
		return M{"offen": []M{}, "laeuft": false, "schritte": []M{}, "gesperrt": false}, nil
	case "aufraeumen":
		return M{"ok": true, "zu": ""}, nil
	case "updatesstart", "neustart":
		return M{"ok": true}, nil
	case "klang":
		emu.Lock()
		defer emu.Unlock()
		return M{"spielen": ist(b.An) && raum().Konf.Begruessung.Klang != "aus"}, nil
	case "pin", "pinsetzen", "autostart", "hometaste":
		if live {
			var roh2, x any
			json.Unmarshal(roh, &roh2)
			if err := tvApi(n, roh2, &x); err != nil {
				return nil, err
			}
			if n != "pin" {
				if err := holeTv(false); err != nil {
					return nil, err
				}
			}
			return x, nil
		}
		emu.Lock()
		defer emu.Unlock()
		r := raum()
		switch n {
		case "pin":
			return M{"ok": !r.PinAn || r.PinHash == pinHash(b.Pin)}, nil
		case "pinsetzen":
			if b.An != nil && !*b.An {
				r.PinAn, r.PinHash = false, ""
			} else if regexp.MustCompile(`^\d{4}$`).MatchString(b.Pin) {
				r.PinAn, r.PinHash = true, pinHash(b.Pin)
			} else {
				return M{"ok": false, "fehler": "Die PIN hat vier Ziffern."}, nil
			}
		case "autostart":
			r.Konf.Autostart = ist(b.An)
		default:
			r.Konf.HomeTaste = ist(b.An)
		}
		r.Da = true
		sichere()
		neuerStand()
		return M{"ok": true, "konf": öffentlich()}, nil
	}
	return nil, os.ErrNotExist
}

func liefere(w http.ResponseWriter, typ string, b []byte) {
	w.Header().Set("Content-Type", typ)
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}

// Logo oder App-Icon vom Fernseher. Einmal geholt, liegt es am PC und ist auch da, wenn der Fernseher aus ist.
func tvBild(art, id string) ([]byte, string, error) {
	h := sha256.Sum256([]byte(art + "|" + id))
	p := filepath.Join(emuOrdner(), "bilder", hex.EncodeToString(h[:12]))
	if b, err := os.ReadFile(p); err == nil && len(b) > 0 {
		return b, http.DetectContentType(b), nil
	}
	b, t, err := tvHol("/"+art+"?id="+url.QueryEscape(id), nil)
	if err == nil && strings.HasPrefix(t, "image/") && len(b) > 0 {
		os.WriteFile(p, b, 0o600)
	}
	return b, t, err
}

// Adressen: /e/<Token>/app/… ist die App, /e/<Token>/h/emu/… ihr Dienst
func emuHttp(w http.ResponseWriter, r *http.Request, rest string) {
	letzter = time.Now()
	if f, ok := strings.CutPrefix(rest, "app/"); ok {
		if f == "schluessel.js" {
			s := `window.HUB_SCHLUESSEL="emu";window.HUB_BASIS=location.origin+"/e/` + token + `";if(/[?&]an=1/.test(location.search))window.PalmSystem={launchParams:'{"grund":"einschalten"}'};`
			liefere(w, "application/javascript; charset=utf-8", []byte(s))
			return
		}
		if f == "emu.js" {
			b, _ := web.ReadFile("web/emu.js")
			liefere(w, "application/javascript; charset=utf-8", b)
			return
		}
		if f == "" {
			f = "index.html"
		}
		b, ok := hubDateien[path.Clean(f)]
		if !ok {
			http.NotFound(w, r)
			return
		}
		t := mime.TypeByExtension(path.Ext(f))
		switch path.Ext(f) { // Windows kennt manche Endungen anders
		case ".js":
			t = "application/javascript; charset=utf-8"
		case ".css":
			t = "text/css; charset=utf-8"
		case ".html":
			t = "text/html; charset=utf-8"
			b = bytes.Replace(b, []byte(`<script src="hub.js"></script>`), []byte(`<script src="hub.js"></script><script src="emu.js"></script>`), 1)
		case ".png":
			t = "image/png"
		case ".otf":
			t = "font/otf"
		case ".mp3":
			t = "audio/mpeg"
		case ".json":
			t = "application/json"
		}
		liefere(w, t, b)
		return
	}
	f, ok := strings.CutPrefix(rest, "h/emu")
	if !ok {
		http.NotFound(w, r)
		return
	}
	id := r.URL.Query().Get("id")
	switch f = strings.TrimPrefix(f, "/"); {
	case f == "":
		liefere(w, "text/html; charset=utf-8", hubDateien["dienst/handy.html"])
	case f == "marke":
		liefere(w, "image/png", hubDateien["bilder/logo.png"])
	case f == "logo" || f == "icon":
		emu.Lock()
		beiTv := emu.beiTv
		emu.Unlock()
		if !beiTv {
			if b := demoBild(f, id); b != nil {
				liefere(w, "image/svg+xml", b)
				return
			}
			http.NotFound(w, r)
			return
		}
		b, t, err := tvBild(f, id)
		if err != nil || !strings.HasPrefix(t, "image/") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", t)
		w.Header().Set("Cache-Control", "max-age=3600")
		w.Write(b)
	case strings.HasPrefix(f, "api/"):
		roh, _ := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		o, err := emuApi(f[4:], r.URL.Query(), roh)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		if errors.Is(err, os.ErrNotExist) {
			w.WriteHeader(404)
			return
		}
		if err != nil {
			w.WriteHeader(500)
			o = M{"fehler": err.Error()}
		}
		json.NewEncoder(w).Encode(o)
	default:
		http.NotFound(w, r)
	}
}

// ---------- Demo: erfundene Sender und Apps, damit der Emulator ohne Fernseher läuft ----------

type demoS struct{ name, farbe, form, sat string }

var demoSender = []demoS{
	{"Kanal Eins HD", "#2F6BFF", "kreis", "A"}, {"Nordlicht TV", "#18B7A6", "berg", "A"}, {"Stadtblick", "#F0A020", "haus", "A"}, {"Rheinwelle HD", "#3AA0FF", "welle", "A"}, {"Filmpark", "#E31B23", "raute", "A"}, {"Serienhaus HD", "#9B5BFF", "haus", "A"}, {"Sportbogen", "#28B463", "kreis", "A"}, {"Wissen Plus", "#FF7A2F", "raute", "A"}, {"Kinderwiese", "#FFC53A", "sonne", "A"}, {"Musikgarten", "#FF4FA3", "welle", "A"}, {"Tierzeit", "#7DB53C", "berg", "A"}, {"Nachrichten 24 Demo", "#D92B2B", "kreis", "A"},
	{"Anadolu Demo HD", "#E31B23", "sonne", "T"}, {"Boğaz TV", "#1FA2C9", "welle", "T"}, {"Çınar TV", "#3E9B4F", "berg", "T"}, {"Güneş Çocuk", "#FFB020", "sonne", "T"}, {"Haber Demo", "#C0392B", "raute", "T"}, {"Lale Müzik", "#D94BC4", "kreis", "T"}, {"Mavi Sinema HD", "#3C5BFF", "haus", "T"}, {"Spor Meydanı", "#27AE60", "raute", "T"}, {"Yıldız Dizi", "#8E6BFF", "sonne", "T"}, {"Gaziantep Demo", "#E67E22", "berg", "T"},
	{"Bergpanorama", "#6FA8DC", "berg", "A"}, {"Küchenzeit", "#E8743B", "kreis", "A"}, {"Reisefenster HD", "#16A085", "welle", "A"}, {"Werkstatt TV", "#7F8C9A", "raute", "A"}, {"Kinoabend (verschlüsselt)", "#5B2C83", "haus", "A"}, {"Arena Extra (verschlüsselt)", "#1E8449", "kreis", "A"},
	{"Radio Morgenrot", "#E74C3C", "sonne", "A"}, {"Radio Karadeniz Demo", "#2E86C1", "welle", "T"}}
var demoApps = []struct{ id, name, farbe, form string }{{"demo.filme", "Filmkiste", "#C2182B", "raute"}, {"demo.serien", "Serienhafen", "#0F6E8C", "welle"}, {"demo.video", "Videowelt", "#F03A2E", "spiel"}, {"demo.mediathek", "Mediathek Demo", "#2447C8", "kreis"}, {"demo.center", "Mediacenter", "#0B3A66", "haus"}, {"demo.kinder", "Kinderkino", "#E08A00", "sonne"}, {"demo.musik", "Musikbox", "#8E3FD6", "kreis"}, {"demo.fotos", "Fotoalbum", "#1F8F55", "berg"}, {"demo.wetter", "Wetter", "#3AA0FF", "sonne"}, {"demo.browser", "Browser", "#1E6FD9", "kreis"}, {"demo.spiele", "Spielecke", "#5B3FD6", "raute"}, {"demo.sport", "Sportschau Demo", "#157A4A", "spiel"}, {"demo.kochen", "Rezepte", "#D35400", "haus"}, {"demo.nachrichten", "Nachrichten", "#4B5363", "welle"}}

func demoRaum() Raum {
	var r Raum
	k := &r.Konf
	k.Version, k.Sprache, k.Autostart, k.HomeTaste = 1, "de", true, true
	k.Uhr.Layout, k.Uhr.Datum, k.Uhr.Transparenz, k.Uhr.Groesse = "voll", "lang", 70, 100
	k.Begruessung.An, k.Begruessung.Klang = true, "normal"
	k.Speicher.Putzen = true
	k.Leiste.Zeit, k.Leiste.Apps = 20, []string{"demo.filme", "demo.serien", "demo.video", "demo.mediathek", "demo.center", "demo.kinder", "demo.musik"}
	fav := []string{}
	for i, s := range demoSender {
		radio, zu, hd := 0, 0, 0
		if strings.HasPrefix(s.name, "Radio") {
			radio = 1
		}
		if strings.Contains(s.name, "verschlüsselt") {
			zu = 1
		}
		if strings.HasSuffix(s.name, "HD") {
			hd = 1
		}
		id := fmt.Sprintf("demo_%d", i+1)
		r.Sender = append(r.Sender, M{"id": id, "n": i + 1, "name": s.name, "sat": s.sat, "radio": radio, "hd": hd, "zu": zu, "logo": 1, "f": 0})
		if i%5 < 2 && radio+zu == 0 {
			fav = append(fav, id)
		}
	}
	k.Sender.Verschluesselte, k.Sender.Liste, k.Sender.Letzter = true, "fav", fav[0]
	k.Listen = []Liste{{"fav", "Favoriten", fav}, {"kinder", "Kinder", []string{"demo_9", "demo_16", "demo_11"}}}
	for _, a := range demoApps {
		r.Apps = append(r.Apps, M{"id": a.id, "name": a.name, "farbe": a.farbe, "icon": 1, "version": "1.0", "system": 0})
	}
	r.Eingaenge = []map[string]any{{"id": "com.webos.app.hdmi1", "name": "HDMI 1", "an": 0}, {"id": "com.webos.app.hdmi2", "name": "Spielkonsole", "an": 1}, {"id": "com.webos.app.hdmi3", "name": "HDMI 3", "an": 0}}
	r.Konf = ordentlich(r.Konf, r.Konf)
	r.Version = version
	return r
}

var formen = map[string]string{
	"kreis": `<circle cx="50" cy="50" r="34" fill="none" stroke="F" stroke-width="13"/><circle cx="50" cy="50" r="10" fill="F"/>`,
	"berg":  `<path d="M10 80L38 28l16 28 10-16 26 40z" fill="F"/>`,
	"haus":  `<path d="M14 82V44l36-28 36 28v38H60V58H40v24z" fill="F"/>`,
	"welle": `<path d="M8 40c14-18 28-18 42 0s28 18 42 0M8 66c14-18 28-18 42 0s28 18 42 0" fill="none" stroke="F" stroke-width="12" stroke-linecap="round"/>`,
	"raute": `<path d="M50 10l40 40-40 40-40-40z" fill="F"/><path d="M50 34l16 16-16 16-16-16z" fill="#fff"/>`,
	"sonne": `<circle cx="50" cy="50" r="20" fill="F"/><path d="M50 8v14M50 78v14M8 50h14M78 50h14M20 20l10 10M70 70l10 10M80 20L70 30M30 70L20 80" stroke="F" stroke-width="9" stroke-linecap="round"/>`,
	"spiel": `<path d="M26 16l58 34-58 34z" fill="F"/>`,
}

func demoBild(art, id string) []byte {
	if art == "icon" {
		for _, a := range demoApps {
			if a.id == id {
				f := strings.ReplaceAll(strings.ReplaceAll(formen[a.form], `fill="#fff"`, `fill="`+a.farbe+`"`), `"F"`, `"#fff"`)
				return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="192" height="192" viewBox="0 0 192 192"><rect width="192" height="192" fill="` + a.farbe + `"/><g transform="translate(44 44) scale(1.04)">` + f + `</g></svg>`)
			}
		}
		return nil
	}
	n, err := strconv.Atoi(strings.TrimPrefix(id, "demo_"))
	if err != nil || n < 1 || n > len(demoSender) {
		return nil
	}
	s := demoSender[n-1]
	return []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="200" height="120" viewBox="0 0 200 120"><g transform="translate(45 5) scale(1.1)">` + strings.ReplaceAll(formen[s.form], `"F"`, `"`+s.farbe+`"`) + `</g></svg>`)
}

var demoTitel = []string{"Morgenmagazin", "Reise durch die Berge", "Kochen mit Freunden", "Die lange Filmnacht", "Tiere am Fluss", "Haberler", "Aile Saati", "Technik einfach erklärt", "Konzert am Hafen", "Heute im Studio", "Geschichten aus der Stadt", "Akşam Sineması"}

func demoProgramm(id string) M {
	h := fnv.New32a()
	h.Write([]byte(id))
	v := int64(h.Sum32())
	länge := (30 + 15*(v%5)) * 60
	jetzt := time.Now().Unix()
	von := jetzt - (jetzt+v%länge)%länge
	return M{"name": demoTitel[(v+von/länge)%int64(len(demoTitel))], "text": "", "von": von * 1000, "bis": (von + länge) * 1000}
}
