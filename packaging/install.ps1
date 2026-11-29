# Valtopo agent installer (Windows, elevated PowerShell).
#
#   & ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX    # asks for the Token Secret
#   & ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1)))    # standalone: no Valtopo connection
#
# The Token Secret is never needed on the command line: with -TokenId alone the script asks for it (input hidden), or
# it reads $env:VALTOPO_TOKEN_SECRET (unattended installs: set it from your secret store). -TokenSecret still works as
# a fallback, but the command line ends up in the PowerShell history (PSReadLine) and in script block logs.
#
# Running the script again upgrades the binary (the service is stopped for the copy) and keeps the enrollment, the
# administrator password and the settings.
#
# Downloads the matching archive, verifies its SHA-256 checksum and cosign signature (and stops if that fails),
# installs the binary under "C:\Program Files\Valtopo\Agent" and runs "valtopo-agent install". The service runs as
# the "NT SERVICE\ValtopoAgent" virtual account, not as an administrator. With a token (Token ID and Token Secret)
# the agent also connects to Valtopo; the server accepts the token only from the IP addresses allowed on it in the
# panel.
#
# Environment variables: VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET (instead of -TokenId / -TokenSecret),
# VALTOPO_AGENT_VERSION (e.g. v1.0.0), VALTOPO_SKIP_SIGNATURE=1 (when cosign is missing; not
# recommended), VALTOPO_LANG (en, tr, de, fr, es; defaults to the Windows display language).
param(
  [string]$TokenId = $(if ($env:VALTOPO_TOKEN_ID) { $env:VALTOPO_TOKEN_ID } else { "" }),
  [string]$TokenSecret = $(if ($env:VALTOPO_TOKEN_SECRET) { $env:VALTOPO_TOKEN_SECRET } else { "" }),
  [string]$Version = $(if ($env:VALTOPO_AGENT_VERSION) { $env:VALTOPO_AGENT_VERSION } else { "latest" })
)
$ErrorActionPreference = "Stop"
$ProgressPreference = "SilentlyContinue"

# Output language; the agent binary picks the same one.
$lang = if ($env:VALTOPO_LANG) { $env:VALTOPO_LANG.Substring(0, 2).ToLower() } else { (Get-UICulture).TwoLetterISOLanguageName }
if (@("tr", "de", "fr", "es") -notcontains $lang) { $lang = "en" }
$env:VALTOPO_LANG = $lang

$messages = @{
  needAdmin       = @{ en = "Run this script from an elevated PowerShell."; tr = "Bu betiği yönetici PowerShell ile çalıştırın."; de = "Führen Sie dieses Skript in einer PowerShell als Administrator aus."; fr = "Exécutez ce script dans un PowerShell administrateur."; es = "Ejecute este script en un PowerShell como administrador." }
  tokenPair       = @{ en = "Give both the Token ID and the Token Secret (-TokenId and -TokenSecret)."; tr = "Token ID ile Token Secret birlikte verilmelidir (-TokenId ve -TokenSecret)."; de = "Token-ID und Token-Secret müssen zusammen angegeben werden (-TokenId und -TokenSecret)."; fr = "Indiquez à la fois le Token ID et le Token Secret (-TokenId et -TokenSecret)."; es = "Indique a la vez el Token ID y el Token Secret (-TokenId y -TokenSecret)." }
  tokenIdFormat   = @{ en = "The Token ID must start with 'vt_id_'."; tr = "Token ID 'vt_id_' ile başlamalıdır."; de = "Die Token-ID muss mit 'vt_id_' beginnen."; fr = "Le Token ID doit commencer par 'vt_id_'."; es = "El Token ID debe empezar por 'vt_id_'." }
  tokenSecretFormat = @{ en = "The Token Secret must start with 'vt_sec_'."; tr = "Token Secret 'vt_sec_' ile başlamalıdır."; de = "Das Token-Secret muss mit 'vt_sec_' beginnen."; fr = "Le Token Secret doit commencer par 'vt_sec_'."; es = "El Token Secret debe empezar por 'vt_sec_'." }
  unsupportedArch = @{ en = "Unsupported architecture: {0}"; tr = "Desteklenmeyen mimari: {0}"; de = "Nicht unterstützte Architektur: {0}"; fr = "Architecture non prise en charge : {0}"; es = "Arquitectura no compatible: {0}" }
  downloading     = @{ en = "Downloading: {0} ({1})"; tr = "İndiriliyor: {0} ({1})"; de = "Wird heruntergeladen: {0} ({1})"; fr = "Téléchargement : {0} ({1})"; es = "Descargando: {0} ({1})" }
  verifySignature = @{ en = "Verifying the signature (cosign)"; tr = "İmza doğrulanıyor (cosign)"; de = "Signatur wird geprüft (cosign)"; fr = "Vérification de la signature (cosign)"; es = "Verificando la firma (cosign)" }
  signatureFailed = @{ en = "Signature verification failed; installation stopped."; tr = "İmza doğrulanamadı; kurulum durduruldu."; de = "Signatur ungültig; Installation abgebrochen."; fr = "Signature invalide ; installation arrêtée."; es = "Firma no válida; instalación detenida." }
  signatureSkipped = @{ en = "cosign not found; signature check skipped with VALTOPO_SKIP_SIGNATURE=1"; tr = "cosign bulunamadı; imza doğrulaması VALTOPO_SKIP_SIGNATURE=1 ile atlandı"; de = "cosign fehlt; Signaturprüfung mit VALTOPO_SKIP_SIGNATURE=1 übersprungen"; fr = "cosign absent ; vérification ignorée avec VALTOPO_SKIP_SIGNATURE=1"; es = "falta cosign; verificación omitida con VALTOPO_SKIP_SIGNATURE=1" }
  needCosign      = @{ en = "cosign not found. Install it (winget install sigstore.cosign) or accept the risk with VALTOPO_SKIP_SIGNATURE=1"; tr = "cosign bulunamadı. Kurun (winget install sigstore.cosign) veya riski kabul ederek VALTOPO_SKIP_SIGNATURE=1 verin"; de = "cosign nicht gefunden. Installieren (winget install sigstore.cosign) oder auf eigenes Risiko VALTOPO_SKIP_SIGNATURE=1 setzen"; fr = "cosign introuvable. Installez-le (winget install sigstore.cosign) ou, à vos risques, définissez VALTOPO_SKIP_SIGNATURE=1"; es = "no se encontró cosign. Instálelo (winget install sigstore.cosign) o, asumiendo el riesgo, defina VALTOPO_SKIP_SIGNATURE=1" }
  verifyChecksum  = @{ en = "Verifying SHA-256"; tr = "SHA-256 doğrulanıyor"; de = "SHA-256 wird geprüft"; fr = "Vérification du SHA-256"; es = "Verificando SHA-256" }
  checksumMissing = @{ en = "{0} is not listed in checksums.txt"; tr = "checksums.txt içinde {0} yok"; de = "{0} fehlt in checksums.txt"; fr = "{0} absent de checksums.txt"; es = "{0} no está en checksums.txt" }
  checksumFailed  = @{ en = "SHA-256 mismatch; installation stopped."; tr = "SHA-256 uyuşmuyor; kurulum durduruldu."; de = "SHA-256 stimmt nicht; Installation abgebrochen."; fr = "SHA-256 incorrect ; installation arrêtée."; es = "SHA-256 no coincide; instalación detenida." }
  installBinary   = @{ en = "Installing the binary: {0}"; tr = "Binary kuruluyor: {0}"; de = "Programm wird installiert: {0}"; fr = "Installation du binaire : {0}"; es = "Instalando el binario: {0}" }
  enroll          = @{ en = "Installing the service"; tr = "Servis kuruluyor"; de = "Dienst wird installiert"; fr = "Installation du service"; es = "Instalando el servicio" }
  askSecret       = @{ en = "Token Secret (input hidden)"; tr = "Token Secret (yazdıklarınız görünmez)"; de = "Token-Secret (Eingabe unsichtbar)"; fr = "Token Secret (saisie masquée)"; es = "Token Secret (no se muestra al escribir)" }
  secretOnCommandLine = @{ en = "-TokenSecret puts the secret in the PowerShell history; give only -TokenId (the script asks for the secret) or use `$env:VALTOPO_TOKEN_SECRET instead."; tr = "-TokenSecret sırrı PowerShell geçmişine yazar; bunun yerine yalnızca -TokenId verin (betik sırrı sorar) veya `$env:VALTOPO_TOKEN_SECRET kullanın."; de = "-TokenSecret schreibt das Secret in den PowerShell-Verlauf; geben Sie besser nur -TokenId an (das Skript fragt nach dem Secret) oder nutzen Sie `$env:VALTOPO_TOKEN_SECRET."; fr = "-TokenSecret inscrit le secret dans l'historique PowerShell ; indiquez plutôt -TokenId seul (le script demande le secret) ou utilisez `$env:VALTOPO_TOKEN_SECRET."; es = "-TokenSecret deja el secreto en el historial de PowerShell; indique solo -TokenId (el script pide el secreto) o use `$env:VALTOPO_TOKEN_SECRET." }
  stopService     = @{ en = "Stopping the running service for the upgrade"; tr = "Güncelleme için çalışan servis durduruluyor"; de = "Laufender Dienst wird für das Update angehalten"; fr = "Arrêt du service en cours pour la mise à jour"; es = "Deteniendo el servicio en ejecución para la actualización" }
  installFailed   = @{ en = "Installation failed."; tr = "Kurulum başarısız."; de = "Installation fehlgeschlagen."; fr = "Échec de l'installation."; es = "La instalación falló." }
}

function Msg($key, [object[]]$values = @()) { $messages[$key][$lang] -f $values }
function Step($key, [object[]]$values = @()) { Write-Host "→ $(Msg $key $values)" }
# Fail prints the message and stops. Run as a script block (the "irm" one-liner above), "exit" would close the whole
# PowerShell window and take the message with it, so the error is thrown there; run as a file it exits with code 1.
function Fail($key, [object[]]$values = @()) {
  $text = "✖ $(Msg $key $values)"
  if ($PSCommandPath) { Write-Host $text -ForegroundColor Red; exit 1 }
  throw $text
}

$principal = New-Object Security.Principal.WindowsPrincipal([Security.Principal.WindowsIdentity]::GetCurrent())
if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) { Fail needAdmin }
if ($PSBoundParameters.ContainsKey("TokenSecret")) { Write-Warning (Msg secretOnCommandLine) }
$TokenId = $TokenId.Trim()
# Token ID without a secret: ask for it with hidden input, so it never lands in the history or a log.
if ($TokenId -and -not $TokenSecret) {
  $secure = Read-Host -AsSecureString (Msg askSecret)
  $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
  try { $TokenSecret = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr) } finally { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr) }
}
# Both token parts or neither (standalone). The binary checks them again; checking here stops before the download.
$TokenSecret = $TokenSecret.Trim()
if ($TokenId -or $TokenSecret) {
  if (-not ($TokenId -and $TokenSecret)) { Fail tokenPair }
  if (-not $TokenId.StartsWith("vt_id_") -or $TokenId.Length -le 6) { Fail tokenIdFormat }
  if (-not $TokenSecret.StartsWith("vt_sec_") -or $TokenSecret.Length -le 7) { Fail tokenSecretFormat }
}

switch ($env:PROCESSOR_ARCHITECTURE) {
  "AMD64" { $arch = "amd64" }
  "ARM64" { $arch = "arm64" }
  default { Fail unsupportedArch @($env:PROCESSOR_ARCHITECTURE) }
}
$repo = "https://github.com/sudoraft/valtopo-agent"
$download = if ($Version -eq "latest") { "$repo/releases/latest/download" } else { "$repo/releases/download/$Version" }
$archive = "valtopo-agent_windows_$arch.zip"
$work = Join-Path ([IO.Path]::GetTempPath()) ("valtopo-" + [Guid]::NewGuid())
New-Item -ItemType Directory -Path $work | Out-Null
# Only SYSTEM and Administrators get access to the work directory. Under the SYSTEM account (a deployment tool) the
# temporary folder is C:\Windows\Temp, where every user may create files: without this, a local user could swap the
# unpacked binary between the checksum verification and the copy. SIDs are language independent; icacls is called by
# its full path so a program planted earlier in PATH is never run elevated.
& (Join-Path $env:SystemRoot "System32\icacls.exe") $work /inheritance:r /grant:r "*S-1-5-18:(OI)(CI)F" /grant:r "*S-1-5-32-544:(OI)(CI)F" | Out-Null
if ($LASTEXITCODE -ne 0) { Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue; Fail installFailed }
# Windows PowerShell 5.1 may default to TLS 1.0/1.1: add TLS 1.2 without dropping what is already enabled (TLS 1.3).
[Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
$serviceName = "ValtopoAgent"
$wasRunning = $false

try {
  Step downloading @($archive, $Version)
  foreach ($file in @($archive, "checksums.txt", "checksums.txt.sig", "checksums.txt.pem")) {
    Invoke-WebRequest -UseBasicParsing -Uri "$download/$file" -OutFile (Join-Path $work $file)
  }

  Step verifySignature
  if (Get-Command cosign -ErrorAction SilentlyContinue) {
    & cosign verify-blob --certificate "$work\checksums.txt.pem" --signature "$work\checksums.txt.sig" `
      --certificate-identity-regexp '^https://github.com/sudoraft/valtopo-agent/\.github/workflows/release\.yml@refs/tags/v' `
      --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' "$work\checksums.txt" *> $null
    if ($LASTEXITCODE -ne 0) { Fail signatureFailed }
  } elseif ($env:VALTOPO_SKIP_SIGNATURE -eq "1") {
    Write-Warning (Msg signatureSkipped)
  } else {
    Fail needCosign
  }

  Step verifyChecksum
  $line = Get-Content "$work\checksums.txt" | Where-Object { $_ -match " $([regex]::Escape($archive))$" }
  if (-not $line) { Fail checksumMissing @($archive) }
  $expected = ($line -split "\s+")[0].ToLower()
  $actual = (Get-FileHash -Algorithm SHA256 "$work\$archive").Hash.ToLower()
  if ($expected -ne $actual) { Fail checksumFailed }

  $target = Join-Path $env:ProgramFiles "Valtopo\Agent"
  Step installBinary @($target)
  New-Item -ItemType Directory -Force -Path $target | Out-Null
  Expand-Archive -Force -Path "$work\$archive" -DestinationPath $work
  # Windows locks the executable of a running service: stop it before the copy (upgrade). "valtopo-agent install"
  # starts it again; the finally block below restarts it if the script stops before that.
  $existing = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
  if ($existing -and $existing.Status -ne "Stopped") {
    Step stopService
    $wasRunning = $true
    Stop-Service -Name $serviceName -Force
    $existing.WaitForStatus("Stopped", [TimeSpan]::FromSeconds(30))
  }
  # The process can hold the file for a moment after the service reports "Stopped": retry briefly.
  for ($attempt = 1; ; $attempt++) {
    try { Copy-Item -Force "$work\valtopo-agent.exe" "$target\valtopo-agent.exe"; break }
    catch { if ($attempt -ge 10) { throw }; Start-Sleep -Milliseconds 500 }
  }

  Step enroll
  # The token parts are passed through the environment, not the command line, so they never show up in the process
  # list. On an existing enrollment "install" keeps it (and the administrator password) and restarts the service.
  $env:VALTOPO_TOKEN_ID = $TokenId
  $env:VALTOPO_TOKEN_SECRET = $TokenSecret
  & "$target\valtopo-agent.exe" install
  if ($LASTEXITCODE -ne 0) { Fail installFailed }
} finally {
  if ($wasRunning) {
    $current = Get-Service -Name $serviceName -ErrorAction SilentlyContinue
    if ($current -and $current.Status -ne "Running") { Start-Service -Name $serviceName -ErrorAction SilentlyContinue }
  }
  Remove-Item Env:VALTOPO_TOKEN_ID -ErrorAction SilentlyContinue
  Remove-Item Env:VALTOPO_TOKEN_SECRET -ErrorAction SilentlyContinue
  Remove-Item -Recurse -Force $work -ErrorAction SilentlyContinue
}
