<p align="center">
  <img src="ui/public/favicon.svg" alt="Valtopo" width="96" height="96">
</p>

# Valtopo Agent

[English](README.md) · [Türkçe](README.tr.md) · **Deutsch** · [Français](README.fr.md) · [Español](README.es.md)

Der **Open-Source**-Monitoring-Agent von [Valtopo](https://valtopo.com), einem Produkt von
[Sudoraft](https://sudoraft.com). Er erfasst die Ressourcennutzung (CPU, Arbeitsspeicher, Festplatte, Netzwerk),
Systeminformationen, Dienste, Container und installierte Pakete und sendet sie **ausschließlich über ausgehendes
HTTPS** an Valtopo. Ein einziges statisches Go-Binary für Linux, Windows und macOS. MIT-lizenziert.

Der Agent bringt eine lokale Weboberfläche im gleichen Design wie das Valtopo-Panel mit: eine Übersicht mit Verläufen
und **Containern** (Zustand, Health, CPU, Arbeitsspeicher, Datenverkehr, Ports und die Netzwerke, die sie verbinden),
eine 2D-**Verbindungskarte** (wer sich mit dem Rechner verbindet, auf welchem Port, welches Programm antwortet und
wohin es sich verbindet), ein **Ereignisprotokoll**, ein **Inventar** von allem darauf und die Einstellungen, die
festlegen, was erfasst wird. Oberfläche, Kommandozeile und Installationsskripte sprechen fünf Sprachen: English,
Türkçe, Deutsch, Français und Español.

**Die Verbindung zu Valtopo ist optional.** Ohne Token installiert, läuft der Agent eigenständig: Er erfasst, zeigt
alles lokal an und sendet nichts. Verbinden, pausieren oder trennen Sie jederzeit über die Oberfläche oder die
Kommandozeile.

<p align="center"><img src="docs/screenshots/overview-de.jpg" alt="Lokale Weboberfläche des Agents: Übersicht" width="900"></p>

## Grundsätze

1. **Nur ausgehend.** Kein Port wird zum Netzwerk hin geöffnet; Valtopo kann sich nicht mit dem Agent verbinden.
2. **Keine Fernausführung.** Das Protokoll kennt keine Befehle, Skripte oder Dateianfragen. Selbst ein kompromittierter
   Server kann die Rechner nicht über ihre Agents erreichen.
3. **Keine Berechtigung, kein Absturz.** Daten, die das Betriebssystem nicht freigibt, werden nicht erfasst; der Agent
   meldet „Zugriff verweigert“ und zeigt, wie man ihn erteilt.
4. **Sensible Daten bleiben außen vor.** Prozessargumente, Umgebungsvariablen und Dateiinhalte werden nie gelesen.
5. **Jeder kann es prüfen.** Die Seite *Vorschau* zeigt das genaue JSON der nächsten Übertragung.
6. **Lokales bleibt lokal.** Verbindungskarte und Ereignisprotokoll liegen nur auf dem Rechner; beide sind nicht Teil
   des Protokolls.

## Installation

Um ihn mit Valtopo zu verbinden, erstellen Sie im Panel unter **Monitoring → Agents → Agent installieren** ein
Registrierungstoken. Ein Token besteht aus zwei Teilen: einer **Token ID** (`vt_id_…`, im Panel immer sichtbar) und
einem **Token Secret** (`vt_sec_…`, nur einmal angezeigt). Beim Erstellen geben Sie auch die **erlaubten IP-Adressen**
an (einzelne Adressen oder CIDR-Bereiche, z. B. `203.0.113.10`, `10.0.0.0/24`; `0.0.0.0/0` / `::/0` erlauben jede
Adresse). Der Server prüft die Adresse des Rechners — hinter NAT die öffentliche — bei der Registrierung und bei jeder
späteren Anfrage; die Liste lässt sich im Panel jederzeit bearbeiten. Lassen Sie das Token weg, um den Agent
eigenständig zu installieren.

```sh
# Linux / macOS — verbunden: das Skript fragt nach dem Token Secret (Eingabe verborgen)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX

# Linux / macOS — unbeaufsichtigt: VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET kommen aus Ihrem Secret-Speicher
curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh

# Linux / macOS — eigenständig (nichts wird gesendet; bei Bedarf später verbinden)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh
```

```powershell
# Windows (PowerShell als Administrator) — fragt nach dem Token Secret; unbeaufsichtigt: vorher $env:VALTOPO_TOKEN_SECRET setzen
& ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX
```

```sh
# Docker — läuft als UID 10001; „-e NAME“ übergibt exportierte Variablen, ohne das Secret in die Kommandozeile zu schreiben
docker run -d --name valtopo-agent --restart unless-stopped \
  --pid host --network host \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
  -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
  ghcr.io/sudoraft/valtopo-agent:latest
```

Halten Sie das Token Secret aus der Kommandozeile heraus: Ein Argument erscheint in `ps`, in der Shell-Historie und im
Protokoll von sudo. `--token-secret` / `-TokenSecret` funktionieren weiterhin als Ausweichlösung (die Skripte warnen
dann). Ein erneuter Skriptlauf aktualisiert den Agent und behält Registrierung, Administratorpasswort und
Einstellungen.

Das Docker-Image bindet das Root-Verzeichnis des Hosts schreibgeschützt ein, weil der Festplatten-Kollektor jedes
Host-Dateisystem unter `/host` misst; als unprivilegierter Benutzer kann der Agent nur lesen, was jeder
unprivilegierte Host-Benutzer lesen kann. Container, Prozessnamen von Sockets anderer Benutzer und SMART brauchen in
Docker zusätzliche Rechte; die Abwägungen (und das einmalige `chown` beim Upgrade von einem Image, das als root lief)
stehen in [packaging/Dockerfile](packaging/Dockerfile).

Docker ist für **Linux-Hosts** gedacht. Unter macOS und Windows führt Docker Desktop Container in einer Linux-VM aus:
Der Agent würde diese VM überwachen, und seine Oberfläche lauschte auf 127.0.0.1 der VM, unerreichbar — nutzen Sie
dort das Installationsskript. Mit `--network host` bildet Docker keine Ports ab (`docker ps` zeigt keine); die
Oberfläche lauscht auf `127.0.0.1:7878` des Hosts. Um sie von einem anderen Rechner zu öffnen, ergänzen Sie
`docker run` um die UI-Einstellungen (sie haben Vorrang vor `config.yaml`):

```sh
  -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
```

Jede Adresse außer Loopback liefert nur HTTPS (selbstsigniert, sofern Sie kein Zertifikat angeben) und nur an die
erlaubten Adressen. Flags gehen auch, nach dem Imagenamen: `… valtopo-agent:latest run --ui-host 10.0.0.5 --ui-port 3001`.

Die Installationsskripte ([packaging/install.sh](packaging/install.sh), [packaging/install.ps1](packaging/install.ps1))
prüfen die SHA-256-Prüfsumme und die **cosign-Signatur** des Archivs und brechen ab, wenn eine davon nicht stimmt. cosign muss nicht vorab
installiert sein: Fehlt es, lädt das Skript eine festgelegte cosign-Version herunter (gegen ihre SHA-256 geprüft), nutzt sie
für die Prüfung und löscht sie wieder. Sie
legen einen unprivilegierten Systembenutzer an, installieren und starten den Dienst (und verbinden ihn, wenn ein Token
angegeben ist) und geben das Passwort der lokalen Oberfläche **einmal** aus. Auch bei Docker sind
`VALTOPO_TOKEN_ID` / `VALTOPO_TOKEN_SECRET` optional. Das Token dient nur der Registrierung; der Agent speichert es
nie (er erzeugt stattdessen einen eigenen Schlüssel).

Antwortet der Server, dass die IP-Adresse des Rechners nicht erlaubt ist, zeigt der Agent diese Adresse in der lokalen
Oberfläche und in `valtopo-agent status`. Fügen Sie sie im Panel der Liste erlaubter IPs des Tokens hinzu: Der Agent
behält seine Warteschlange, versucht es alle 5 Minuten erneut und macht von selbst weiter.

## Lokale Weboberfläche

Standardmäßig unter `http://127.0.0.1:7878` (nur dieser Rechner). Melden Sie sich als `admin` mit dem bei der
Installation ausgegebenen Passwort an. Die Seiten aktualisieren sich selbst; das Intervall (aus, 5 s, 15 s, 30 s,
1 min) wird pro Browser gewählt.

| Seite | Was sie zeigt |
|---|---|
| Übersicht | CPU, Arbeitsspeicher, vollste Festplatte und Netzwerk mit Zwei-Stunden-Verläufen; Rechnerdetails; die optionale Valtopo-Verbindung; was Aufmerksamkeit braucht; Container mit Zustand, Health-Checks, CPU (Ein-Stunden-Verlauf), Arbeitsspeicher, Netzwerk- und Festplatten-I/O, Ports, Compose-Projekt und den Docker-Netzwerken, die sie verbinden |
| Topologie | Zwei Ansichten. **Verbindungskarte**: eine 2D-Karte, die auf die Seite passt — links eingehende Clients, in der Mitte die Programme und Container auf dem Rechner mit ihren lauschenden Ports (erreichbar oder nur lokal), rechts ausgehende Ziele, dazu Aufrufe zwischen Programmen auf dem Rechner; wählen Sie ein Element, um zu sehen, wer es nutzt. **Schichten**: Netzwerkschnittstellen, Workloads, Speicher und Software, wie auf der Karte im Panel |
| Ereignisse | Was sich geändert hat: Container erstellt, gestartet, gestoppt oder unhealthy; Dienste, die ausfallen und sich erholen; neue oder geschlossene lauschende Ports; CPU, Arbeitsspeicher und Festplatte über den Schwellenwerten; fehlschlagendes SMART. 30 Tage aufbewahrt |
| Inventar | Alles auf dem Rechner als Hierarchie oder flache Liste, mit Suche und Filtern; alle installierten Pakete; Export als CSV / JSON |
| Verbindung | Eigenständig, verbunden, pausiert oder widerrufen; mit einem Token verbinden (Token ID + Token Secret), Senden pausieren und fortsetzen, trennen; die ausgehenden Daten, live, Kollektor für Kollektor; Übertragungsstatistik (Anfragen, angenommen, durch die 30-Sekunden-Regel verschoben, fehlgeschlagen, Messwerte, Bytes); der für das Panel vorgeschlagene Anzeigename |
| Kollektoren | Kollektoren ein- oder ausschalten, Intervalle festlegen, sehen, warum einem die Berechtigung fehlt und wie man sie erteilt |
| Datenschutz | Einhängepunkte, Netzwerkschnittstellen und Paketnamen, die nie gesendet werden (Globs) |
| Vorschau | Das JSON des nächsten Berichts und Inventars |
| Protokolle | Agent-Protokoll (letzte 1000 Zeilen) und jede Einstellungsänderung |
| Wartung | Administratorpasswort ändern, nach neuen Versionen suchen, den geltenden Netzwerkzugriff sehen (schreibgeschützt) |

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/connection-map-de.jpg" alt="Topologie — Verbindungskarte"><br><sub>Topologie — Verbindungskarte</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/containers-de.jpg" alt="Container"><br><sub>Container</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/events-de.jpg" alt="Ereignisse"><br><sub>Ereignisse</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/connection-de.jpg" alt="Verbindung"><br><sub>Verbindung</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/collectors-de.jpg" alt="Kollektoren"><br><sub>Kollektoren</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/preview-de.jpg" alt="Vorschau"><br><sub>Vorschau</sub></td>
  </tr>
</table>

Für den Fernzugriff nutzen Sie entweder einen SSH-Tunnel (`ssh -L 7878:127.0.0.1:7878 server`) oder öffnen die
Oberfläche in der Konfigurationsdatei (unten) für ausgewählte Adressen.

Passwort vergessen? `sudo valtopo-agent admin reset-password`

## Konfigurationsdatei

`config.yaml` liegt neben der Datenbank und wird bei der Installation (und beim ersten Start, wenn sie fehlt) mit
kommentierten Werten geschrieben. Sie enthält, was festlegt, wie der Agent erreichbar ist; deshalb können nur
Administratoren des Rechners sie ändern — nie eine Browsersitzung; die Oberfläche zeigt sie schreibgeschützt unter
**Wartung**.

| Betriebssystem | Pfad |
|---|---|
| Linux | `/var/lib/valtopo-agent/config.yaml` |
| macOS | `/Library/Application Support/Valtopo/Agent/config.yaml` |
| Windows | `C:\ProgramData\Valtopo\Agent\config.yaml` |
| Docker | `/var/lib/valtopo-agent/config.yaml` im Volume, oder eine eigene Datei einbinden und `VALTOPO_CONFIG` darauf zeigen lassen |

```yaml
ui:
  enabled: true            # false schaltet die lokale Oberfläche ab (der Agent erfasst und sendet weiter)
  host: 0.0.0.0            # 127.0.0.1 = nur dieser Rechner (Standard); 0.0.0.0 / :: = alle Schnittstellen; oder eine eigene IP
  port: 7878
  allowed_ips:             # wer sich von anderen Rechnern verbinden darf; dieser Rechner ist immer erlaubt
    - 192.168.1.20
    - 10.0.0.0/24
  tls:                     # eigenes Zertifikat; leer = selbstsigniert, einmal erzeugt
    cert_file: ""
    key_file: ""
  session_idle: 30m
  session_lifetime: 12h
monitoring:                # Nutzung, die zu einem Ereignis wird (0 = aus); CPU und Arbeitsspeicher müssen 90 s darüber bleiben
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90
log:
  level: info              # debug, info, warn, error
```

- Jeder `host` außer Loopback liefert die Oberfläche **nur über HTTPS** aus.
- `allowed_ips` nimmt einzelne Adressen und CIDR-Bereiche (IPv4 und IPv6). **Leer heißt niemand sonst**, auch mit
  `host: 0.0.0.0`; `0.0.0.0/0` und `::/0` erlauben jede Adresse. Verbindungen von anderen Adressen werden vor TLS
  geschlossen und protokolliert (einmal pro Stunde und Adresse).
- Unbekannte Schlüssel und ungültige Werte werden abgelehnt: Der Agent startet nicht und nennt die fehlerhafte Zeile.
  Prüfen Sie die Datei mit `valtopo-agent config` und starten Sie dann den Dienst neu
  (`sudo systemctl restart valtopo-agent`, `sudo launchctl kickstart -k system/com.valtopo.agent`,
  `Restart-Service ValtopoAgent`, `docker restart valtopo-agent`).
- Die Adresse des Valtopo-Servers steht bewusst nicht in dieser Datei: Sie wird beim Build festgelegt.
- `host`, `port` und `allowed_ips` lassen sich `run` auch als `--ui-host`, `--ui-port`, `--ui-allowed-ips` oder
  `VALTOPO_UI_HOST`, `VALTOPO_UI_PORT`, `VALTOPO_UI_ALLOWED_IPS` (kommagetrennt) übergeben. Flags haben Vorrang vor der
  Umgebung, die Umgebung vor der Datei; es gelten dieselben Prüfungen. Gedacht für Container, die sonst keine Datei
  brauchen.

## Kommandozeile

```
valtopo-agent [--lang <code>] <befehl>

install [--token-id <id> --token-secret <secret>]
                        Dienst installieren; mit Token auch mit Valtopo verbinden
run [--ui-host <Adresse>] [--ui-port <Port>] [--ui-allowed-ips <Liste>]
                        im Vordergrund laufen (das führt der Dienst aus)
connect --token-id <id> --token-secret <secret>
                        mit Valtopo verbinden (die Verbindung ist optional)
disconnect              von Valtopo trennen; der Agent läuft eigenständig weiter
pause | resume          Senden an Valtopo pausieren oder fortsetzen
check                   nichts senden: zeigen, was erfasst werden kann und wo Berechtigungen fehlen
preview                 das JSON der nächsten Übertragung ausgeben
status                  Modus, Verbindung, Warteschlange, letzter Fehler
config                  config.yaml prüfen und die Einstellungen der lokalen Oberfläche zeigen (Adresse, Port, erlaubte IPs)
admin reset-password    ein neues Administratorpasswort erzeugen
uninstall [--purge]     Dienst entfernen (--purge löscht auch die Datenbank)
version
```

Die Token-Teile können auch aus `VALTOPO_TOKEN_ID` und `VALTOPO_TOKEN_SECRET` kommen, so tauchen sie nicht in der
Prozessliste auf; beide müssen zusammen angegeben werden. Ausgabesprache: `--lang`, `VALTOPO_LANG` oder die
Systemsprache. Protokolle sind immer auf Englisch.

## Kollektoren und Berechtigungen

Der Agent läuft ohne Root-/Administratorrechte: als `valtopo-agent` unter Linux, `_valtopo` unter macOS und als
virtuelles Konto `NT SERVICE\ValtopoAgent` unter Windows. Details: [docs/collectors.md](docs/collectors.md).

```sh
# Jeden Prozess sehen lassen (ohne root)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH
```

> **Docker-Container: Die Gruppe `docker` ist root-gleichwertig.** `sudo usermod -aG docker valtopo-agent`
> funktioniert, aber wer mit der Docker-API sprechen kann, kann einen privilegierten Container mit eingebundenem `/`
> des Hosts starten — der Agent liefe damit faktisch als root, das Gegenteil des obigen Modells. Dasselbe gilt, wenn
> der Agent als root oder unter Windows als LocalSystem läuft. Sicherer: ein schreibgeschützter Socket-Proxy, der nur
> `GET /containers/json` und `GET /containers/{id}/stats` erlaubt (`DOCKER_HOST=unix://…` darauf zeigen lassen), oder
> rootless Docker/Podman, bei dem der Socket nur die Rechte seines Besitzers trägt. Ein Beispiel steht in
> [docs/collectors.md](docs/collectors.md).

## Protokoll

Solange der Agent eigenständig oder pausiert ist, wird nichts gesendet (Messwerte werden nicht einmal eingereiht).
Verbunden sendet der Agent **höchstens eine Anfrage alle 30 Sekunden**; der Server lehnt alles Häufigere ab.
Dazwischen sammeln sich die Messwerte in einem lokalen SQLite-Postausgang und gehen gebündelt hinaus; bricht die
Verbindung ab, werden bis zu 7 Tage / 50 MB aufbewahrt. Jede Anfrage wird mit dem Ed25519-Schlüssel des Agents
signiert, der den Rechner nie verlässt. Beim Trennen wird der Server informiert (`POST /v1/disconnect`) und der
Schlüssel gelöscht; das Panel behält den Verlauf des Agents mit dem Status „getrennt“. Siehe
[docs/protocol.md](docs/protocol.md).

## Entwicklung

Go 1.27.4+ (kein cgo). Die Weboberfläche braucht [Bun](https://bun.sh) nur, wenn Sie sie ändern: Ihre kompilierte
Ausgabe in `internal/localui/dist` ist eingecheckt, daher funktioniert `go build` allein.

Der schnellste Weg, den Agent und seine Oberfläche auf dem eigenen Rechner zu sehen:

```sh
make run          # Oberfläche unter http://127.0.0.1:7878; das Admin-Passwort wird einmal ausgegeben
```

Läuft auf Port 7878 schon ein anderer Agent? `make run LISTEN=127.0.0.1:7879` (oder `VALTOPO_UI_LISTEN`) wählt für
diesen Lauf eine andere Adresse, ohne `config.yaml` anzufassen.
`make` listet alle Kurzbefehle: `make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_…` registriert sich bei einem
lokalen Valtopo-Backend, `make test`, `make vet`, `make ui` baut die Weboberfläche neu, `make reset` beginnt mit einer
frischen lokalen Datenbank (`.data/`) von vorn. Dieselben Schritte ohne make:

```sh
go build -o valtopo-agent ./cmd/valtopo-agent
go test ./...

cd ui && bun install
bun run dev      # Vite-Entwicklungsserver auf :5178, leitet /api an einen laufenden Agent weiter (VALTOPO_AGENT_URL)
bun run build    # prüft die Typen und schreibt ../internal/localui/dist
```

Die Serveradresse wird beim Build eingebettet und kann zur Laufzeit nicht geändert werden. Zum Ausprobieren mit einem
lokalen Valtopo-Backend:

```sh
go build -ldflags "-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=http://localhost:8080" -o valtopo-agent ./cmd/valtopo-agent
VALTOPO_DATA_DIR=./.data VALTOPO_TOKEN_ID=vt_id_XXXX VALTOPO_TOKEN_SECRET=vt_sec_YYYY ./valtopo-agent run
```

Unverschlüsseltes HTTP wird nur für `localhost` / `127.0.0.1` / `::1` akzeptiert; jede andere Adresse muss HTTPS
verwenden.

Übersetzungen liegen in `internal/i18n/locales/*.json` (Kommandozeile, Fehler, Gründe der Kollektoren) und
`ui/src/locales/*.json` (Weboberfläche). Jeder Schlüssel muss in allen fünf Sprachen vorhanden sein; die Tests prüfen
den Go-Katalog.

## Aufbau des Repositorys

```
cmd/valtopo-agent/     Einstiegspunkt der Kommandozeile
internal/
  collector/           eine Datei pro Kollektor (Plattformteile in _linux/_windows/_darwin-Dateien)
  engine/              Planer, Übertragungsschleife (30-Sekunden-Regel), Registrierung, letzter Snapshot
  config/              config.yaml: Adresse der lokalen Oberfläche, Port, erlaubte IPs, TLS, Sitzungen, Schwellenwerte, Log-Level
  transport/           HTTPS-Client, Ed25519-Signaturen, gzip
  store/               SQLite: Einstellungen, Identität, Postausgang, Audit-Log, Ereignisse
  localui/             JSON-API und eingebettete Weboberfläche (dist/)
  i18n/                Meldungskatalog in fünf Sprachen
  service/             systemd / Windows-Dienst / launchd
  protocol/            Protokolltypen und Paket-Digest
  auth/                Administratorpasswort (argon2id)
  buildinfo/           Version und eingebettete Serveradresse (ldflags)
ui/                    Quellen der Weboberfläche (Vue 3, Vite, Tailwind CSS, vue-i18n)
packaging/             Installationsskripte, systemd-Unit, Dockerfile
docs/                  Protokoll und Kollektoren
```

Sicherheitsprobleme melden Sie wie in [SECURITY.md](SECURITY.md) beschrieben. Lizenz: [MIT](LICENSE).
