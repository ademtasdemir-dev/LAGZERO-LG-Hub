# Baut App, Studio und Installer nach "ausgabe". Nötig: Node, Go, NSIS. Aufruf: Rechtsklick, "Mit PowerShell ausführen".
$ErrorActionPreference = 'Stop'; $h = $PSScriptRoot; $a = "$h\ausgabe"; New-Item -ItemType Directory -Force $a | Out-Null
if (-not (Test-Path "$h\werkzeuge\node_modules\.bin\ares-package.cmd")) { throw 'Die webOS-CLI fehlt. Im Ordner "werkzeuge" einmal "npm install" ausführen.' }
Get-ChildItem $a -Filter 'de.lagzero.lghub_*.ipk' | Remove-Item
if (Test-Path "$h\hub\schluessel.js") { Remove-Item "$h\hub\schluessel.js" }
$r = & "$h\werkzeuge\node_modules\.bin\ares-package.cmd" "$h\hub" -o $a -n 2>&1 | Out-String
$ipk = Get-ChildItem $a -Filter 'de.lagzero.lghub_*.ipk' | Select-Object -First 1; if (-not $ipk) { throw $r }
Copy-Item $ipk.FullName "$h\studio\hub.ipk" -Force
Push-Location "$h\studio"; $env:GOOS = 'windows'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
go build -mod=vendor -trimpath -ldflags '-s -w -H windowsgui' -o "$a\LAGZERO LG Hub Studio.exe" .; $ok = $LASTEXITCODE; Pop-Location; if ($ok) { throw 'Das Studio ließ sich nicht bauen.' }
# Anleitung: Bilder fest einbauen, damit die Datei allein funktioniert
$q = [IO.File]::ReadAllText("$h\docs\Anleitung.quelle.html"); $q = [regex]::Replace($q, 'src="((?:bilder/)?[\w.-]+\.(jpg|png))"', { param($m) 'src="data:image/' + $m.Groups[2].Value.Replace('jpg', 'jpeg') + ';base64,' + [Convert]::ToBase64String([IO.File]::ReadAllBytes("$h\docs\" + $m.Groups[1].Value.Replace('/', '\'))) + '"' })
[IO.File]::WriteAllText("$h\docs\Anleitung.html", $q, (New-Object Text.UTF8Encoding($false))); Copy-Item "$h\docs\Anleitung.html" $a -Force
$nsis = 'C:\Program Files (x86)\NSIS\makensis.exe'; Push-Location "$h\installer"; & $nsis -V2 "-DPAKET=$a" "-DAUSGABE=$a\LAGZERO LG Hub Installer.exe" installer.nsi; $ok = $LASTEXITCODE; Pop-Location; if ($ok) { throw 'Der Installer ließ sich nicht bauen.' }
Get-ChildItem $a -File | ForEach-Object { '{0,12:N0}  {1}' -f $_.Length, $_.Name }
