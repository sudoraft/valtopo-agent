# Toplayıcılar ve izinler

Her toplayıcı her çalışmada yetkisini dener ve sonucu şu durumlardan biriyle bildirir:

| Durum | Anlamı |
|---|---|
| `ok` | Veri toplanıyor |
| `denied` | İşletim sistemi izin vermedi; yerel arayüzde ve `valtopo-agent check` çıktısında nasıl izin verileceği yazar |
| `disabled` | Makinedeki yönetici kapattı |
| `unsupported` | Bu platformda karşılığı yok (ör. konteynerde systemd) |

Valtopo sunucusu toplayıcıları açamaz, kapatamaz veya aralığını değiştiremez; panel durumları salt okunur gösterir.

| Toplayıcı | Varsayılan | Aralık | Linux | Windows | macOS |
|---|---|---|---|---|---|
| `cpu` — kullanım, çekirdek sayısı, load | açık | 30 sn | izin gerekmez | izin gerekmez | izin gerekmez |
| `memory` — RAM, swap | açık | 30 sn | izin gerekmez | izin gerekmez | izin gerekmez |
| `disk` — disk alanı başına doluluk, inode, IO (aynı alanı paylaşan bağlama noktaları — APFS birimleri, bind mount — bir kez sayılır) | açık | 60 sn | izin gerekmez | izin gerekmez | izin gerekmez |
| `network` — arayüz başına trafik, hata (kapalı, hiç trafik görmemiş, sanal ve köprü/bond üyesi arayüzler atlanır) | açık | 60 sn | izin gerekmez | izin gerekmez | izin gerekmez |
| `host` — işletim sistemi, çekirdek, uptime, donanım, IP'ler | açık | 1 sa | izin gerekmez | izin gerekmez | izin gerekmez |
| `packages` — kurulu paketler ve sürümleri | açık | 6 sa | dpkg / apk / pacman veritabanı, `rpm -qa` | Kayıt Defteri "Uninstall" anahtarları | Homebrew Cellar, pkgutil makbuzları |
| `services` — çalışan ve hatalı servisler | açık | 5 dk | `systemctl list-units` | Hizmet Denetim Yöneticisi | `launchctl list` (root olmadan yalnızca kullanıcı servisleri) |
| `containers` — Docker / Podman: durum, sağlık denetimi, compose projesi, portlar, ağlar; çalışanlar için CPU, bellek, ağ ve disk G/Ç, süreç sayısı | açık | 60 sn | salt okunur soket vekili, rootless Docker/Podman soketi veya `docker` grubu (**root eşdeğeri**) | `docker ps` | Docker Desktop soketi |
| `processes` — en çok kaynak kullanan 10 süreç (yalnızca ad) | **kapalı** | 60 sn | kendi süreçleri; tamamı için `CAP_SYS_PTRACE` | yönetici | root |
| `connections` — dinleyen portlar ve kurulu TCP bağlantıları (adres, port, süreç adı); **yalnızca yerel bağlantı haritası için, sunucuya gönderilmez** | açık | 60 sn | kendi süreçleri; tüm süreç adları için `CAP_SYS_PTRACE` + `CAP_DAC_READ_SEARCH` | yönetici | `lsof`; tüm süreçler için root |
| `diskHealth` — SMART | **kapalı** | 6 sa | `smartctl` + `CAP_SYS_RAWIO` ve `disk` grubu | yönetici | `smartctl` + root |

Ölçüm toplayıcılarının aralığı 30 saniyeden, envanter toplayıcılarınınki 5 dakikadan kısa olamaz.

## İzin verme

```sh
# Tüm süreçler ve SMART (root vermeden; birimdeki CapabilityBoundingSet bunlarla sınırlıdır)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH CAP_SYS_RAWIO
#   SupplementaryGroups=disk
sudo systemctl restart valtopo-agent
```

> Binary'ye `setcap` ile yetenek vermek işe yaramaz: birim `NoNewPrivileges=yes` ile çalışır ve dosya yetenekleri
> yok sayılır. Yetkiler yalnızca systemd üzerinden, yukarıdaki gibi verilir.

### Docker konteynerleri

> **`docker` grubu root eşdeğeridir.** `sudo usermod -aG docker valtopo-agent` çalışır, ama Docker API'sine
> erişebilen herkes host'un `/` dizinini bağlayan ayrıcalıklı bir konteyner başlatabilir: ajan fiilen root olur ve
> "root olmadan çalışır" modeli ortadan kalkar. Ajanı root olarak (Windows'ta LocalSystem olarak) çalıştırmak da aynı
> sonucu doğurur. Bunun yerine aşağıdakilerden birini tercih edin.

- **Salt okunur soket vekili:** ajan yalnızca `GET /containers/json` ve `GET /containers/{id}/stats` çağırır;
  vekil yalnızca bunlara izin versin (`/containers/{id}/json` ortam değişkenlerini, `/archive` ve `/logs` dosya ve
  günlükleri açar — genel "GET serbest" kuralı yetmez). Ajan `DOCKER_HOST` olarak yalnızca `unix://` soketi kabul
  eder. HAProxy ile örnek:

  ```
  # /etc/haproxy/haproxy.cfg (örnek; HAProxy Docker soketine erişebilen hesapla çalışır)
  defaults
    mode http
    timeout connect 5s
    timeout client 30s
    timeout server 30s
  frontend docker_ro
    bind /run/valtopo-docker.sock mode 660 group valtopo-agent
    http-request deny unless METH_GET { path_reg ^(/v[0-9.]+)?/containers/(json|[0-9a-f]{64}/stats)$ }
    default_backend docker
  backend docker
    server docker /var/run/docker.sock
  ```

  ```sh
  sudo systemctl edit valtopo-agent
  #   [Service]
  #   Environment=DOCKER_HOST=unix:///run/valtopo-docker.sock
  sudo systemctl restart valtopo-agent
  ```

- **Rootless Docker / Podman:** soket yalnızca sahibi olan kullanıcının yetkisini taşır, root'unkini değil.
- Docker imajında: ajan UID 10001 ile çalışır ve host'un soketine erişemez; vekil soketini konteynere bağlayıp
  `-e DOCKER_HOST=unix:///…` verin. `--group-add <docker grubunun GID'i>` de çalışır ama yine root eşdeğeridir.

## Gizlilik

- Süreç argümanları, ortam değişkenleri ve dosya içerikleri **hiç okunmaz** (protokolde alanı yoktur).
- Yerel arayüzün **Gizlilik** ekranında gönderilmeyecek bağlama noktaları, ağ arayüzleri ve paket adları glob desenleriyle
  (`/mnt/*`, `wg*`, `internal-*`) tanımlanır.
- Paket listesinin ilk gönderiminde tam liste, sonra yalnızca fark (eklenen / silinen / sürümü değişen) gider.
