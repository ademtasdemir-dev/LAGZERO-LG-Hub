package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

// Öffnet das Studio als eigenes Fenster ohne Adressleiste. Ohne Chrome und Edge geht der normale Browser auf.
func öffne(u string) {
	for _, p := range []string{
		filepath.Join(os.Getenv("ProgramFiles"), `Google\Chrome\Application\chrome.exe`), filepath.Join(os.Getenv("ProgramFiles(x86)"), `Google\Chrome\Application\chrome.exe`), filepath.Join(os.Getenv("LocalAppData"), `Google\Chrome\Application\chrome.exe`),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), `Microsoft\Edge\Application\msedge.exe`), filepath.Join(os.Getenv("ProgramFiles"), `Microsoft\Edge\Application\msedge.exe`)} {
		if _, err := os.Stat(p); err == nil {
			if exec.Command(p, "--app="+u, "--window-size=1420,900").Start() == nil {
				return
			}
		}
	}
	c := exec.Command("rundll32", "url.dll,FileProtocolHandler", u)
	c.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	c.Start()
}
