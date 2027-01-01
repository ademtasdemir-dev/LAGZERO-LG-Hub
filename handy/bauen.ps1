# Baut die Handy-App nach "ausgabe". Noetig: Android Studio mit SDK. Der Signaturschluessel liegt absichtlich ausserhalb des Repos.
$ErrorActionPreference = 'Stop'; $h = $PSScriptRoot; $aus = Join-Path (Split-Path $h) 'ausgabe'; $t = Join-Path $env:TEMP 'lg-fernbedienung-bau'
$sdk = "$env:LOCALAPPDATA\Android\Sdk"; $env:JAVA_HOME = 'C:\Program Files\Android\Android Studio\jbr'; $env:Path = "$env:JAVA_HOME\bin;$env:Path"
$bt = (Get-ChildItem "$sdk\build-tools" | Sort-Object Name | Select-Object -Last 1).FullName; $jar = (Get-ChildItem "$sdk\platforms" | Sort-Object Name | Select-Object -Last 1).FullName + '\android.jar'
$key = Join-Path (Split-Path (Split-Path $h)) 'Signaturschluessel LG Fernbedienung'
if (-not (Test-Path "$key\schluessel.jks")) {
  New-Item -ItemType Directory -Force $key | Out-Null; $b = New-Object byte[] 18; [Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($b); $pw = [Convert]::ToBase64String($b) -replace '[+/=]', 'x'
  [IO.File]::WriteAllText("$key\passwort.txt", $pw)
  keytool -genkeypair -keystore "$key\schluessel.jks" -storepass:file "$key\passwort.txt" -alias fern -keyalg RSA -keysize 3072 -validity 20000 -dname 'CN=LAGZERO LG Fernbedienung'; if ($LASTEXITCODE) { throw 'Schluessel' }
}
if (Test-Path $t) { Remove-Item $t -Recurse -Force }; New-Item -ItemType Directory -Force "$t\gen", "$t\cls", "$t\dex" | Out-Null
function Lauf($was) { if ($LASTEXITCODE) { throw $was } }
& "$bt\aapt2.exe" compile --dir "$h\res" -o "$t\res.zip"; Lauf 'aapt2 compile'
& "$bt\aapt2.exe" link -o "$t\roh.apk" -I $jar --manifest "$h\AndroidManifest.xml" -A "$h\assets" --java "$t\gen" --auto-add-overlay "$t\res.zip"; Lauf 'aapt2 link'
$q = Get-ChildItem "$h\src", "$t\gen" -Recurse -Filter *.java | ForEach-Object FullName
javac -encoding UTF-8 --release 11 -Xlint:-options -nowarn -cp $jar -d "$t\cls" $q; Lauf 'javac'
Push-Location $t; jar cf cls.jar -C cls .; & "$bt\d8.bat" --release --min-api 26 --lib $jar --output dex cls.jar; $e = $LASTEXITCODE; Pop-Location; if ($e) { throw 'd8' }
Push-Location "$t\dex"; jar uf0 ..\roh.apk classes.dex; $e = $LASTEXITCODE; Pop-Location; if ($e) { throw 'packen' }
& "$bt\zipalign.exe" -f -p 4 "$t\roh.apk" "$t\glatt.apk"; Lauf 'zipalign'
$z = "$aus\LAGZERO LG Fernbedienung.apk"; & "$bt\apksigner.bat" sign --ks "$key\schluessel.jks" --ks-pass "file:$key\passwort.txt" --v4-signing-enabled false --out $z "$t\glatt.apk"; Lauf 'signieren'
& "$bt\apksigner.bat" verify --verbose $z | Select-Object -First 5; Remove-Item $t -Recurse -Force; '{0:N0}  {1}' -f (Get-Item $z).Length, $z