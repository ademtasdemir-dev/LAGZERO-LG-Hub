// LAGZERO LG Hub Studio – richtet den LG Hub auf einem gerooteten LG-Fernseher (webOS) ein und bedient ihn vom PC aus.
package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"embed"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/ssh"
)

//go:embed web/*
var web embed.FS

//go:embed hub.ipk
var ipk []byte

const (
	version = "1.5.0"
	app     = "/media/developer/apps/usr/palm/applications/de.lagzero.lghub"
	daten   = "/var/lib/webosbrew/lagzero-lghub"
)

type Merk struct {
	Ip, Name, HostKey string
	Macs              []string
}

var (
	token   string
	mu      sync.Mutex
	merk    Merk
	klient  *ssh.Client
	letzter = time.Now()
)

func ordner() string {
	d, err := os.UserConfigDir()
	if err != nil {
		d = os.TempDir()
	}
	d = filepath.Join(d, "LAGZERO LG Hub Studio")
	os.MkdirAll(d, 0o755)
	return d
}
func merkDatei() string { return filepath.Join(ordner(), "fernseher.json") }
func merkeDir()         { b, _ := json.MarshalIndent(merk, "", " "); os.WriteFile(merkDatei(), b, 0o600) }

// ---------- Schlüssel ----------

func schlüssel() (ssh.Signer, error) {
	h, _ := os.UserHomeDir()
	for _, p := range []string{filepath.Join(h, ".ssh", "lagzero_lg"), filepath.Join(ordner(), "schluessel")} {
		if b, err := os.ReadFile(p); err == nil {
			if s, err := ssh.ParsePrivateKey(b); err == nil {
				return s, nil
			}
		}
	}
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, err
	}
	bl, err := ssh.MarshalPrivateKey(priv, "lagzero-lg-hub")
	if err != nil {
		return nil, err
	}
	b := pem.EncodeToMemory(bl)
	if err := os.WriteFile(filepath.Join(ordner(), "schluessel"), b, 0o600); err != nil {
		return nil, err
	}
	return ssh.ParsePrivateKey(b)
}

// ---------- Verbindung ----------

var errSchlüssel = errors.New("Der Fernseher kennt diesen PC noch nicht")

func wähle(ip string) (*ssh.Client, error) {
	s, err := schlüssel()
	if err != nil {
		return nil, err
	}
	neu := ""
	k := &ssh.ClientConfig{User: "root", Auth: []ssh.AuthMethod{ssh.PublicKeys(s)}, Timeout: 6 * time.Second, HostKeyCallback: func(_ string, _ net.Addr, key ssh.PublicKey) error {
		neu = ssh.FingerprintSHA256(key)
		mu.Lock()
		defer mu.Unlock()
		if merk.Ip == ip && merk.HostKey != "" && merk.HostKey != neu {
			return errors.New("anderes Gerät")
		}
		return nil
	}}
	c, err := ssh.Dial("tcp", ip+":22", k)
	if err != nil {
		switch {
		case strings.Contains(err.Error(), "anderes Gerät"):
			return nil, errors.New("Unter dieser Adresse antwortet jetzt ein anderes Gerät. Bitte den Fernseher neu suchen.")
		case strings.Contains(err.Error(), "unable to authenticate"):
			return nil, errSchlüssel
		}
		return nil, errors.New("Keine Verbindung. Ist der Fernseher an und im Homebrew Channel „SSH Server“ eingeschaltet?")
	}
	mu.Lock()
	merk.Ip, merk.HostKey = ip, neu
	mu.Unlock()
	return c, nil
}

func tv() (*ssh.Client, error) {
	mu.Lock()
	c, ip := klient, merk.Ip
	mu.Unlock()
	if c != nil {
		ok := make(chan error, 1)
		go func() { _, _, err := c.SendRequest("keepalive@lagzero", true, nil); ok <- err }()
		select {
		case err := <-ok:
			if err == nil {
				return c, nil
			}
		case <-time.After(3 * time.Second):
		}
		c.Close()
	}
	mu.Lock()
	klient = nil
	mu.Unlock()
	if ip == "" {
		return nil, errors.New("Noch kein Fernseher verbunden")
	}
	c, err := wähle(ip)
	if err != nil {
		return nil, err
	}
	mu.Lock()
	klient = c
	mu.Unlock()
	return c, nil
}

func lauf(befehl string, rein io.Reader, d time.Duration) ([]byte, error) {
	c, err := tv()
	if err != nil {
		return nil, err
	}
	s, err := c.NewSession()
	if err != nil {
		return nil, errors.New("Die Verbindung ist abgebrochen")
	}
	defer s.Close()
	var o bytes.Buffer
	s.Stdout = &o
	if rein != nil {
		s.Stdin = rein
	}
	fertig := make(chan error, 1)
	go func() { fertig <- s.Run(befehl) }()
	select {
	case err = <-fertig:
		return o.Bytes(), err
	case <-time.After(d):
		return nil, errors.New("Der Fernseher antwortet nicht")
	}
}
func shell(b string) (string, error) {
	o, err := lauf("{ "+b+"\n} </dev/null", nil, 30*time.Second)
	return strings.TrimSpace(string(o)), err
}

// Schlüssel hinterlegen, wenn im Homebrew Channel noch Telnet offen ist. Genau eine Zeile, sonst nichts.
func perTelnet(ip string) error {
	s, err := schlüssel()
	if err != nil {
		return err
	}
	c, err := net.DialTimeout("tcp", ip+":23", 4*time.Second)
	if err != nil {
		return errors.New("Der Fernseher kennt diesen PC noch nicht. Bitte im Homebrew Channel unter Einstellungen (Zahnrad oben rechts) kurz „Telnet“ einschalten, den Fernseher neu starten und hier noch einmal verbinden.")
	}
	defer c.Close()
	pub := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.PublicKey()))) + " lagzero-lg-hub"
	time.Sleep(1500 * time.Millisecond)
	for _, z := range []string{"mkdir -p /home/root/.ssh; chmod 700 /home/root/.ssh", "grep -qF '" + strings.Fields(pub)[1] + "' /home/root/.ssh/authorized_keys 2>/dev/null || echo '" + pub + "' >> /home/root/.ssh/authorized_keys", "chmod 600 /home/root/.ssh/authorized_keys; sync; exit"} {
		c.Write([]byte(z + "\n"))
		time.Sleep(700 * time.Millisecond)
	}
	return nil
}

var ipMuster = regexp.MustCompile(`^(\d{1,3}\.){3}\d{1,3}$`)

func verbinde(ip string) error {
	ip = strings.TrimSpace(ip)
	if !ipMuster.MatchString(ip) || net.ParseIP(ip) == nil || !net.ParseIP(ip).IsPrivate() {
		return errors.New("Das ist keine gültige Adresse. Beispiel: 192.168.178.20")
	}
	c, err := wähle(ip)
	if errors.Is(err, errSchlüssel) {
		if err = perTelnet(ip); err == nil {
			if c, err = wähle(ip); err != nil {
				err = errors.New("Der Schlüssel ist hinterlegt, gilt aber erst nach einem Neustart des Fernsehers. Bitte neu starten und noch einmal verbinden.")
			}
		}
	}
	if err != nil {
		return err
	}
	mu.Lock()
	if klient != nil {
		klient.Close()
	}
	klient = c
	mu.Unlock()
	o, _ := shell("test -d /media/developer/apps/usr/palm/services/org.webosbrew.hbchannel.service && echo HB; id -u; cat /sys/class/net/eth0/address /sys/class/net/wlan0/address 2>/dev/null; luna-send -w 4000 -n 1 luna://com.webos.service.tv.systemproperty/getSystemInfo '{\"keys\":[\"modelName\"]}'")
	z := strings.Split(o, "\n")
	if len(z) < 2 || z[0] != "HB" || strings.TrimSpace(z[1]) != "0" {
		return errors.New("Das ist kein LG-Fernseher mit Homebrew Channel und Root-Zugang.")
	}
	name := "LG-Fernseher"
	if m := regexp.MustCompile(`"modelName"\s*:\s*"([^"]+)"`).FindStringSubmatch(o); m != nil {
		name = "LG " + m[1]
	}
	mu.Lock()
	merk.Name, merk.Macs = name, regexp.MustCompile(`(?i)\b([0-9a-f]{2}:){5}[0-9a-f]{2}\b`).FindAllString(o, 4)
	merkeDir()
	mu.Unlock()
	return nil
}

func netze() []net.IP {
	var l []net.IP
	is, _ := net.Interfaces()
	for _, i := range is {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		as, _ := i.Addrs()
		for _, a := range as {
			if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
				l = append(l, n.IP.To4())
			}
		}
	}
	return l
}

func offen(ip string, port string, d time.Duration) bool {
	c, err := net.DialTimeout("tcp", ip+":"+port, d)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// LG-Fernseher haben die Ports 3000 und 3001 offen, unser Dienst zusätzlich 8780.
func suche() []map[string]string {
	var wg sync.WaitGroup
	var m sync.Mutex
	l := []map[string]string{}
	platz := make(chan bool, 128)
	for _, n := range netze() {
		for i := 1; i < 255; i++ {
			ip := fmt.Sprintf("%d.%d.%d.%d", n[0], n[1], n[2], i)
			if ip == n.String() {
				continue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				platz <- true
				defer func() { <-platz }()
				if !offen(ip, "3001", 800*time.Millisecond) || !offen(ip, "3000", 800*time.Millisecond) {
					return
				}
				name, info := "LG-Fernseher", ip
				if a, err := net.LookupAddr(ip); err == nil && len(a) > 0 {
					name = strings.Split(a[0], ".")[0]
				}
				if !offen(ip, "22", time.Second) && !offen(ip, "23", time.Second) {
					info += " · SSH ist aus"
				} else if offen(ip, "8780", time.Second) {
					info += " · LG Hub ist drauf"
				}
				m.Lock()
				l = append(l, map[string]string{"id": ip, "name": name, "info": info})
				m.Unlock()
			}()
		}
	}
	wg.Wait()
	sort.Slice(l, func(a, b int) bool { return l[a]["id"] < l[b]["id"] })
	return l
}

func wecken() error {
	mu.Lock()
	macs := merk.Macs
	mu.Unlock()
	if len(macs) == 0 {
		return errors.New("Dafür muss der Fernseher einmal verbunden gewesen sein.")
	}
	for _, n := range netze() {
		c, err := net.DialUDP("udp4", &net.UDPAddr{IP: n}, &net.UDPAddr{IP: net.IPv4(n[0], n[1], n[2], 255), Port: 9})
		if err != nil {
			continue
		}
		for _, s := range macs {
			h, err := net.ParseMAC(s)
			if err != nil {
				continue
			}
			p := append(bytes.Repeat([]byte{0xff}, 6), bytes.Repeat(h, 16)...)
			for i := 0; i < 4; i++ {
				c.Write(p)
			}
		}
		c.Close()
	}
	return nil
}

// ---------- LG Hub ----------

type Schritt struct {
	Text string `json:"text"`
	Gut  bool   `json:"gut"`
	Info string `json:"info,omitempty"`
}
type Bericht struct {
	Schritte []Schritt `json:"schritte"`
	Ok       bool      `json:"ok"`
	Fazit    string    `json:"fazit"`
}

func (b *Bericht) plus(t string, gut bool, info string) {
	b.Schritte = append(b.Schritte, Schritt{t, gut, info})
}

// Anfrage an den Dienst auf dem Fernseher. Der Schlüssel kommt über SSH, nie aus dem Netz.
func dienst(name string, senden any, ziel any) error {
	k, err := shell("cat " + daten + "/schluessel")
	if err != nil || !regexp.MustCompile(`^[0-9a-f]{24}$`).MatchString(k) {
		return errors.New("LG Hub ist auf dem Fernseher noch nicht eingerichtet")
	}
	mu.Lock()
	u := "http://" + merk.Ip + ":8780/api/" + name
	mu.Unlock()
	art, r := "GET", io.Reader(nil)
	if senden != nil {
		j, _ := json.Marshal(senden)
		art, r = "POST", bytes.NewReader(j)
	}
	q, _ := http.NewRequest(art, u, r)
	q.Header.Set("X-Schluessel", k)
	c := http.Client{Timeout: 25 * time.Second}
	a, err := c.Do(q)
	if err != nil {
		return errors.New("Der Dienst auf dem Fernseher antwortet nicht. Bitte „LG Hub installieren“ noch einmal ausführen.")
	}
	defer a.Body.Close()
	if ziel == nil {
		return nil
	}
	return json.NewDecoder(io.LimitReader(a.Body, 8<<20)).Decode(ziel)
}

type Konf struct {
	HomeTaste   bool `json:"homeTaste"`
	Begruessung struct {
		Klang string `json:"klang"`
	} `json:"begruessung"`
	Autostart bool `json:"autostart"`
}
type Antwort struct {
	Ok     bool   `json:"ok"`
	Fehler string `json:"fehler"`
	Konf   Konf   `json:"konf"`
}

func installieren() Bericht {
	var b Bericht
	fehl := func(t, i string) Bericht {
		b.plus(t, false, i)
		b.Fazit = "Das hat nicht geklappt. An den LG-Systemdateien wurde nichts verändert."
		return b
	}
	erst, _ := shell("test -d " + app + " && echo da")
	// Tastenbelegung sichern, bevor irgendetwas passiert
	if o, err := lauf("cat /home/root/.config/lginputhook/keybinds.json 2>/dev/null", nil, 10*time.Second); err == nil && len(o) > 0 {
		p := filepath.Join(ordner(), "tasten-"+time.Now().Format("2006-01-02-150405")+".json")
		b.plus("Tastenbelegung gesichert", os.WriteFile(p, o, 0o600) == nil, p)
	}
	if _, err := lauf("cat > /tmp/lghub.ipk", bytes.NewReader(ipk), 90*time.Second); err != nil {
		return fehl("App übertragen", err.Error())
	}
	b.plus("App übertragen", true, "")
	o, _ := lauf(`rm -f /tmp/lghub.log; (luna-send -w 60000 -i luna://com.webos.appInstallService/dev/install '{"id":"com.ares.defaultName","ipkUrl":"/tmp/lghub.ipk","subscribe":true}' </dev/null >/tmp/lghub.log 2>&1 & P=$!; i=0; while [ $i -lt 50 ]; do sleep 1; i=$((i+1)); grep -qE '"state": *"installed"|failed|errorText' /tmp/lghub.log && break; done; kill $P 2>/dev/null); grep -oE '"state": *"installed"|"reason": *"[^"]*"|"errorText": *"[^"]*"' /tmp/lghub.log | tail -1; rm -f /tmp/lghub.ipk /tmp/lghub.log`, nil, 80*time.Second)
	if !strings.Contains(string(o), "installed") {
		return fehl("App installieren", strings.TrimSpace(string(o)))
	}
	b.plus("LG Hub "+version+" installiert", true, "")
	o, _ = lauf("sh "+app+"/dienst/einrichten.sh </dev/null", nil, 60*time.Second)
	if !strings.Contains(string(o), "OK Dienst laeuft") {
		return fehl("Dienst starten", strings.TrimSpace(string(o)))
	}
	b.plus("Dienst läuft und startet beim Einschalten mit", true, "")
	if erst != "da" {
		var a Antwort
		if err := dienst("hometaste", map[string]bool{"an": true}, &a); err != nil || !a.Ok {
			i := a.Fehler
			if err != nil {
				i = err.Error()
			}
			b.plus("Home-Taste auf LG Hub", false, i)
		} else {
			b.plus("Home-Taste auf LG Hub", true, "")
		}
	}
	shell(`luna-send -w 8000 -n 1 luna://com.webos.applicationManager/launch '{"id":"de.lagzero.lghub"}'`)
	b.plus("LG Hub gestartet", true, "")
	b.Ok, b.Fazit = true, "Fertig. Auf dem Fernseher läuft jetzt der LG Hub."
	return b
}

func zurück(weg bool) Bericht {
	var b Bericht
	art := "nur"
	if weg {
		art = "alles"
	}
	// Das Skript vorher kopieren, weil es seine eigene App löscht
	o, _ := lauf("cp "+app+"/dienst/weg.sh /tmp/lghub-weg.sh && sh /tmp/lghub-weg.sh "+art+" </dev/null; rm -f /tmp/lghub-weg.sh", nil, 60*time.Second)
	gut := strings.Contains(string(o), "OK zurueckgestellt")
	b.plus("Home-Taste wie vorher", gut, "")
	b.plus("Autostart entfernt", gut, "")
	if weg {
		b.plus("LG Hub und seine Daten entfernt", gut, "")
	}
	shell(`luna-send -w 8000 -n 1 luna://com.webos.applicationManager/launch '{"id":"com.webos.app.home"}'`)
	b.Ok = gut
	if gut {
		b.Fazit = "Der Fernseher ist wieder wie vorher. Der LG-Startbildschirm war die ganze Zeit da."
	} else {
		b.Fazit = "Nicht alles hat geklappt: " + strings.TrimSpace(string(o))
	}
	return b
}

var tasten = map[string]int{"hoch": 103, "runter": 108, "links": 105, "rechts": 106, "ok": 28, "zurueck": 412, "lauter": 115, "leiser": 114, "stumm": 113, "rot": 398, "gruen": 399, "gelb": 400, "blau": 401, "info": 358, "kplus": 402, "kminus": 403, "play": 207, "pause": 119, "zahn": 139, "liste": 395, "suche": 217,
	"z1": 2, "z2": 3, "z3": 4, "z4": 5, "z5": 6, "z6": 7, "z7": 8, "z8": 9, "z9": 10, "z0": 11}

// Eine offene Leitung für die Fernbedienung, damit jede Taste sofort ankommt
var leitung struct {
	sync.Mutex
	c *ssh.Client
	r io.WriteCloser
}

const tippe = `python -u -c 'import struct,time,os,sys
f=os.open("/dev/input/event1",os.O_WRONLY)
def e(t,c,v): n=time.time(); os.write(f,struct.pack("llHHi",int(n),int((n%1)*1e6),t,c,v))
while 1:
  z=sys.stdin.readline()
  if not z: break
  k=int(z); e(1,k,1);e(0,0,0);time.sleep(.045);e(1,k,0);e(0,0,0)'`

func tippeTv(k int) error {
	leitung.Lock()
	defer leitung.Unlock()
	for n := 0; ; n++ {
		if leitung.r == nil {
			c, err := tv()
			if err != nil {
				return err
			}
			s, err := c.NewSession()
			if err != nil {
				return errors.New("Die Verbindung ist abgebrochen")
			}
			r, _ := s.StdinPipe()
			if err := s.Start(tippe); err != nil {
				return errors.New("Die Fernbedienung ließ sich nicht verbinden")
			}
			leitung.c, leitung.r = c, r
		}
		mu.Lock()
		gleich := klient == leitung.c
		mu.Unlock()
		if gleich {
			if _, err := fmt.Fprintf(leitung.r, "%d\n", k); err == nil {
				return nil
			}
		}
		leitung.r.Close()
		leitung.r = nil
		if n > 0 {
			return errors.New("Der Fernseher antwortet nicht")
		}
	}
}

func taste(n string) error {
	if id, ok := strings.CutPrefix(n, "app:"); ok {
		var a Antwort
		if err := tvApi("start", M{"id": id}, &a); err != nil {
			return err
		}
		if !a.Ok {
			return errors.New(a.Fehler)
		}
		return nil
	}
	switch n {
	case "home":
		_, err := shell(`luna-send -w 8000 -n 1 luna://com.webos.applicationManager/launch '{"id":"de.lagzero.lghub"}'`)
		return err
	case "quelle":
		_, err := shell(`luna-send -w 4000 -n 1 luna://com.webos.surfacemanager/showInputPicker '{}'`)
		return err
	case "ein":
		mu.Lock()
		ip := merk.Ip
		mu.Unlock()
		if !offen(ip, "22", 1500*time.Millisecond) {
			return wecken()
		}
		return tippeTv(116)
	}
	k, ok := tasten[n]
	if !ok {
		return errors.New("Unbekannte Taste")
	}
	return tippeTv(k)
}

func zeiger(p map[string]string) error {
	x, _ := strconv.Atoi(p["x"])
	y, _ := strconv.Atoi(p["y"])
	var a Antwort
	if err := tvApi("zeiger", M{"x": x, "y": y, "k": p["k"] == "ja"}, &a); err != nil {
		if strings.Contains(err.Error(), "404") {
			return errors.New("Für den Zeiger bitte im Menü „LG Hub aktualisieren“ anklicken.")
		}
		return err
	}
	if !a.Ok {
		return errors.New(a.Fehler)
	}
	return nil
}

func bild() ([]byte, error) {
	return lauf(`F=/tmp/lghub-bild.jpg; luna-send -w 6000 -n 1 luna://com.webos.service.capture/executeOneShot '{"path":"/tmp/lghub-bild.jpg","method":"DISPLAY","format":"JPG","width":960,"height":540}' </dev/null >/dev/null; cat $F; rm -f $F`, nil, 12*time.Second)
}

func prüfbericht() (string, error) {
	o, err := lauf(`echo "== System"; cat /var/run/nyx/os_info.json; uptime; free -m; df -h /media/developer | tail -1; echo "== Dienst"; tail -60 `+daten+`/dienst.log; ps -ef | grep hubd.js | grep -v grep; echo "== Autostart"; ls -la /var/lib/webosbrew/init.d; ls /var/luna/preferences | grep webosbrew; echo "== Tasten"; cat /home/root/.config/lginputhook/keybinds.json; echo; echo "== Hosts"; tail -5 /etc/hosts; echo "== Apps"; ls /media/developer/apps/usr/palm/applications /media/cryptofs/apps/usr/palm/applications`, nil, 30*time.Second)
	if err != nil && len(o) == 0 {
		return "", err
	}
	h, _ := os.UserHomeDir()
	d := filepath.Join(h, "Desktop")
	if s, err := os.Stat(d); err != nil || !s.IsDir() {
		d = ordner()
	}
	p := filepath.Join(d, "LG Hub Pruefbericht "+time.Now().Format("2006-01-02 1504")+".txt")
	return p, os.WriteFile(p, append([]byte("LAGZERO LG Hub Studio "+version+"\r\n"), o...), 0o600)
}

// ---------- Oberfläche ----------

type M = map[string]any

func stand() M {
	mu.Lock()
	ip, name := merk.Ip, merk.Name
	mu.Unlock()
	if ip == "" || !offen(ip, "22", 1200*time.Millisecond) {
		return M{"verbunden": false, "bekannt": ip != "", "name": name}
	}
	o, err := shell("grep -oE '\"version\": *\"[^\"]*\"' " + app + "/appinfo.json 2>/dev/null; echo -; ls /var/luna/preferences | grep webosbrew")
	if err != nil && o == "" {
		return M{"verbunden": false, "bekannt": true, "name": name}
	}
	r := M{"verbunden": true, "bekannt": true, "name": name, "neu": version, "sperre": strings.Contains(o, "webosbrew_block_updates"), "telnet": !strings.Contains(o, "webosbrew_telnet_disabled")}
	if m := regexp.MustCompile(`"version": *"([^"]+)"`).FindStringSubmatch(o); m != nil {
		r["hub"] = m[1]
	}
	return r
}

func aufgabe(n string, p map[string]string) (any, error) {
	switch n {
	case "stand":
		return stand(), nil
	case "suche":
		return M{"liste": suche()}, nil
	case "verbinden":
		return M{}, verbinde(p["id"])
	case "wecken":
		if err := wecken(); err != nil {
			return nil, err
		}
		mu.Lock()
		ip := merk.Ip
		mu.Unlock()
		for i := 0; i < 20; i++ {
			if offen(ip, "22", time.Second) {
				return M{}, nil
			}
			if i%5 == 4 {
				wecken()
			}
			time.Sleep(500 * time.Millisecond)
		}
		return nil, errors.New("Der Fernseher ist nicht aufgewacht. War er länger ganz vom Strom, bitte einmal mit der Fernbedienung einschalten.")
	case "installieren":
		return installieren(), nil
	case "zurueck":
		return zurück(p["weg"] == "ja"), nil
	case "sender":
		k, err := shell("cat " + daten + "/schluessel")
		if err != nil || len(k) != 24 {
			return nil, errors.New("Bitte zuerst „LG Hub installieren“ ausführen.")
		}
		mu.Lock()
		defer mu.Unlock()
		return M{"url": "http://" + merk.Ip + ":8780/h/" + k + "/"}, nil
	case "schalter":
		var d struct {
			Konf Konf `json:"konf"`
		}
		var st struct {
			An bool `json:"an"`
		}
		if err := dienst("daten", nil, &d); err != nil {
			return nil, err
		}
		st.An = true
		_ = dienst("starttonlies", nil, &st)
		return M{"d": &d, "startton": st.An}, nil
	case "setzen":
		var a Antwort
		an := p["an"] == "ja"
		switch p["name"] {
		case "hometaste", "autostart", "startton":
			if err := dienst(p["name"], map[string]bool{"an": an}, &a); err != nil {
				return nil, err
			}
		case "begklang":
			kl := "aus"
			if an {
				kl = "normal"
			}
			if err := dienst("speichern", map[string]any{"begruessung": map[string]string{"klang": kl}}, &a); err != nil {
				return nil, err
			}
		default:
			return nil, errors.New("Unbekannt")
		}
		if !a.Ok {
			return nil, errors.New(a.Fehler)
		}
		return M{}, nil
	case "tasten":
		var t any
		if err := dienst("tastenlies", nil, &t); err != nil {
			return nil, err
		}
		var d struct {
			Apps []struct {
				ID   string `json:"id"`
				Name string `json:"name"`
			} `json:"apps"`
		}
		if err := dienst("daten", nil, &d); err != nil {
			return nil, err
		}
		return M{"t": t, "apps": d.Apps}, nil
	case "tastesetzen":
		var x any
		return M{"r": &x}, dienst("tastesetzen", map[string]string{"code": p["code"], "ziel": p["ziel"]}, &x)
	case "tastenzurueck":
		var x any
		return M{"r": &x}, dienst("tastenzurueck", map[string]string{}, &x)
	case "tastelernen":
		var x any
		return M{"r": &x}, dienst("tastelernen", map[string]string{"id": p["id"]}, &x)
	case "updates":
		var x any
		return M{"u": &x}, dienst("updates", nil, &x)
	case "updatesstart":
		return M{}, dienst("updatesstart", M{}, nil)
	case "taste":
		return M{}, taste(p["t"])
	case "zeiger":
		return M{}, zeiger(p)
	case "bericht":
		f, err := prüfbericht()
		return M{"pfad": f}, err
	case "puls":
		return M{}, nil
	}
	if strings.HasPrefix(n, "emu") {
		return emuBefehl(n, p)
	}
	return nil, errors.New("Unbekannt")
}

func main() {
	b, _ := os.ReadFile(merkDatei())
	json.Unmarshal(b, &merk)
	if err := packeAus(); err != nil {
		os.Exit(2)
	}
	ladeEmu()
	go emuWächter()
	z := make([]byte, 16)
	rand.Read(z)
	token = hex.EncodeToString(z)
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		os.Exit(1)
	}
	host := l.Addr().String()
	gut := func(r *http.Request) bool { return r.Host == host }
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if !gut(r) {
			http.Error(w, "", 403)
			return
		}
		if r.URL.Path == "/logo.png" {
			f, _ := web.ReadFile("web/logo.png")
			w.Header().Set("Content-Type", "image/png")
			w.Write(f)
			return
		}
		if r.URL.Path == "/fernbedienung.webp" {
			f, _ := web.ReadFile("web/fernbedienung.webp")
			w.Header().Set("Content-Type", "image/webp")
			w.Write(f)
			return
		}
		if rest, ok := strings.CutPrefix(r.URL.Path, "/e/"+token+"/"); ok {
			emuHttp(w, r, rest)
			return
		}
		seite := map[string]string{"/": "web/index.html", "/emulator": "web/emulator.html"}[r.URL.Path]
		if seite == "" || r.URL.Query().Get("t") != token {
			http.NotFound(w, r)
			return
		}
		f, _ := web.ReadFile(seite)
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		io.WriteString(w, strings.NewReplacer("%%TOKEN%%", token, "%%VERSION%%", version).Replace(string(f)))
	})
	mux.HandleFunc("/bild", func(w http.ResponseWriter, r *http.Request) {
		if !gut(r) || r.URL.Query().Get("t") != token {
			http.Error(w, "", 403)
			return
		}
		letzter = time.Now()
		o, err := bild()
		if err != nil || len(o) < 1000 {
			http.Error(w, "", 503)
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(o)
	})
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		if !gut(r) || r.Method != "POST" || r.Header.Get("X-Token") != token {
			http.Error(w, "", 403)
			return
		}
		letzter = time.Now()
		p := map[string]string{}
		json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&p)
		o, err := aufgabe(strings.TrimPrefix(r.URL.Path, "/api/"), p)
		letzter = time.Now()
		w.Header().Set("Content-Type", "application/json")
		if err != nil {
			o = M{"fehler": err.Error()}
		}
		json.NewEncoder(w).Encode(o)
	})
	go http.Serve(l, mux)
	u := "http://" + host + "/?t=" + token
	if len(os.Args) > 1 && os.Args[1] == "emulator" { // Verknüpfung „LAGZERO LG Hub Emulator“
		u = "http://" + host + "/emulator?t=" + token
	}
	if os.Getenv("LAGZERO_TEST") != "" {
		fmt.Println(u)
	} else {
		öffne(u)
	}
	// Fenster zu: Programm beendet sich von selbst
	for {
		time.Sleep(10 * time.Second)
		if time.Since(letzter) > 100*time.Second {
			return
		}
	}
}
