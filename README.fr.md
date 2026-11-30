<p align="center">
  <img src="ui/public/favicon.svg" alt="Valtopo" width="96" height="96">
</p>

# Valtopo Agent

[English](README.md) · [Türkçe](README.tr.md) · [Deutsch](README.de.md) · **Français** · [Español](README.es.md)

L'agent de supervision **open source** de [Valtopo](https://valtopo.com), un produit [Sudoraft](https://sudoraft.com).
Il collecte l'utilisation des ressources (CPU, mémoire, disque, réseau), les informations système, les services, les
conteneurs et les paquets installés, et les envoie à Valtopo **uniquement en HTTPS sortant**. Un seul binaire Go
statique pour Linux, Windows et macOS. Sous licence MIT.

L'agent est livré avec une interface web locale dans le même langage visuel que le panneau Valtopo : une vue
d'ensemble avec des tendances et les **conteneurs** (état, santé, CPU, mémoire, trafic, ports et réseaux qui les
relient), une **carte des connexions** en 2D (qui se connecte à la machine, sur quel port, quel programme répond et
où il se connecte), un **journal des événements**, un **inventaire** de tout ce qu'elle contient et les réglages qui
décident de ce qui est collecté. L'interface, la ligne de commande et les scripts d'installation parlent cinq
langues : English, Türkçe, Deutsch, Français et Español.

**La connexion à Valtopo est facultative.** Installé sans jeton, l'agent fonctionne de façon autonome : il collecte,
affiche tout localement et n'envoie rien. Connectez, mettez en pause ou déconnectez à tout moment depuis l'interface
ou la ligne de commande.

<p align="center"><img src="docs/screenshots/overview-fr.jpg" alt="Interface web locale de l'agent : vue d'ensemble" width="900"></p>

## Principes

1. **Sortant uniquement.** Aucun port n'est exposé au réseau ; Valtopo ne peut pas se connecter à l'agent.
2. **Aucune exécution à distance.** Le protocole n'a ni commandes, ni scripts, ni demandes de fichiers. Même un serveur
   compromis ne peut pas atteindre les machines par leurs agents.
3. **Pas d'autorisation, pas de plantage.** Les données que le système d'exploitation n'autorise pas ne sont pas
   collectées ; l'agent indique « autorisation refusée » et montre comment l'accorder.
4. **Les données sensibles restent à l'écart.** Les arguments des processus, les variables d'environnement et le
   contenu des fichiers ne sont jamais lus.
5. **Tout le monde peut vérifier.** La page *Aperçu* montre le JSON exact du prochain envoi.
6. **Ce qui est local reste local.** La carte des connexions et le journal des événements ne vivent que sur la
   machine ; aucun des deux ne fait partie du protocole.

## Installation

Pour le connecter à Valtopo, créez un jeton d'enrôlement dans le panneau sous **Supervision → Agents → Installer un
agent**. Un jeton a deux parties : un **Token ID** (`vt_id_…`, toujours visible dans le panneau) et un **Token
Secret** (`vt_sec_…`, affiché une seule fois). En le créant, vous indiquez aussi les **adresses IP autorisées** à
l'utiliser (adresses seules ou plages CIDR, p. ex. `203.0.113.10`, `10.0.0.0/24` ; `0.0.0.0/0` / `::/0` autorisent
toutes les adresses). Le serveur vérifie l'adresse de la machine — l'adresse publique si elle est derrière un NAT —
lors de l'enrôlement puis à chaque requête ; la liste se modifie à tout moment dans le panneau. Omettez le jeton pour
installer l'agent en mode autonome.

```sh
# Linux / macOS — connecté : le script demande le Token Secret (saisie masquée)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX

# Linux / macOS — sans surveillance : VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET viennent de votre coffre à secrets
curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh

# Linux / macOS — autonome (rien n'est envoyé ; connectez-le plus tard si vous le souhaitez)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh
```

```powershell
# Windows (PowerShell en administrateur) — demande le Token Secret ; sans surveillance : définissez d'abord $env:VALTOPO_TOKEN_SECRET
& ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX
```

```sh
# Docker — s'exécute en UID 10001 ; « -e NOM » transmet les variables exportées sans mettre le secret sur la ligne de commande
docker run -d --name valtopo-agent --restart unless-stopped \
  --pid host --network host \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
  -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
  ghcr.io/sudoraft/valtopo-agent:latest
```

Gardez le Token Secret hors de la ligne de commande : un argument apparaît dans `ps`, dans l'historique du shell et
dans le journal de sudo. `--token-secret` / `-TokenSecret` fonctionnent toujours en solution de repli (les scripts
avertissent quand ils sont utilisés). Relancer un script met l'agent à jour et conserve son enrôlement, son mot de
passe administrateur et ses réglages.

L'image Docker monte la racine de l'hôte en lecture seule, car le collecteur de disques mesure chaque système de
fichiers de l'hôte sous `/host` ; en tant qu'utilisateur non privilégié, l'agent ne peut lire que ce que n'importe
quel utilisateur non privilégié de l'hôte peut lire. Les conteneurs, les noms des processus derrière les sockets
d'autres utilisateurs et SMART nécessitent des droits supplémentaires dans Docker ; les compromis (et le `chown`
unique lors d'une mise à jour depuis une image qui tournait en root) sont décrits dans
[packaging/Dockerfile](packaging/Dockerfile).

Docker est destiné aux **hôtes Linux**. Sous macOS et Windows, Docker Desktop exécute les conteneurs dans une VM
Linux : l'agent surveillerait cette VM, et son interface écouterait sur le 127.0.0.1 de la VM, inaccessible —
utilisez-y le script d'installation. Avec `--network host`, Docker ne publie aucun port (`docker ps` n'en affiche
aucun) ; l'interface écoute sur `127.0.0.1:7878` de l'hôte. Pour l'ouvrir depuis une autre machine, ajoutez les
réglages de l'interface à `docker run` (ils priment sur `config.yaml`) :

```sh
  -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
```

Toute adresse autre que loopback est servie en HTTPS uniquement (autosigné si vous ne fournissez pas de certificat),
et seulement aux adresses autorisées. Les options marchent aussi, après le nom de l'image :
`… valtopo-agent:latest run --ui-host 10.0.0.5 --ui-port 3001`.

Les scripts d'installation ([packaging/install.sh](packaging/install.sh), [packaging/install.ps1](packaging/install.ps1))
vérifient la somme de contrôle SHA-256 et la **signature cosign** de l'archive et s'arrêtent si l'une échoue. cosign n'a pas à être installé au
préalable : à défaut, le script télécharge une version épinglée de cosign (vérifiée par son SHA-256), s'en sert pour la
vérification puis la supprime. Ils
créent un utilisateur système non privilégié, installent et démarrent le service (et le connectent si un jeton est
fourni), puis affichent le mot de passe de l'interface locale **une seule fois**. Avec Docker aussi,
`VALTOPO_TOKEN_ID` / `VALTOPO_TOKEN_SECRET` sont facultatifs. Le jeton ne sert qu'à l'enrôlement ; l'agent ne le
conserve jamais (il crée sa propre clé à la place).

Si le serveur répond que l'adresse IP de la machine n'est pas autorisée, l'agent affiche cette adresse dans
l'interface locale et dans `valtopo-agent status`. Ajoutez-la à la liste des IP autorisées du jeton dans le panneau :
l'agent garde sa file d'attente, réessaie toutes les 5 minutes et reprend de lui-même.

## Interface web locale

Servie par défaut sur `http://127.0.0.1:7878` (cette machine uniquement). Connectez-vous en tant qu'`admin` avec le
mot de passe affiché à l'installation. Les pages se rafraîchissent d'elles-mêmes ; l'intervalle (désactivé, 5 s,
15 s, 30 s, 1 min) se choisit par navigateur.

| Page | Ce qu'elle montre |
|---|---|
| Vue d'ensemble | CPU, mémoire, disque le plus rempli et réseau avec des tendances sur deux heures ; détails de la machine ; la connexion facultative à Valtopo ; ce qui demande de l'attention ; les conteneurs avec état, contrôles de santé, CPU (tendance sur une heure), mémoire, E/S réseau et disque, ports, projet compose et réseaux Docker qui les relient |
| Topologie | Deux vues. **Carte des connexions** : une carte 2D qui tient dans la page — à gauche les clients entrants, au centre les programmes et conteneurs de la machine avec leurs ports en écoute (exposés ou locaux seulement), à droite les destinations sortantes, plus les appels entre programmes de la machine ; sélectionnez un élément pour voir qui l'utilise. **Couches** : interfaces réseau, charges de travail, stockage et logiciels, comme la carte du panneau |
| Événements | Ce qui a changé : conteneurs créés, démarrés, arrêtés ou en mauvaise santé ; services qui échouent et se rétablissent ; ports en écoute nouveaux ou fermés ; CPU, mémoire et disque au-dessus des seuils ; SMART en échec. Conservés 30 jours |
| Inventaire | Tout ce qui se trouve sur la machine, en hiérarchie ou en liste à plat, avec recherche et filtres ; tous les paquets installés ; export CSV / JSON |
| Connexion | Autonome, connecté, en pause ou révoqué ; connexion avec un jeton (Token ID + Token Secret), mise en pause et reprise de l'envoi, déconnexion ; les données qui sortent, en direct, collecteur par collecteur ; statistiques d'envoi (requêtes, acceptées, reportées par la règle des 30 secondes, en échec, échantillons, octets) ; le nom d'affichage proposé pour le panneau |
| Collecteurs | Activer ou désactiver les collecteurs, régler les intervalles, voir pourquoi l'un n'a pas d'autorisation et comment l'accorder |
| Confidentialité | Points de montage, interfaces réseau et noms de paquets jamais envoyés (globs) |
| Aperçu | Le JSON du prochain rapport et du prochain inventaire |
| Journaux | Journal de l'agent (1000 dernières lignes) et chaque modification des réglages |
| Maintenance | Changer le mot de passe administrateur, vérifier les nouvelles versions, voir l'accès réseau en vigueur (lecture seule) |

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/connection-map-fr.jpg" alt="Topologie — carte des connexions"><br><sub>Topologie — carte des connexions</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/containers-fr.jpg" alt="Conteneurs"><br><sub>Conteneurs</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/events-fr.jpg" alt="Événements"><br><sub>Événements</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/connection-fr.jpg" alt="Connexion"><br><sub>Connexion</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/collectors-fr.jpg" alt="Collecteurs"><br><sub>Collecteurs</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/preview-fr.jpg" alt="Aperçu"><br><sub>Aperçu</sub></td>
  </tr>
</table>

Pour un accès à distance, utilisez un tunnel SSH (`ssh -L 7878:127.0.0.1:7878 serveur`) ou ouvrez l'interface à des
adresses choisies dans le fichier de configuration (ci-dessous).

Mot de passe oublié ? `sudo valtopo-agent admin reset-password`

## Fichier de configuration

`config.yaml` se trouve à côté de la base de données et est écrit avec chaque valeur commentée à l'installation (et
au premier démarrage s'il manque). Il contient ce qui décide de l'exposition de l'agent ; seuls les administrateurs
de la machine peuvent donc le modifier — jamais une session de navigateur ; l'interface l'affiche en lecture seule
sous **Maintenance**.

| Système | Chemin |
|---|---|
| Linux | `/var/lib/valtopo-agent/config.yaml` |
| macOS | `/Library/Application Support/Valtopo/Agent/config.yaml` |
| Windows | `C:\ProgramData\Valtopo\Agent\config.yaml` |
| Docker | `/var/lib/valtopo-agent/config.yaml` dans le volume, ou montez le vôtre et faites pointer `VALTOPO_CONFIG` dessus |

```yaml
ui:
  enabled: true            # false désactive l'interface locale (l'agent continue de collecter et d'envoyer)
  host: 0.0.0.0            # 127.0.0.1 = cette machine uniquement (défaut) ; 0.0.0.0 / :: = toutes les interfaces ; ou une de ses IP
  port: 7878
  allowed_ips:             # qui peut se connecter depuis d'autres machines ; cette machine est toujours autorisée
    - 192.168.1.20
    - 10.0.0.0/24
  tls:                     # votre propre certificat ; vide = auto-signé, généré une fois
    cert_file: ""
    key_file: ""
  session_idle: 30m
  session_lifetime: 12h
monitoring:                # utilisation qui devient un événement (0 = désactivé) ; CPU et mémoire doivent rester au-dessus 90 s
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90
log:
  level: info              # debug, info, warn, error
```

- Tout `host` autre que le loopback sert l'interface **uniquement en HTTPS**.
- `allowed_ips` accepte des adresses seules et des plages CIDR (IPv4 et IPv6). **Vide signifie personne d'autre**, même
  avec `host: 0.0.0.0` ; `0.0.0.0/0` et `::/0` autorisent toutes les adresses. Les connexions d'autres adresses sont
  fermées avant TLS et journalisées (une fois par heure et par adresse).
- Les clés inconnues et les valeurs invalides sont refusées : l'agent ne démarre pas et indique la ligne fautive.
  Vérifiez le fichier avec `valtopo-agent config`, puis redémarrez le service
  (`sudo systemctl restart valtopo-agent`, `sudo launchctl kickstart -k system/com.valtopo.agent`,
  `Restart-Service ValtopoAgent`, `docker restart valtopo-agent`).
- L'adresse du serveur Valtopo n'est volontairement pas dans ce fichier : elle est fixée à la compilation.
- `host`, `port` et `allowed_ips` peuvent aussi être passés à `run` avec `--ui-host`, `--ui-port`, `--ui-allowed-ips`
  ou `VALTOPO_UI_HOST`, `VALTOPO_UI_PORT`, `VALTOPO_UI_ALLOWED_IPS` (séparés par des virgules). Les options priment sur
  l'environnement, l'environnement sur le fichier ; les mêmes contrôles s'appliquent. Prévu pour les conteneurs, qui
  n'ont sinon besoin d'aucun fichier.

## Ligne de commande

```
valtopo-agent [--lang <code>] <commande>

install [--token-id <id> --token-secret <secret>]
                        installe le service ; avec un jeton, le connecte aussi à Valtopo
run [--ui-host <adresse>] [--ui-port <port>] [--ui-allowed-ips <liste>]
                        s'exécute au premier plan (c'est ce que lance le service)
connect --token-id <id> --token-secret <secret>
                        se connecte à Valtopo (la connexion est facultative)
disconnect              se déconnecte de Valtopo ; l'agent continue en mode autonome
pause | resume          met en pause ou reprend l'envoi vers Valtopo
check                   n'envoie rien : montre ce qui peut être collecté et ce qui manque d'autorisation
preview                 affiche le JSON du prochain envoi
status                  mode, connexion, file d'attente, dernière erreur
config                  vérifie config.yaml et affiche les réglages de l'interface locale (adresse, port, IP autorisées)
admin reset-password    génère un nouveau mot de passe administrateur
uninstall [--purge]     supprime le service (--purge supprime aussi la base de données)
version
```

Les parties du jeton peuvent aussi venir de `VALTOPO_TOKEN_ID` et `VALTOPO_TOKEN_SECRET`, ce qui les garde hors de la
liste des processus ; les deux doivent être fournies ensemble. Langue de sortie : `--lang`, `VALTOPO_LANG` ou la
langue du système. Les journaux sont toujours en anglais.

## Collecteurs et autorisations

L'agent s'exécute sans droits root/administrateur : en tant que `valtopo-agent` sous Linux, `_valtopo` sous macOS et
avec le compte virtuel `NT SERVICE\ValtopoAgent` sous Windows. Détails : [docs/collectors.md](docs/collectors.md).

```sh
# Lui permettre de voir tous les processus (sans root)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH
```

> **Conteneurs Docker : le groupe `docker` équivaut à root.** `sudo usermod -aG docker valtopo-agent` fonctionne, mais
> quiconque peut parler à l'API Docker peut lancer un conteneur privilégié avec le `/` de l'hôte monté : l'agent
> tournerait alors de fait en root — l'inverse du modèle ci-dessus. Il en va de même si l'agent tourne en root ou,
> sous Windows, en LocalSystem. Plus sûr : un proxy de socket en lecture seule qui n'autorise que
> `GET /containers/json` et `GET /containers/{id}/stats` (faites pointer `DOCKER_HOST=unix://…` dessus), ou Docker/Podman
> rootless, où le socket ne porte que les droits de l'utilisateur qui le possède. Un exemple se trouve dans
> [docs/collectors.md](docs/collectors.md).

## Protocole

Rien n'est envoyé tant que l'agent est autonome ou en pause (les échantillons ne sont même pas mis en file). Une fois
connecté, l'agent envoie **au plus une requête toutes les 30 secondes** ; le serveur refuse tout ce qui est plus
fréquent. Entre-temps, les échantillons s'accumulent dans une boîte d'envoi SQLite locale et partent par lots ; si la
connexion tombe, jusqu'à 7 jours / 50 Mo sont conservés. Chaque requête est signée avec la clé Ed25519 de l'agent, qui
ne quitte jamais la machine. La déconnexion prévient le serveur (`POST /v1/disconnect`) et supprime la clé ; le
panneau garde l'historique de l'agent avec le statut « déconnecté ». Voir [docs/protocol.md](docs/protocol.md).

## Développement

Go 1.27.4+ (sans cgo). L'interface web n'a besoin de [Bun](https://bun.sh) que si vous la modifiez : sa sortie
compilée dans `internal/localui/dist` est versionnée, donc `go build` fonctionne seul.

Le moyen le plus rapide de voir l'agent et son interface sur votre machine :

```sh
make run          # interface sur http://127.0.0.1:7878 ; le mot de passe admin est affiché une fois
```

Un autre agent occupe déjà le port 7878 ? `make run LISTEN=127.0.0.1:7879` (ou `VALTOPO_UI_LISTEN`) choisit une autre
adresse pour ce lancement sans toucher à `config.yaml`.
`make` liste tous les raccourcis : `make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_…` s'enrôle auprès d'un
backend Valtopo local, `make test`, `make vet`, `make ui` recompile l'interface web, `make reset` repart d'une base de
données locale neuve (`.data/`). Les mêmes étapes sans make :

```sh
go build -o valtopo-agent ./cmd/valtopo-agent
go test ./...

cd ui && bun install
bun run dev      # serveur de développement Vite sur :5178, redirige /api vers un agent en cours d'exécution (VALTOPO_AGENT_URL)
bun run build    # vérifie les types et écrit ../internal/localui/dist
```

L'adresse du serveur est intégrée à la compilation et ne peut pas être changée à l'exécution. Pour essayer avec un
backend Valtopo local :

```sh
go build -ldflags "-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=http://localhost:8080" -o valtopo-agent ./cmd/valtopo-agent
VALTOPO_DATA_DIR=./.data VALTOPO_TOKEN_ID=vt_id_XXXX VALTOPO_TOKEN_SECRET=vt_sec_YYYY ./valtopo-agent run
```

Le HTTP en clair n'est accepté que pour `localhost` / `127.0.0.1` / `::1` ; toute autre adresse doit utiliser HTTPS.

Les traductions se trouvent dans `internal/i18n/locales/*.json` (ligne de commande, erreurs, raisons des collecteurs)
et `ui/src/locales/*.json` (interface web). Chaque clé doit exister dans les cinq langues ; les tests vérifient le
catalogue Go.

## Organisation du dépôt

```
cmd/valtopo-agent/     point d'entrée de la ligne de commande
internal/
  collector/           un fichier par collecteur (parties propres à chaque plateforme dans les fichiers _linux/_windows/_darwin)
  engine/              planificateur, boucle d'envoi (règle des 30 secondes), enrôlement, dernier instantané
  config/              config.yaml : adresse de l'interface locale, port, IP autorisées, TLS, sessions, seuils, niveau de journal
  transport/           client HTTPS, signatures Ed25519, gzip
  store/               SQLite : réglages, identité, boîte d'envoi, journal d'audit, événements
  localui/             API JSON et interface web intégrée (dist/)
  i18n/                catalogue de messages en cinq langues
  service/             systemd / service Windows / launchd
  protocol/            types du protocole et empreinte des paquets
  auth/                mot de passe administrateur (argon2id)
  buildinfo/           version et adresse du serveur intégrée (ldflags)
ui/                    sources de l'interface web (Vue 3, Vite, Tailwind CSS, vue-i18n)
packaging/             scripts d'installation, unité systemd, Dockerfile
docs/                  protocole et collecteurs
```

Signalez les problèmes de sécurité comme décrit dans [SECURITY.md](SECURITY.md). Licence : [MIT](LICENSE).
