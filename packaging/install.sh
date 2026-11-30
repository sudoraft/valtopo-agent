#!/bin/sh
# Valtopo agent installer (Linux / macOS).
#
#   curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX    # asks for the Token Secret
#   curl -fsSL https://get.valtopo.com/agent.sh | sudo sh            # standalone: no Valtopo connection
#
#   Unattended (the variables come from your secret store, not from a typed command line):
#   curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh
#
# The Token Secret is never needed on the command line: with --token-id alone the script asks for it on the terminal
# (input hidden), or it reads VALTOPO_TOKEN_SECRET. "--token-secret" still works as a fallback, but puts the secret in
# the process list, the shell history and sudo's log.
#
# Running the script again upgrades the binary and keeps the enrollment, the administrator password and the settings.
#
# What it does (every step is printed):
#   1. Detects the operating system and architecture and downloads the matching archive from GitHub releases.
#   2. Verifies the SHA-256 checksum and the cosign signature. If verification fails, installation stops. When cosign
#      is not installed, a pinned cosign release is downloaded for the check and deleted afterwards.
#   3. Creates an unprivileged system user (Linux: valtopo-agent, macOS: _valtopo).
#   4. Runs "valtopo-agent install": administrator password, service installation and start, and the connection to
#      Valtopo when a token (Token ID and Token Secret) is given. The connection is optional; it can be made or
#      removed later. The server accepts the token only from the IP addresses allowed on it in the panel.
#
# Environment variables:
#   VALTOPO_TOKEN_ID        Token ID (vt_id_…), instead of --token-id
#   VALTOPO_TOKEN_SECRET    Token Secret (vt_sec_…), instead of the prompt or --token-secret
#   VALTOPO_AGENT_VERSION   version to install (e.g. v1.0.0); latest by default
#   VALTOPO_SKIP_SIGNATURE  "1" skips the signature check (and the cosign download) when cosign is not installed;
#                           SHA-256 is still verified. Meant for hosts that cannot reach Sigstore; not recommended
#   VALTOPO_LANG            output language (en, tr, de, fr, es); defaults to the system locale
set -eu

REPO="https://github.com/sudoraft/valtopo-agent"
VERSION="${VALTOPO_AGENT_VERSION:-latest}"
TOKEN_ID="${VALTOPO_TOKEN_ID:-}"
TOKEN_SECRET="${VALTOPO_TOKEN_SECRET:-}"
# Release signatures must come from this repository's release workflow (cosign keyless, GitHub OIDC).
IDENTITY_REGEXP='^https://github.com/sudoraft/valtopo-agent/\.github/workflows/release\.yml@refs/tags/v'
ISSUER='https://token.actions.githubusercontent.com'
# Without an installed cosign, the script fetches this cosign release from Sigstore's GitHub releases and runs it only
# if its SHA-256 matches the value pinned in cosign_sha256 (taken from that release's cosign_checksums.txt). It is the
# version the release workflow signs with: bump it together with COSIGN_VERSION in .github/workflows/release.yml.
COSIGN_VERSION="v2.6.5"

# cosign_sha256 prints the pinned SHA-256 of the cosign binary for "<os>-<arch>"; it fails for other platforms.
cosign_sha256() {
  case "$1" in
    linux-amd64) printf '%s' c3b4f5410e608af03a5eb0aaac84a4313d8da131248e08ff1759ac70c79d1644 ;;
    linux-arm64) printf '%s' 426193b4c5da4d4d643e822f48fe0cc8a476ca1782a272704831f5a0cef716d7 ;;
    linux-arm) printf '%s' 5eeda8f80117783b03dcbaa7f74d0aeb52bd42218fa509274a0bf4c030802331 ;;
    darwin-amd64) printf '%s' 0f8a1a70c81de9740a2b62e91307ff396ce54e7dd80568d42411bb2d9d44269c ;;
    darwin-arm64) printf '%s' 4d41cc18f0563907c0c785b51db76e1d1af10db4422b605ba876b1758e1771ab ;;
    *) return 1 ;;
  esac
}

# sha256_of prints the SHA-256 of a file (sha256sum on Linux, shasum on macOS).
sha256_of() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  else
    shasum -a 256 "$1" | awk '{print $1}'
  fi
}

# Output language: VALTOPO_LANG, then the POSIX locale ("tr_TR.UTF-8" → "tr"), English otherwise. The agent binary
# picks the same language for its own output.
LANG_CODE="$(printf '%s' "${VALTOPO_LANG:-${LC_ALL:-${LC_MESSAGES:-${LANG:-en}}}}" | cut -c1-2 | tr '[:upper:]' '[:lower:]')"
case "$LANG_CODE" in tr|de|fr|es) ;; *) LANG_CODE="en" ;; esac
export VALTOPO_LANG="$LANG_CODE"

# msg prints a message in the output language; extra arguments fill %s placeholders.
msg() {
  key="$1"; shift
  case "$LANG_CODE:$key" in
    tr:needRoot) text="Bu betik root yetkisi ister (sudo ile çalıştırın)" ;;
    de:needRoot) text="Dieses Skript benötigt root-Rechte (mit sudo ausführen)" ;;
    fr:needRoot) text="Ce script nécessite les droits root (lancez-le avec sudo)" ;;
    es:needRoot) text="Este script necesita permisos de root (ejecútelo con sudo)" ;;
    *:needRoot) text="This script needs root (run it with sudo)" ;;
    tr:needCurl) text="curl gerekli" ;; de:needCurl) text="curl wird benötigt" ;; fr:needCurl) text="curl est requis" ;; es:needCurl) text="se necesita curl" ;;
    *:needCurl) text="curl is required" ;;
    tr:unknownOption) text="bilinmeyen seçenek: %s" ;; de:unknownOption) text="unbekannte Option: %s" ;; fr:unknownOption) text="option inconnue : %s" ;; es:unknownOption) text="opción desconocida: %s" ;;
    *:unknownOption) text="unknown option: %s" ;;
    tr:tokenPair) text="Token ID ile Token Secret birlikte verilmelidir (--token-id ile terminalden sorulan sır, VALTOPO_TOKEN_SECRET ya da --token-secret)" ;;
    de:tokenPair) text="Token-ID und Token-Secret müssen zusammen angegeben werden (--token-id plus Abfrage im Terminal, VALTOPO_TOKEN_SECRET oder --token-secret)" ;;
    fr:tokenPair) text="Indiquez à la fois le Token ID et le Token Secret (--token-id avec la saisie au terminal, VALTOPO_TOKEN_SECRET ou --token-secret)" ;;
    es:tokenPair) text="Indique a la vez el Token ID y el Token Secret (--token-id con la petición en el terminal, VALTOPO_TOKEN_SECRET o --token-secret)" ;;
    *:tokenPair) text="Give both the Token ID and the Token Secret (--token-id with the terminal prompt, VALTOPO_TOKEN_SECRET or --token-secret)" ;;
    tr:tokenIdFormat) text="Token ID 'vt_id_' ile başlamalıdır" ;; de:tokenIdFormat) text="Die Token-ID muss mit 'vt_id_' beginnen" ;; fr:tokenIdFormat) text="Le Token ID doit commencer par 'vt_id_'" ;; es:tokenIdFormat) text="El Token ID debe empezar por 'vt_id_'" ;;
    *:tokenIdFormat) text="The Token ID must start with 'vt_id_'" ;;
    tr:tokenSecretFormat) text="Token Secret 'vt_sec_' ile başlamalıdır" ;; de:tokenSecretFormat) text="Das Token-Secret muss mit 'vt_sec_' beginnen" ;; fr:tokenSecretFormat) text="Le Token Secret doit commencer par 'vt_sec_'" ;; es:tokenSecretFormat) text="El Token Secret debe empezar por 'vt_sec_'" ;;
    *:tokenSecretFormat) text="The Token Secret must start with 'vt_sec_'" ;;
    tr:unsupportedOs) text="desteklenmeyen işletim sistemi: %s" ;; de:unsupportedOs) text="nicht unterstütztes Betriebssystem: %s" ;; fr:unsupportedOs) text="système d'exploitation non pris en charge : %s" ;; es:unsupportedOs) text="sistema operativo no compatible: %s" ;;
    *:unsupportedOs) text="unsupported operating system: %s" ;;
    tr:unsupportedArch) text="desteklenmeyen mimari: %s" ;; de:unsupportedArch) text="nicht unterstützte Architektur: %s" ;; fr:unsupportedArch) text="architecture non prise en charge : %s" ;; es:unsupportedArch) text="arquitectura no compatible: %s" ;;
    *:unsupportedArch) text="unsupported architecture: %s" ;;
    tr:downloading) text="İndiriliyor: %s (%s)" ;; de:downloading) text="Wird heruntergeladen: %s (%s)" ;; fr:downloading) text="Téléchargement : %s (%s)" ;; es:downloading) text="Descargando: %s (%s)" ;;
    *:downloading) text="Downloading: %s (%s)" ;;
    tr:downloadFailed) text="%s indirilemedi" ;; de:downloadFailed) text="%s konnte nicht heruntergeladen werden" ;; fr:downloadFailed) text="impossible de télécharger %s" ;; es:downloadFailed) text="no se pudo descargar %s" ;;
    *:downloadFailed) text="could not download %s" ;;
    tr:verifySignature) text="İmza doğrulanıyor (cosign)" ;; de:verifySignature) text="Signatur wird geprüft (cosign)" ;; fr:verifySignature) text="Vérification de la signature (cosign)" ;; es:verifySignature) text="Verificando la firma (cosign)" ;;
    *:verifySignature) text="Verifying the signature (cosign)" ;;
    tr:signatureFailed) text="imza doğrulanamadı; kurulum durduruldu" ;; de:signatureFailed) text="Signatur ungültig; Installation abgebrochen" ;; fr:signatureFailed) text="signature invalide ; installation arrêtée" ;; es:signatureFailed) text="firma no válida; instalación detenida" ;;
    *:signatureFailed) text="signature verification failed; installation stopped" ;;
    tr:signatureSkipped) text="imza doğrulaması VALTOPO_SKIP_SIGNATURE=1 ile atlandı; yalnızca SHA-256 denetleniyor (önerilmez)" ;; de:signatureSkipped) text="Signaturprüfung mit VALTOPO_SKIP_SIGNATURE=1 übersprungen; nur SHA-256 wird geprüft (nicht empfohlen)" ;; fr:signatureSkipped) text="vérification de la signature ignorée avec VALTOPO_SKIP_SIGNATURE=1 ; seul le SHA-256 est vérifié (déconseillé)" ;; es:signatureSkipped) text="verificación de la firma omitida con VALTOPO_SKIP_SIGNATURE=1; solo se comprueba SHA-256 (no recomendado)" ;;
    *:signatureSkipped) text="signature check skipped with VALTOPO_SKIP_SIGNATURE=1; only SHA-256 is verified (not recommended)" ;;
    tr:downloadCosign) text="İmza doğrulayıcı indiriliyor: cosign %s (yaklaşık 140 MB; sisteme kurulmaz, doğrulamadan sonra silinir)" ;;
    de:downloadCosign) text="Signaturprüfer wird heruntergeladen: cosign %s (etwa 140 MB; wird nicht installiert und nach der Prüfung gelöscht)" ;;
    fr:downloadCosign) text="Téléchargement du vérificateur de signature : cosign %s (environ 140 Mo ; non installé, supprimé après la vérification)" ;;
    es:downloadCosign) text="Descargando el verificador de firmas: cosign %s (unos 140 MB; no se instala y se borra tras la verificación)" ;;
    *:downloadCosign) text="Downloading the signature verifier: cosign %s (about 140 MB; not installed, deleted after the check)" ;;
    tr:cosignChecksumFailed) text="indirilen cosign'ın SHA-256'sı beklenenle uyuşmuyor; kurulum durduruldu" ;; de:cosignChecksumFailed) text="SHA-256 des heruntergeladenen cosign stimmt nicht; Installation abgebrochen" ;; fr:cosignChecksumFailed) text="SHA-256 du cosign téléchargé incorrect ; installation arrêtée" ;; es:cosignChecksumFailed) text="el SHA-256 del cosign descargado no coincide; instalación detenida" ;;
    *:cosignChecksumFailed) text="SHA-256 of the downloaded cosign does not match; installation stopped" ;;
    tr:needCosign) text="bu platform için indirilebilir cosign yok; imzayı doğrulamak için cosign'ı kurun (https://docs.sigstore.dev/cosign/system_config/installation/) ve betiği yeniden çalıştırın ya da riski kabul ederek VALTOPO_SKIP_SIGNATURE=1 verin" ;;
    de:needCosign) text="für diese Plattform gibt es kein herunterladbares cosign; installieren Sie cosign (https://docs.sigstore.dev/cosign/system_config/installation/) und starten Sie das Skript erneut, oder setzen Sie auf eigenes Risiko VALTOPO_SKIP_SIGNATURE=1" ;;
    fr:needCosign) text="aucun cosign téléchargeable pour cette plateforme ; installez cosign (https://docs.sigstore.dev/cosign/system_config/installation/) puis relancez le script, ou, à vos risques, définissez VALTOPO_SKIP_SIGNATURE=1" ;;
    es:needCosign) text="no hay un cosign descargable para esta plataforma; instale cosign (https://docs.sigstore.dev/cosign/system_config/installation/) y vuelva a ejecutar el script o, asumiendo el riesgo, defina VALTOPO_SKIP_SIGNATURE=1" ;;
    *:needCosign) text="no downloadable cosign for this platform; install cosign (https://docs.sigstore.dev/cosign/system_config/installation/) and run the script again, or accept the risk with VALTOPO_SKIP_SIGNATURE=1" ;;
    tr:verifyChecksum) text="SHA-256 doğrulanıyor" ;; de:verifyChecksum) text="SHA-256 wird geprüft" ;; fr:verifyChecksum) text="Vérification du SHA-256" ;; es:verifyChecksum) text="Verificando SHA-256" ;;
    *:verifyChecksum) text="Verifying SHA-256" ;;
    tr:checksumMissing) text="checksums.txt içinde %s yok" ;; de:checksumMissing) text="%s fehlt in checksums.txt" ;; fr:checksumMissing) text="%s absent de checksums.txt" ;; es:checksumMissing) text="%s no está en checksums.txt" ;;
    *:checksumMissing) text="%s is not listed in checksums.txt" ;;
    tr:checksumFailed) text="SHA-256 uyuşmuyor; kurulum durduruldu" ;; de:checksumFailed) text="SHA-256 stimmt nicht; Installation abgebrochen" ;; fr:checksumFailed) text="SHA-256 incorrect ; installation arrêtée" ;; es:checksumFailed) text="SHA-256 no coincide; instalación detenida" ;;
    *:checksumFailed) text="SHA-256 mismatch; installation stopped" ;;
    tr:installBinary) text="Binary kuruluyor: %s" ;; de:installBinary) text="Programm wird installiert: %s" ;; fr:installBinary) text="Installation du binaire : %s" ;; es:installBinary) text="Instalando el binario: %s" ;;
    *:installBinary) text="Installing the binary: %s" ;;
    tr:createUser) text="Sistem kullanıcısı oluşturuluyor: %s" ;; de:createUser) text="Systembenutzer wird angelegt: %s" ;; fr:createUser) text="Création de l'utilisateur système : %s" ;; es:createUser) text="Creando el usuario del sistema: %s" ;;
    *:createUser) text="Creating the system user: %s" ;;
    tr:enroll) text="Servis kuruluyor" ;; de:enroll) text="Dienst wird installiert" ;; fr:enroll) text="Installation du service" ;; es:enroll) text="Instalando el servicio" ;;
    *:enroll) text="Installing the service" ;;
    tr:askSecret) text="Token Secret (yazdıklarınız görünmez): " ;; de:askSecret) text="Token-Secret (Eingabe unsichtbar): " ;; fr:askSecret) text="Token Secret (saisie masquée) : " ;; es:askSecret) text="Token Secret (no se muestra al escribir): " ;;
    *:askSecret) text="Token Secret (input hidden): " ;;
    tr:secretOnCommandLine) text="--token-secret sırrı süreç listesine, kabuk geçmişine ve sudo kaydına yazar; bunun yerine yalnızca --token-id verin (betik sırrı sorar) veya VALTOPO_TOKEN_SECRET kullanın" ;;
    de:secretOnCommandLine) text="--token-secret macht das Secret in der Prozessliste, im Shell-Verlauf und im sudo-Protokoll sichtbar; geben Sie besser nur --token-id an (das Skript fragt nach dem Secret) oder nutzen Sie VALTOPO_TOKEN_SECRET" ;;
    fr:secretOnCommandLine) text="--token-secret expose le secret dans la liste des processus, l'historique du shell et le journal sudo ; indiquez plutôt --token-id seul (le script demande le secret) ou utilisez VALTOPO_TOKEN_SECRET" ;;
    es:secretOnCommandLine) text="--token-secret deja el secreto en la lista de procesos, el historial del shell y el registro de sudo; indique solo --token-id (el script pide el secreto) o use VALTOPO_TOKEN_SECRET" ;;
    *:secretOnCommandLine) text="--token-secret puts the secret in the process list, the shell history and sudo's log; give only --token-id (the script asks for the secret) or use VALTOPO_TOKEN_SECRET instead" ;;
    tr:noFreeId) text="300-399 aralığında boş sistem kimliği yok" ;; de:noFreeId) text="keine freie System-ID zwischen 300 und 399" ;; fr:noFreeId) text="aucun identifiant système libre entre 300 et 399" ;; es:noFreeId) text="no hay ningún ID de sistema libre entre 300 y 399" ;;
    *:noFreeId) text="no free system ID between 300 and 399" ;;
    *) text="$key" ;;
  esac
  # The "x" prefix keeps a message that starts with "--" from being read as a printf option.
  # shellcheck disable=SC2059
  out="$(printf "x$text" "$@")"
  printf '%s' "${out#x}"
}

step() { printf '→ %s\n' "$(msg "$@")"; }
fail() { printf '✖ %s\n' "$(msg "$@")" >&2; exit 1; }

# Everything that acts is inside main, which is called on the last line: when the download of this script is cut
# short ("curl | sh"), the shell finds an unfinished function and runs nothing, instead of running half of the steps.
main() {
while [ $# -gt 0 ]; do
  case "$1" in
    --token-id) TOKEN_ID="${2:-}"; shift; [ $# -gt 0 ] && shift ;;
    --token-id=*) TOKEN_ID="${1#*=}"; shift ;;
    --token-secret) TOKEN_SECRET="${2:-}"; SECRET_FLAG=1; shift; [ $# -gt 0 ] && shift ;;
    --token-secret=*) TOKEN_SECRET="${1#*=}"; SECRET_FLAG=1; shift ;;
    --version) VERSION="${2:-}"; shift; [ $# -gt 0 ] && shift ;;
    *) fail unknownOption "$1" ;;
  esac
done
[ "${SECRET_FLAG:-0}" = "1" ] && printf '! %s\n' "$(msg secretOnCommandLine)" >&2

# Token ID without a secret: ask for the secret on the terminal with echo off, so it never appears in the process
# list or the shell history. The script itself arrives on stdin (curl | sh), hence /dev/tty.
if [ -n "$TOKEN_ID" ] && [ -z "$TOKEN_SECRET" ] && (: </dev/tty) 2>/dev/null; then
  printf '%s' "$(msg askSecret)" >/dev/tty
  trap 'stty echo </dev/tty 2>/dev/null; exit 130' INT TERM
  stty -echo </dev/tty 2>/dev/null || true
  IFS= read -r TOKEN_SECRET </dev/tty || TOKEN_SECRET=""
  stty echo </dev/tty 2>/dev/null || true
  trap - INT TERM
  printf '\n' >/dev/tty
  TOKEN_SECRET="$(printf '%s' "$TOKEN_SECRET" | tr -d '[:space:]')"
fi

# Both token parts or neither (standalone). The binary checks them again; checking here stops before the download.
if [ -n "$TOKEN_ID" ] || [ -n "$TOKEN_SECRET" ]; then
  [ -n "$TOKEN_ID" ] && [ -n "$TOKEN_SECRET" ] || fail tokenPair
  case "$TOKEN_ID" in vt_id_?*) ;; *) fail tokenIdFormat ;; esac
  case "$TOKEN_SECRET" in vt_sec_?*) ;; *) fail tokenSecretFormat ;; esac
fi

[ "$(id -u)" -eq 0 ] || fail needRoot
command -v curl >/dev/null 2>&1 || fail needCurl

OS="$(uname -s | tr '[:upper:]' '[:lower:]')"
case "$OS" in linux|darwin) ;; *) fail unsupportedOs "$OS" ;; esac
case "$(uname -m)" in
  x86_64|amd64) ARCH="amd64" ;;
  aarch64|arm64) ARCH="arm64" ;;
  armv7l|armv7) ARCH="armv7" ;;
  *) fail unsupportedArch "$(uname -m)" ;;
esac

if [ "$VERSION" = "latest" ]; then
  DOWNLOAD="$REPO/releases/latest/download"
else
  DOWNLOAD="$REPO/releases/download/$VERSION"
fi
ARCHIVE="valtopo-agent_${OS}_${ARCH}.tar.gz"
WORK="$(mktemp -d)"
trap 'rm -rf "$WORK"' EXIT

step downloading "$ARCHIVE" "$VERSION"
# HTTPS only, also for the redirects GitHub answers with (--proto alone does not cover them).
for file in "$ARCHIVE" checksums.txt checksums.txt.sig checksums.txt.pem; do
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -o "$WORK/$file" "$DOWNLOAD/$file" || fail downloadFailed "$file"
done

COSIGN=""
if command -v cosign >/dev/null 2>&1; then
  COSIGN="cosign"
elif [ "${VALTOPO_SKIP_SIGNATURE:-}" = "1" ]; then
  printf '! %s\n' "$(msg signatureSkipped)" >&2
else
  # No cosign on the host: fetch the pinned release into the work directory (removed on exit) and run it only if its
  # SHA-256 matches. Nothing is installed on the system.
  case "$ARCH" in armv7) COSIGN_ARCH="arm" ;; *) COSIGN_ARCH="$ARCH" ;; esac
  COSIGN_EXPECTED="$(cosign_sha256 "$OS-$COSIGN_ARCH")" || fail needCosign
  step downloadCosign "$COSIGN_VERSION"
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 -o "$WORK/cosign" \
    "https://github.com/sigstore/cosign/releases/download/$COSIGN_VERSION/cosign-$OS-$COSIGN_ARCH" \
    || fail downloadFailed "cosign-$OS-$COSIGN_ARCH"
  [ "$(sha256_of "$WORK/cosign")" = "$COSIGN_EXPECTED" ] || fail cosignChecksumFailed
  chmod 0700 "$WORK/cosign"
  COSIGN="$WORK/cosign"
fi
if [ -n "$COSIGN" ]; then
  step verifySignature
  # TUF_ROOT keeps Sigstore's trust root cache in the work directory instead of the (possibly sudo-inherited) home.
  # cosign's own message is shown on failure: it tells a bad signature from an unreachable Sigstore.
  if ! COSIGN_OUT="$(TUF_ROOT="$WORK/sigstore" "$COSIGN" verify-blob \
    --certificate "$WORK/checksums.txt.pem" --signature "$WORK/checksums.txt.sig" \
    --certificate-identity-regexp "$IDENTITY_REGEXP" --certificate-oidc-issuer "$ISSUER" \
    "$WORK/checksums.txt" 2>&1)"; then
    printf '%s\n' "$COSIGN_OUT" | tail -n 3 >&2
    fail signatureFailed
  fi
fi

step verifyChecksum
EXPECTED="$(grep " $ARCHIVE\$" "$WORK/checksums.txt" | awk '{print $1}')"
[ -n "$EXPECTED" ] || fail checksumMissing "$ARCHIVE"
[ "$EXPECTED" = "$(sha256_of "$WORK/$ARCHIVE")" ] || fail checksumFailed

step installBinary /usr/local/bin/valtopo-agent
tar -xzf "$WORK/$ARCHIVE" -C "$WORK" valtopo-agent
# Only when it is missing: "install -d -m" would also change the mode of an existing /usr/local/bin.
[ -d /usr/local/bin ] || install -d -m 0755 /usr/local/bin
# Copy next to the target and rename: replacing the file of a running service in place can fail ("text file busy")
# or leave a half-written binary; a rename swaps it atomically and the running process keeps the old one.
install -m 0755 "$WORK/valtopo-agent" /usr/local/bin/valtopo-agent.new
mv -f /usr/local/bin/valtopo-agent.new /usr/local/bin/valtopo-agent

if [ "$OS" = "linux" ]; then
  ACCOUNT="valtopo-agent"
  if ! id "$ACCOUNT" >/dev/null 2>&1; then
    step createUser "$ACCOUNT"
    if command -v useradd >/dev/null 2>&1; then
      # --user-group: the unit runs with Group=valtopo-agent, and distributions with USERGROUPS_ENAB "no"
      # (openSUSE/SLES) would otherwise put the account in "users" and create no group of that name.
      useradd --system --user-group --no-create-home --home-dir /var/lib/valtopo-agent --shell /usr/sbin/nologin "$ACCOUNT"
    else
      adduser -S -D -H -h /var/lib/valtopo-agent -s /sbin/nologin "$ACCOUNT"
    fi
  fi
  install -d -m 0700 /var/lib/valtopo-agent
else
  ACCOUNT="_valtopo"
  # free_id prints an ID in the macOS system range (300-399) that is used neither as a user ID nor as a group ID, so
  # the account and its group can share it.
  free_id() {
    used="$(dscl . -list /Users UniqueID | awk '{print $2}'; dscl . -list /Groups PrimaryGroupID | awk '{print $2}')"
    candidate=300
    while [ "$candidate" -lt 400 ]; do
      if ! printf '%s\n' "$used" | grep -qx "$candidate"; then printf '%s' "$candidate"; return 0; fi
      candidate=$((candidate + 1))
    done
    return 1
  }
  # A dedicated group: with "staff" (20), the default group of every local user, files the agent creates with group
  # permissions would be shared with all of them.
  GROUP_ID="$(dscl . -read "/Groups/$ACCOUNT" PrimaryGroupID 2>/dev/null | awk '{print $2}')"
  if [ -z "$GROUP_ID" ]; then
    GROUP_ID="$(free_id)" || fail noFreeId
    dscl . -create "/Groups/$ACCOUNT"
    dscl . -create "/Groups/$ACCOUNT" PrimaryGroupID "$GROUP_ID"
    dscl . -create "/Groups/$ACCOUNT" RealName "Valtopo Agent"
    dscl . -create "/Groups/$ACCOUNT" Password '*'
  fi
  if ! dscl . -read "/Users/$ACCOUNT" >/dev/null 2>&1; then
    step createUser "$ACCOUNT"
    # Prefer the group's ID for the user too; take another free one if it is already a user ID.
    if dscl . -list /Users UniqueID | awk '{print $2}' | grep -qx "$GROUP_ID"; then
      USER_ID="$(free_id)" || fail noFreeId
    else
      USER_ID="$GROUP_ID"
    fi
    dscl . -create "/Users/$ACCOUNT"
    dscl . -create "/Users/$ACCOUNT" UniqueID "$USER_ID"
    dscl . -create "/Users/$ACCOUNT" UserShell /usr/bin/false
    dscl . -create "/Users/$ACCOUNT" NFSHomeDirectory /var/empty
    dscl . -create "/Users/$ACCOUNT" RealName "Valtopo Agent"
    dscl . -create "/Users/$ACCOUNT" IsHidden 1
  fi
  # Also applied to an account created by an older installer (group "staff", no password entry): its own group, and
  # "*" so nobody can log in as it.
  dscl . -create "/Users/$ACCOUNT" PrimaryGroupID "$GROUP_ID"
  dscl . -create "/Users/$ACCOUNT" Password '*'
  install -d -m 0700 "/Library/Application Support/Valtopo/Agent"
fi

step enroll
# The token parts (if any) are passed through the environment, not the command line, so they never show up in the
# process list.
VALTOPO_TOKEN_ID="$TOKEN_ID" VALTOPO_TOKEN_SECRET="$TOKEN_SECRET" /usr/local/bin/valtopo-agent install --user "$ACCOUNT"
}

main "$@"
