<p align="center">
  <img src="ui/public/favicon.svg" alt="Valtopo" width="96" height="96">
</p>

# Valtopo Agent

[English](README.md) · [Türkçe](README.tr.md) · [Deutsch](README.de.md) · [Français](README.fr.md) · **Español**

El agente de monitorización **de código abierto** de [Valtopo](https://valtopo.com), un producto de
[Sudoraft](https://sudoraft.com). Recopila el uso de recursos (CPU, memoria, disco, red), la información del sistema,
los servicios, los contenedores y los paquetes instalados, y los envía a Valtopo **solo por HTTPS saliente**. Un único
binario estático de Go para Linux, Windows y macOS. Con licencia MIT.

El agente incluye una interfaz web local con el mismo lenguaje visual que el panel de Valtopo: un resumen con
tendencias y **contenedores** (estado, salud, CPU, memoria, tráfico, puertos y las redes que los conectan), un
**mapa de conexiones** en 2D (quién se conecta a la máquina, en qué puerto, qué programa responde y adónde se
conecta), un **registro de eventos**, un **inventario** de todo lo que hay en ella y los ajustes que deciden qué se
recopila. La interfaz, la línea de comandos y los scripts de instalación hablan cinco idiomas: English, Türkçe,
Deutsch, Français y Español.

**La conexión con Valtopo es opcional.** Instalado sin token, el agente funciona de forma independiente: recopila,
muestra todo en local y no envía nada. Conecte, pause o desconecte en cualquier momento desde la interfaz o la línea
de comandos.

<p align="center"><img src="docs/screenshots/overview-es.jpg" alt="Interfaz web local del agente: resumen" width="900"></p>

## Principios

1. **Solo saliente.** No se expone ningún puerto a la red; Valtopo no puede conectarse al agente.
2. **Sin ejecución remota.** El protocolo no tiene comandos, scripts ni peticiones de archivos. Ni siquiera un
   servidor comprometido puede llegar a las máquinas a través de sus agentes.
3. **Sin permiso, sin caídas.** Los datos que el sistema operativo no permite no se recopilan; el agente indica
   «permiso denegado» y muestra cómo concederlo.
4. **Los datos sensibles quedan fuera.** Nunca se leen los argumentos de los procesos, las variables de entorno ni el
   contenido de los archivos.
5. **Cualquiera puede revisarlo.** La página *Vista previa* muestra el JSON exacto del próximo envío.
6. **Lo local se queda en local.** El mapa de conexiones y el registro de eventos solo están en la máquina; ninguno de
   los dos forma parte del protocolo.

## Instalación

Para conectarlo a Valtopo, cree un token de registro en el panel en **Monitorización → Agentes → Instalar agente**.
Un token tiene dos partes: un **Token ID** (`vt_id_…`, siempre visible en el panel) y un **Token Secret**
(`vt_sec_…`, se muestra una sola vez). Al crearlo también indica las **direcciones IP autorizadas** para usarlo
(direcciones sueltas o rangos CIDR, p. ej. `203.0.113.10`, `10.0.0.0/24`; `0.0.0.0/0` / `::/0` permiten cualquier
dirección). El servidor comprueba la dirección de la máquina —la pública, si está detrás de NAT— cuando el agente se
registra y en cada petición posterior; la lista se puede editar en el panel en cualquier momento. Omita el token para
instalar el agente de forma independiente.

```sh
# Linux / macOS — conectado: el script pide el Token Secret (entrada oculta)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX

# Linux / macOS — desatendido: VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET vienen de su almacén de secretos
curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh

# Linux / macOS — independiente (no se envía nada; conéctelo más tarde si quiere)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh
```

```powershell
# Windows (PowerShell como administrador) — pide el Token Secret; desatendido: defina antes $env:VALTOPO_TOKEN_SECRET
& ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX
```

```sh
# Docker — se ejecuta como UID 10001; "-e NOMBRE" pasa las variables exportadas sin poner el secreto en la línea de comandos
docker run -d --name valtopo-agent --restart unless-stopped \
  --pid host --network host \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
  -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
  ghcr.io/sudoraft/valtopo-agent:latest
```

Mantenga el Token Secret fuera de la línea de comandos: un argumento aparece en `ps`, en el historial del shell y en
el registro de sudo. `--token-secret` / `-TokenSecret` siguen funcionando como alternativa (los scripts avisan cuando
se usan). Volver a ejecutar un script actualiza el agente y conserva su registro, la contraseña de administrador y los
ajustes.

La imagen de Docker monta la raíz del host en solo lectura porque el recolector de discos mide todos los sistemas de
archivos del host bajo `/host`; como usuario sin privilegios, el agente solo puede leer lo que puede leer cualquier
usuario sin privilegios del host. Los contenedores, los nombres de los procesos tras los sockets de otros usuarios y
SMART necesitan permisos adicionales en Docker; las ventajas y desventajas (y el `chown` único al actualizar desde una
imagen que se ejecutaba como root) se describen en [packaging/Dockerfile](packaging/Dockerfile).

Docker es para **hosts Linux**. En macOS y Windows, Docker Desktop ejecuta los contenedores en una VM Linux: el agente
supervisaría esa VM y su interfaz escucharía en el 127.0.0.1 de la VM, inalcanzable; allí use el script de
instalación. Con `--network host` Docker no publica puertos (`docker ps` no muestra ninguno); la interfaz escucha en
`127.0.0.1:7878` del host. Para abrirla desde otra máquina, añada a `docker run` los ajustes de la interfaz (tienen
prioridad sobre `config.yaml`):

```sh
  -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
```

Cualquier dirección que no sea loopback se sirve solo por HTTPS (autofirmado si no indica un certificado) y solo a
las direcciones permitidas. También valen opciones, tras el nombre de la imagen:
`… valtopo-agent:latest run --ui-host 10.0.0.5 --ui-port 3001`.

Los scripts de instalación ([packaging/install.sh](packaging/install.sh), [packaging/install.ps1](packaging/install.ps1))
verifican la suma de comprobación SHA-256 y la **firma de cosign** del archivo y se detienen si alguna falla. No hace falta tener cosign instalado: si
falta, el script descarga una versión fijada de cosign (comprobada con su SHA-256), la usa para la verificación y la
borra. Crean un
usuario de sistema sin privilegios, instalan e inician el servicio (y lo conectan si se da un token) y después
muestran la contraseña de la interfaz local **una sola vez**. Con Docker, `VALTOPO_TOKEN_ID` / `VALTOPO_TOKEN_SECRET`
también son opcionales. El token solo se usa para el registro; el agente nunca lo guarda (en su lugar crea su propia
clave).

Si el servidor responde que la dirección IP de la máquina no está autorizada, el agente muestra esa dirección en la
interfaz local y en `valtopo-agent status`. Añádala a la lista de IP autorizadas del token en el panel: el agente
conserva su cola, reintenta cada 5 minutos y continúa por sí solo.

## Interfaz web local

Se sirve por defecto en `http://127.0.0.1:7878` (solo esta máquina). Inicie sesión como `admin` con la contraseña
mostrada en la instalación. Las páginas se actualizan solas; el intervalo (desactivado, 5 s, 15 s, 30 s, 1 min) se
elige por navegador.

| Página | Qué muestra |
|---|---|
| Resumen | CPU, memoria, disco más lleno y red con tendencias de dos horas; detalles de la máquina; la conexión opcional con Valtopo; lo que requiere atención; contenedores con estado, comprobaciones de salud, CPU (tendencia de una hora), memoria, E/S de red y disco, puertos, proyecto de compose y las redes de Docker que los unen |
| Topología | Dos vistas. **Mapa de conexiones**: un mapa 2D que cabe en la página — a la izquierda los clientes entrantes, en el centro los programas y contenedores de la máquina con sus puertos a la escucha (expuestos o solo locales), a la derecha los destinos salientes, además de las llamadas entre programas de la máquina; seleccione un elemento para ver quién lo usa. **Capas**: interfaces de red, cargas de trabajo, almacenamiento y software, como el mapa del panel |
| Eventos | Qué ha cambiado: contenedores creados, iniciados, detenidos o con mala salud; servicios que fallan y se recuperan; puertos a la escucha nuevos o cerrados; CPU, memoria y disco por encima de los umbrales; SMART con fallos. Se guardan 30 días |
| Inventario | Todo lo que hay en la máquina como jerarquía o lista plana, con búsqueda y filtros; todos los paquetes instalados; exportación CSV / JSON |
| Conexión | Independiente, conectado, en pausa o revocado; conectar con un token (Token ID + Token Secret), pausar y reanudar el envío, desconectar; los datos que salen, en directo, recolector por recolector; estadísticas de envío (peticiones, aceptadas, aplazadas por la regla de 30 segundos, fallidas, muestras, bytes); el nombre visible propuesto para el panel |
| Recolectores | Activar o desactivar recolectores, ajustar intervalos, ver por qué uno no tiene permiso y cómo concederlo |
| Privacidad | Puntos de montaje, interfaces de red y nombres de paquetes que nunca se envían (globs) |
| Vista previa | El JSON del próximo informe e inventario |
| Registros | Registro del agente (últimas 1000 líneas) y cada cambio de ajustes |
| Mantenimiento | Cambiar la contraseña de administrador, buscar nuevas versiones, ver el acceso de red vigente (solo lectura) |

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/connection-map-es.jpg" alt="Topología — mapa de conexiones"><br><sub>Topología — mapa de conexiones</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/containers-es.jpg" alt="Contenedores"><br><sub>Contenedores</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/events-es.jpg" alt="Eventos"><br><sub>Eventos</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/connection-es.jpg" alt="Conexión"><br><sub>Conexión</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/collectors-es.jpg" alt="Recolectores"><br><sub>Recolectores</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/preview-es.jpg" alt="Vista previa"><br><sub>Vista previa</sub></td>
  </tr>
</table>

Para el acceso remoto, use un túnel SSH (`ssh -L 7878:127.0.0.1:7878 servidor`) o abra la interfaz a direcciones
elegidas en el archivo de configuración (abajo).

¿Ha olvidado la contraseña? `sudo valtopo-agent admin reset-password`

## Archivo de configuración

`config.yaml` está junto a la base de datos y se escribe con cada valor comentado al instalar (y en el primer arranque
si falta). Contiene lo que decide cómo se expone el agente, así que solo los administradores de la máquina pueden
cambiarlo — nunca una sesión del navegador; la interfaz lo muestra en solo lectura en **Mantenimiento**.

| Sistema | Ruta |
|---|---|
| Linux | `/var/lib/valtopo-agent/config.yaml` |
| macOS | `/Library/Application Support/Valtopo/Agent/config.yaml` |
| Windows | `C:\ProgramData\Valtopo\Agent\config.yaml` |
| Docker | `/var/lib/valtopo-agent/config.yaml` en el volumen, o monte el suyo y apunte `VALTOPO_CONFIG` hacia él |

```yaml
ui:
  enabled: true            # false desactiva la interfaz local (el agente sigue recopilando y enviando)
  host: 0.0.0.0            # 127.0.0.1 = solo esta máquina (por defecto); 0.0.0.0 / :: = todas las interfaces; o una IP propia
  port: 7878
  allowed_ips:             # quién puede conectarse desde otras máquinas; esta máquina siempre está permitida
    - 192.168.1.20
    - 10.0.0.0/24
  tls:                     # su propio certificado; vacío = autofirmado, generado una vez
    cert_file: ""
    key_file: ""
  session_idle: 30m
  session_lifetime: 12h
monitoring:                # uso que se convierte en evento (0 = desactivado); CPU y memoria deben mantenerse por encima 90 s
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90
log:
  level: info              # debug, info, warn, error
```

- Cualquier `host` distinto del loopback sirve la interfaz **solo por HTTPS**.
- `allowed_ips` admite direcciones sueltas y rangos CIDR (IPv4 e IPv6). **Vacío significa nadie más**, incluso con
  `host: 0.0.0.0`; `0.0.0.0/0` y `::/0` permiten cualquier dirección. Las conexiones desde otras direcciones se cierran
  antes de TLS y se registran (una vez por hora y dirección).
- Las claves desconocidas y los valores no válidos se rechazan: el agente no arranca e indica qué línea está mal.
  Compruebe el archivo con `valtopo-agent config` y después reinicie el servicio
  (`sudo systemctl restart valtopo-agent`, `sudo launchctl kickstart -k system/com.valtopo.agent`,
  `Restart-Service ValtopoAgent`, `docker restart valtopo-agent`).
- La dirección del servidor de Valtopo no está en este archivo a propósito: se fija al compilar.
- `host`, `port` y `allowed_ips` también se pueden pasar a `run` con `--ui-host`, `--ui-port`, `--ui-allowed-ips` o
  `VALTOPO_UI_HOST`, `VALTOPO_UI_PORT`, `VALTOPO_UI_ALLOWED_IPS` (separados por comas). Las opciones tienen prioridad
  sobre el entorno y el entorno sobre el archivo; se aplican las mismas comprobaciones. Pensado para contenedores, que
  así no necesitan ningún archivo.

## Línea de comandos

```
valtopo-agent [--lang <código>] <comando>

install [--token-id <id> --token-secret <secret>]
                        instala el servicio; con un token también lo conecta a Valtopo
run [--ui-host <dirección>] [--ui-port <puerto>] [--ui-allowed-ips <lista>]
                        se ejecuta en primer plano (es lo que ejecuta el servicio)
connect --token-id <id> --token-secret <secret>
                        se conecta a Valtopo (la conexión es opcional)
disconnect              se desconecta de Valtopo; el agente sigue funcionando de forma independiente
pause | resume          pausa o reanuda el envío a Valtopo
check                   no envía nada: muestra qué se puede recopilar y qué no tiene permiso
preview                 imprime el JSON del próximo envío
status                  modo, conexión, cola, último error
config                  comprueba config.yaml y muestra los ajustes de la interfaz local (dirección, puerto, IP autorizadas)
admin reset-password    genera una nueva contraseña de administrador
uninstall [--purge]     elimina el servicio (--purge también borra la base de datos)
version
```

Las partes del token también pueden venir de `VALTOPO_TOKEN_ID` y `VALTOPO_TOKEN_SECRET`, lo que las mantiene fuera de
la lista de procesos; deben darse las dos juntas. Idioma de salida: `--lang`, `VALTOPO_LANG` o el idioma del sistema.
Los registros siempre están en inglés.

## Recolectores y permisos

El agente se ejecuta sin derechos de root/administrador: como `valtopo-agent` en Linux, `_valtopo` en macOS y con la
cuenta virtual `NT SERVICE\ValtopoAgent` en Windows. Detalles: [docs/collectors.md](docs/collectors.md).

```sh
# Permitirle ver todos los procesos (sin root)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH
```

> **Contenedores de Docker: el grupo `docker` equivale a root.** `sudo usermod -aG docker valtopo-agent` funciona,
> pero cualquiera que pueda hablar con la API de Docker puede iniciar un contenedor privilegiado con el `/` del host
> montado, así que el agente se ejecutaría en la práctica como root — lo contrario del modelo anterior. Lo mismo vale
> para ejecutar el agente como root o, en Windows, como LocalSystem. Más seguro: un proxy de socket de solo lectura que
> solo permita `GET /containers/json` y `GET /containers/{id}/stats` (apunte `DOCKER_HOST=unix://…` hacia él), o Docker/Podman
> rootless, donde el socket solo lleva los permisos del usuario al que pertenece. Hay un ejemplo en
> [docs/collectors.md](docs/collectors.md).

## Protocolo

No se envía nada mientras el agente es independiente o está en pausa (las muestras ni siquiera se ponen en cola).
Conectado, el agente envía **como mucho una petición cada 30 segundos**; el servidor rechaza todo lo que sea más
frecuente. Entretanto, las muestras se acumulan en una bandeja de salida SQLite local y salen por lotes; si se cae la
conexión, se guardan hasta 7 días / 50 MB. Cada petición se firma con la clave Ed25519 del agente, que nunca sale de
la máquina. Al desconectar se avisa al servidor (`POST /v1/disconnect`) y se borra la clave; el panel conserva el
historial del agente con el estado «desconectado». Consulte [docs/protocol.md](docs/protocol.md).

## Desarrollo

Go 1.27.4+ (sin cgo). La interfaz web solo necesita [Bun](https://bun.sh) si la modifica: su salida compilada en
`internal/localui/dist` está en el repositorio, así que `go build` funciona por sí solo.

La forma más rápida de ver el agente y su interfaz en su propia máquina:

```sh
make run          # interfaz en http://127.0.0.1:7878; la contraseña de admin se muestra una vez
```

¿Ya hay otro agente en el puerto 7878? `make run LISTEN=127.0.0.1:7879` (o `VALTOPO_UI_LISTEN`) elige otra dirección
para esa ejecución sin tocar `config.yaml`.
`make` lista todos los atajos: `make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_…` se registra en un backend local
de Valtopo, `make test`, `make vet`, `make ui` recompila la interfaz web, `make reset` empieza de nuevo con una base de
datos local limpia (`.data/`). Los mismos pasos sin make:

```sh
go build -o valtopo-agent ./cmd/valtopo-agent
go test ./...

cd ui && bun install
bun run dev      # servidor de desarrollo de Vite en :5178, redirige /api a un agente en ejecución (VALTOPO_AGENT_URL)
bun run build    # comprueba los tipos y escribe ../internal/localui/dist
```

La dirección del servidor se incrusta al compilar y no se puede cambiar en ejecución. Para probarlo con un backend
local de Valtopo:

```sh
go build -ldflags "-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=http://localhost:8080" -o valtopo-agent ./cmd/valtopo-agent
VALTOPO_DATA_DIR=./.data VALTOPO_TOKEN_ID=vt_id_XXXX VALTOPO_TOKEN_SECRET=vt_sec_YYYY ./valtopo-agent run
```

El HTTP sin cifrar solo se acepta para `localhost` / `127.0.0.1` / `::1`; cualquier otra dirección debe usar HTTPS.

Las traducciones están en `internal/i18n/locales/*.json` (línea de comandos, errores, motivos de los recolectores) y
`ui/src/locales/*.json` (interfaz web). Cada clave debe existir en los cinco idiomas; las pruebas comprueban el
catálogo de Go.

## Estructura del repositorio

```
cmd/valtopo-agent/     punto de entrada de la línea de comandos
internal/
  collector/           un archivo por recolector (partes de cada plataforma en archivos _linux/_windows/_darwin)
  engine/              planificador, bucle de envío (regla de 30 segundos), registro, última instantánea
  config/              config.yaml: dirección de la interfaz local, puerto, IP autorizadas, TLS, sesiones, umbrales, nivel de registro
  transport/           cliente HTTPS, firmas Ed25519, gzip
  store/               SQLite: ajustes, identidad, bandeja de salida, registro de auditoría, eventos
  localui/             API JSON e interfaz web incrustada (dist/)
  i18n/                catálogo de mensajes en cinco idiomas
  service/             systemd / servicio de Windows / launchd
  protocol/            tipos del protocolo y resumen de paquetes
  auth/                contraseña de administrador (argon2id)
  buildinfo/           versión y dirección del servidor incrustada (ldflags)
ui/                    fuentes de la interfaz web (Vue 3, Vite, Tailwind CSS, vue-i18n)
packaging/             scripts de instalación, unidad de systemd, Dockerfile
docs/                  protocolo y recolectores
```

Informe de los problemas de seguridad como se describe en [SECURITY.md](SECURITY.md). Licencia: [MIT](LICENSE).
