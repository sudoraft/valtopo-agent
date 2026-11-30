<p align="center">
  <img src="ui/public/favicon.svg" alt="Valtopo" width="96" height="96">
</p>

# Valtopo Agent

[English](README.md) · **Türkçe** · [Deutsch](README.de.md) · [Français](README.fr.md) · [Español](README.es.md)

Bir [Sudoraft](https://sudoraft.com) ürünü olan [Valtopo](https://valtopo.com)'nun **açık kaynak** izleme ajanı.
Kaynak kullanımını (CPU, bellek, disk, ağ), sistem bilgisini, servisleri, konteynerleri ve kurulu paketleri toplar
ve Valtopo'ya **yalnızca dışa giden HTTPS** ile gönderir. Linux, Windows ve macOS için tek bir statik Go binary'si.
MIT lisanslıdır.

Ajan, Valtopo paneliyle aynı tasarım dilinde yerel bir web arayüzüyle gelir: eğilim grafikleri ve **konteynerler**
(durum, sağlık, CPU, bellek, trafik, portlar ve onları birbirine bağlayan ağlar) içeren bir genel bakış; 2B bir
**bağlantı haritası** (makineye kim, hangi porttan bağlanıyor, hangi program yanıt veriyor ve o program nereye
bağlanıyor); bir **olay günlüğü**; makinedeki her şeyin **envanteri** ve neyin toplanacağını belirleyen ayarlar.
Arayüz, komut satırı ve kurulum betikleri beş dil konuşur: English, Türkçe, Deutsch, Français ve Español.

**Valtopo bağlantısı isteğe bağlıdır.** Token olmadan kurulan ajan bağımsız çalışır: toplar, her şeyi yerelde
gösterir ve hiçbir şey göndermez. Arayüzden ya da komut satırından istediğiniz an bağlanın, duraklatın veya
bağlantıyı kesin.

<p align="center"><img src="docs/screenshots/overview-tr.jpg" alt="Ajanın yerel web arayüzü: genel bakış" width="900"></p>

## İlkeler

1. **Yalnızca dışa doğru.** Ağa hiçbir port açılmaz; Valtopo ajana bağlanamaz.
2. **Uzaktan çalıştırma yok.** Protokolde komut, betik ya da dosya isteği yoktur. Ele geçirilmiş bir sunucu bile
   ajanlar üzerinden makinelere ulaşamaz.
3. **İzin yoksa çökme yok.** İşletim sisteminin izin vermediği veri toplanmaz; ajan "izin reddedildi" der ve iznin
   nasıl verileceğini gösterir.
4. **Hassas veri dışarıda kalır.** Süreç argümanları, ortam değişkenleri ve dosya içerikleri asla okunmaz.
5. **Herkes inceleyebilir.** *Önizleme* sayfası bir sonraki gönderimin JSON'unu birebir gösterir.
6. **Yerel olan yerelde kalır.** Bağlantı haritası ve olay günlüğü yalnızca makinede durur; ikisi de protokolün
   parçası değildir.

## Kurulum

Valtopo'ya bağlamak için panelde **İzleme → Ajanlar → Ajan kur** altından bir kayıt tokenı oluşturun. Tokenın iki
parçası vardır: **Token ID** (`vt_id_…`, panelde her zaman görünür) ve **Token Secret** (`vt_sec_…`, yalnızca bir
kez gösterilir). Oluştururken tokenı kullanmasına **izin verilen IP adreslerini** de yazarsınız (tek adres ya da
CIDR aralığı, ör. `203.0.113.10`, `10.0.0.0/24`; `0.0.0.0/0` / `::/0` her adrese izin verir). Sunucu makinenin
adresini — NAT arkasındaysa genel adresini — ajan kaydolurken ve sonraki her istekte denetler; liste panelden
istendiği zaman düzenlenebilir. Ajanı bağımsız kurmak için tokenı vermeyin.

```sh
# Linux / macOS — bağlı: betik Token Secret'ı sorar (yazılan görünmez)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh -s -- --token-id vt_id_XXXX

# Linux / macOS — gözetimsiz: VALTOPO_TOKEN_ID / VALTOPO_TOKEN_SECRET gizli bilgi kasanızdan gelir
curl -fsSL https://get.valtopo.com/agent.sh | sudo --preserve-env=VALTOPO_TOKEN_ID,VALTOPO_TOKEN_SECRET sh

# Linux / macOS — bağımsız (hiçbir şey gönderilmez; isterseniz sonra bağlanın)
curl -fsSL https://get.valtopo.com/agent.sh | sudo sh
```

```powershell
# Windows (yönetici PowerShell) — Token Secret'ı sorar; gözetimsiz: önce $env:VALTOPO_TOKEN_SECRET'ı ayarlayın
& ([scriptblock]::Create((irm https://get.valtopo.com/agent.ps1))) -TokenId vt_id_XXXX
```

```sh
# Docker — UID 10001 ile çalışır; "-e AD" dışa aktarılmış değişkeni gizli bilgiyi komut satırına yazmadan geçirir
docker run -d --name valtopo-agent --restart unless-stopped \
  --pid host --network host \
  --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
  -v /:/host:ro -v valtopo-agent:/var/lib/valtopo-agent \
  -e VALTOPO_TOKEN_ID -e VALTOPO_TOKEN_SECRET \
  ghcr.io/sudoraft/valtopo-agent:latest
```

Token Secret'ı komut satırına yazmayın: argümanlar `ps` çıktısında, kabuk geçmişinde ve sudo günlüğünde görünür.
`--token-secret` / `-TokenSecret` yedek olarak hâlâ çalışır (kullanıldığında betikler uyarır). Betiği yeniden
çalıştırmak ajanı yükseltir; kaydı, yönetici şifresini ve ayarları korur.

Docker imajı host kökünü salt okunur bağlar, çünkü disk toplayıcısı `/host` altındaki tüm host dosya sistemlerini
ölçer; ayrıcalıksız kullanıcı olarak ajan yalnızca hosttaki herhangi bir ayrıcalıksız kullanıcının okuyabildiğini
okuyabilir. Konteynerler, başka kullanıcılara ait soketlerin süreç adları ve SMART, Docker'da ek yetki ister;
ödünleşimler (ve root ile çalışan bir imajdan yükseltirken bir kerelik `chown`)
[packaging/Dockerfile](packaging/Dockerfile) içinde anlatılır.

Docker **Linux sunucular** içindir. macOS ve Windows'ta Docker Desktop konteynerleri bir Linux sanal makinesinde
çalıştırır: ajan o sanal makineyi izler, arayüzü de sanal makinenin 127.0.0.1 adresinde kalır ve erişilemez — orada
kurulum betiğini kullanın. `--network host` ile Docker port eşlemesi yapmaz (`docker ps` port göstermez); arayüz
sunucunun `127.0.0.1:7878` adresinde dinler. Başka bir makineden açmak için arayüz ayarlarını `docker run`'a ekleyin
(`config.yaml`'ın önüne geçerler):

```sh
  -e VALTOPO_UI_HOST=10.0.0.5 -e VALTOPO_UI_PORT=3001 -e VALTOPO_UI_ALLOWED_IPS=10.0.0.0/24,203.0.113.9
```

Loopback dışındaki her adres yalnızca HTTPS sunar (sertifika vermezseniz kendinden imzalı) ve yalnızca izinli
adreslere. İmaj adından sonra flag da verilebilir: `… valtopo-agent:latest run --ui-host 10.0.0.5 --ui-port 3001`.

Kurulum betikleri ([packaging/install.sh](packaging/install.sh), [packaging/install.ps1](packaging/install.ps1))
arşivin SHA-256 sağlama toplamını ve **cosign imzasını** doğrular; biri tutmazsa durur. cosign'ın önceden kurulu olması gerekmez: yoksa
betik sabitlenmiş bir cosign sürümünü indirir (SHA-256'sını denetleyerek), doğrulamada kullanır ve siler. Ayrıcalıksız bir sistem
kullanıcısı oluşturur, servisi kurup başlatır (token verildiyse bağlar) ve yerel arayüz şifresini **bir kez**
yazdırır. Docker'da da `VALTOPO_TOKEN_ID` / `VALTOPO_TOKEN_SECRET` isteğe bağlıdır. Token yalnızca kayıt için
kullanılır; ajan onu asla saklamaz (bunun yerine kendi anahtarını üretir).

Sunucu makinenin IP adresine izin verilmediğini söylerse ajan bu adresi yerel arayüzde ve `valtopo-agent status`
çıktısında gösterir. Adresi panelde tokenın izinli IP listesine ekleyin: ajan kuyruğunu tutar, 5 dakikada bir
yeniden dener ve kendiliğinden devam eder.

## Yerel web arayüzü

Varsayılan olarak `http://127.0.0.1:7878` adresinde sunulur (yalnızca bu makine). Kurulumda yazdırılan şifreyle
`admin` olarak giriş yapın. Sayfalar kendini yeniler; aralık (kapalı, 5 sn, 15 sn, 30 sn, 1 dk) tarayıcı başına seçilir.

| Sayfa | Ne gösterir |
|---|---|
| Genel bakış | İki saatlik eğilimlerle CPU, bellek, en dolu disk ve ağ; makine bilgileri; isteğe bağlı Valtopo bağlantısı; ilgilenilmesi gerekenler; durum, sağlık denetimleri, CPU (bir saatlik eğilim), bellek, ağ ve disk G/Ç, portlar, compose projesi ve onları bağlayan Docker ağlarıyla konteynerler |
| Topoloji | İki görünüm. **Bağlantı haritası**: sayfaya sığan 2B bir harita — solda gelen istemciler, ortada makinedeki programlar ve konteynerler ile dinledikleri portlar (dışa açık ya da yalnızca yerel), sağda giden hedefler, ayrıca makine içindeki programlar arası çağrılar; kimin kullandığını görmek için bir öğe seçin. **Katmanlar**: paneldeki harita gibi ağ arayüzleri, iş yükleri, depolama ve yazılım |
| Olaylar | Neyin değiştiği: oluşturulan, başlayan, duran ya da sağlıksız konteynerler; çöken ve toparlanan servisler; yeni açılan ya da kapanan dinleme portları; eşiklerin üstündeki CPU, bellek ve disk; başarısız SMART. 30 gün saklanır |
| Envanter | Makinedeki her şey hiyerarşi ya da düz liste olarak, arama ve filtrelerle; tüm kurulu paketler; CSV / JSON dışa aktarma |
| Bağlantı | Bağımsız, bağlı, duraklatılmış ya da iptal edilmiş; tokenla bağlanma (Token ID + Token Secret), gönderimi duraklatma ve sürdürme, bağlantıyı kesme; dışarı giden veri, canlı, toplayıcı toplayıcı; gönderim istatistikleri (istekler, kabul edilen, 30 saniye kuralıyla ertelenen, başarısız, örnekler, baytlar); panel için önerilen görünen ad |
| Toplayıcılar | Toplayıcıları açıp kapatma, aralıkları ayarlama, birinin neden izni olmadığını ve iznin nasıl verileceğini görme |
| Gizlilik | Asla gönderilmeyen bağlama noktaları, ağ arayüzleri ve paket adları (glob) |
| Önizleme | Bir sonraki rapor ve envanterin JSON'u |
| Kayıtlar | Ajan günlüğü (son 1000 satır) ve her ayar değişikliği |
| Bakım | Yönetici şifresini değiştirme, yeni sürümleri denetleme, geçerli ağ erişimini görme (salt okunur) |

<table>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/connection-map-tr.jpg" alt="Topoloji — bağlantı haritası"><br><sub>Topoloji — bağlantı haritası</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/containers-tr.jpg" alt="Konteynerler"><br><sub>Konteynerler</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/events-tr.jpg" alt="Olaylar"><br><sub>Olaylar</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/connection-tr.jpg" alt="Bağlantı"><br><sub>Bağlantı</sub></td>
  </tr>
  <tr>
    <td width="50%" align="center"><img src="docs/screenshots/collectors-tr.jpg" alt="Toplayıcılar"><br><sub>Toplayıcılar</sub></td>
    <td width="50%" align="center"><img src="docs/screenshots/preview-tr.jpg" alt="Önizleme"><br><sub>Önizleme</sub></td>
  </tr>
</table>

Uzaktan erişim için ya bir SSH tüneli kullanın (`ssh -L 7878:127.0.0.1:7878 sunucu`) ya da yapılandırma dosyasında
(aşağıda) arayüzü seçtiğiniz adreslere açın.

Şifreyi mi unuttunuz? `sudo valtopo-agent admin reset-password`

## Yapılandırma dosyası

`config.yaml` veritabanının yanında durur ve kurulumda (ve eksikse ilk çalıştırmada) her değer açıklamalı olarak
yazılır. Ajanın nasıl açıldığını belirleyen ayarları tutar; bu yüzden onu yalnızca makinenin yöneticileri
değiştirebilir — asla bir tarayıcı oturumu; arayüz onu **Bakım** altında salt okunur gösterir.

| İşletim sistemi | Yol |
|---|---|
| Linux | `/var/lib/valtopo-agent/config.yaml` |
| macOS | `/Library/Application Support/Valtopo/Agent/config.yaml` |
| Windows | `C:\ProgramData\Valtopo\Agent\config.yaml` |
| Docker | Volume içinde `/var/lib/valtopo-agent/config.yaml`, ya da kendi dosyanızı bağlayıp `VALTOPO_CONFIG` ile onu gösterin |

```yaml
ui:
  enabled: true            # false yerel arayüzü kapatır (ajan toplamaya ve göndermeye devam eder)
  host: 0.0.0.0            # 127.0.0.1 = yalnızca bu makine (varsayılan); 0.0.0.0 / :: = tüm arayüzler; ya da kendi bir IP'si
  port: 7878
  allowed_ips:             # başka makinelerden kimin bağlanabileceği; bu makine her zaman izinlidir
    - 192.168.1.20
    - 10.0.0.0/24
  tls:                     # kendi sertifikanız; boş = bir kez üretilen kendinden imzalı sertifika
    cert_file: ""
    key_file: ""
  session_idle: 30m
  session_lifetime: 12h
monitoring:                # olay sayılan kullanım (0 = kapalı); CPU ve bellek 90 sn boyunca üstünde kalmalı
  cpu_pct: 90
  memory_pct: 90
  disk_pct: 90
log:
  level: info              # debug, info, warn, error
```

- Loopback dışındaki her `host` değeri arayüzü **yalnızca HTTPS** ile sunar.
- `allowed_ips` tek adres ve CIDR aralığı alır (IPv4 ve IPv6). **Boş, başka kimse demektir**, `host: 0.0.0.0` olsa
  bile; `0.0.0.0/0` ve `::/0` her adrese izin verir. Başka adreslerden gelen bağlantılar TLS'den önce kapatılır ve
  günlüğe yazılır (adres başına saatte bir).
- Bilinmeyen anahtarlar ve geçersiz değerler reddedilir: ajan başlamaz ve hangi satırın hatalı olduğunu söyler.
  Dosyayı `valtopo-agent config` ile denetleyin, sonra servisi yeniden başlatın (`sudo systemctl restart valtopo-agent`,
  `sudo launchctl kickstart -k system/com.valtopo.agent`, `Restart-Service ValtopoAgent`, `docker restart valtopo-agent`).
- Valtopo sunucu adresi bilerek bu dosyada yoktur: derleme sırasında sabitlenir.
- `host`, `port` ve `allowed_ips`, `run` komutuna `--ui-host`, `--ui-port`, `--ui-allowed-ips` ya da
  `VALTOPO_UI_HOST`, `VALTOPO_UI_PORT`, `VALTOPO_UI_ALLOWED_IPS` (virgülle ayrılmış) olarak da verilebilir. Flag ortam
  değişkeninin, ortam değişkeni dosyanın önüne geçer; aynı denetimler uygulanır. Başka hiçbir şeyin dosya gerektirmediği
  konteynerler için düşünülmüştür.

## Komut satırı

```
valtopo-agent [--lang <kod>] <komut>

install [--token-id <id> --token-secret <secret>]
                        servisi kurar; tokenla birlikte Valtopo'ya da bağlanır
run [--ui-host <adres>] [--ui-port <port>] [--ui-allowed-ips <liste>]
                        ön planda çalışır (servis bunu çalıştırır)
connect --token-id <id> --token-secret <secret>
                        Valtopo'ya bağlanır (bağlantı isteğe bağlıdır)
disconnect              Valtopo bağlantısını keser; ajan bağımsız çalışmaya devam eder
pause | resume          Valtopo'ya gönderimi duraklatır ya da sürdürür
check                   hiçbir şey göndermez: neyin toplanabildiğini ve neyin izni olmadığını gösterir
preview                 bir sonraki gönderimin JSON'unu yazdırır
status                  mod, bağlantı, kuyruk, son hata
config                  config.yaml'ı denetler ve yerel arayüz ayarlarını gösterir (adres, port, izinli IP'ler)
admin reset-password    yeni bir yönetici şifresi üretir
uninstall [--purge]     servisi kaldırır (--purge veritabanını da siler)
version
```

Token parçaları `VALTOPO_TOKEN_ID` ve `VALTOPO_TOKEN_SECRET` değişkenlerinden de gelebilir; böylece süreç listesinde
görünmezler. İkisi birlikte verilmelidir. Çıktı dili: `--lang`, `VALTOPO_LANG` ya da sistem dili. Günlükler her
zaman İngilizcedir.

## Toplayıcılar ve izinler

Ajan root/yönetici yetkisi olmadan çalışır: Linux'ta `valtopo-agent`, macOS'te `_valtopo`, Windows'ta
`NT SERVICE\ValtopoAgent` sanal hesabı olarak. Ayrıntılar: [docs/collectors.md](docs/collectors.md).

```sh
# Her süreci görebilsin (root olmadan)
sudo systemctl edit valtopo-agent
#   [Service]
#   AmbientCapabilities=CAP_SYS_PTRACE CAP_DAC_READ_SEARCH
```

> **Docker konteynerleri: `docker` grubu root'a denktir.** `sudo usermod -aG docker valtopo-agent` çalışır, ama
> Docker API'siyle konuşabilen herkes host'un `/` dizini bağlı ayrıcalıklı bir konteyner başlatabilir; yani ajan
> fiilen root olarak çalışır — yukarıdaki modelin tam tersi. Ajanı root olarak ya da Windows'ta LocalSystem olarak
> çalıştırmak için de aynısı geçerlidir. Daha güvenlisi: yalnızca `GET /containers/json` ve
> `GET /containers/{id}/stats` isteklerine izin veren salt okunur bir soket vekili (`DOCKER_HOST=unix://…` ile onu
> gösterin) ya da soketin yalnızca sahibi olan kullanıcının yetkilerini taşıdığı rootless Docker/Podman. Bir örnek
> [docs/collectors.md](docs/collectors.md) içinde.

## Protokol

Ajan bağımsızken ya da duraklatılmışken hiçbir şey gönderilmez (örnekler kuyruğa bile yazılmaz). Bağlıyken ajan
**en fazla 30 saniyede bir istek** gönderir; sunucu daha sık gelen her isteği reddeder. Aradaki örnekler yerel bir
SQLite giden kutusunda birikir ve toplu gider; bağlantı koptuğunda 7 güne / 50 MB'a kadar saklanır. Her istek,
makineden hiç çıkmayan ajanın Ed25519 anahtarıyla imzalanır. Bağlantıyı kesmek sunucuya bildirilir
(`POST /v1/disconnect`) ve anahtarı siler; panel ajanın geçmişini "bağlantı kesildi" durumuyla tutar. Bkz.
[docs/protocol.md](docs/protocol.md).

## Geliştirme

Go 1.27.4+ (cgo yok). Web arayüzü yalnızca onu değiştirdiğinizde [Bun](https://bun.sh) ister: derlenmiş çıktısı
`internal/localui/dist` depoya dahildir, bu yüzden `go build` tek başına çalışır.

Ajanı ve arayüzünü kendi makinenizde görmenin en hızlı yolu:

```sh
make run          # arayüz http://127.0.0.1:7878 adresinde; yönetici şifresi bir kez yazdırılır
```

7878 portunda zaten başka bir ajan mı var? `make run LISTEN=127.0.0.1:7879` (ya da `VALTOPO_UI_LISTEN`) o çalıştırma
için `config.yaml`'a dokunmadan başka bir adres seçer.
`make` tüm kısayolları listeler: `make run-local TOKEN_ID=vt_id_… TOKEN_SECRET=vt_sec_…` yerel bir Valtopo
backend'ine kaydolur, `make test`, `make vet`, `make ui` web arayüzünü yeniden derler, `make reset` temiz bir yerel
veritabanıyla (`.data/`) baştan başlar. make olmadan aynı adımlar:

```sh
go build -o valtopo-agent ./cmd/valtopo-agent
go test ./...

cd ui && bun install
bun run dev      # :5178'de Vite geliştirme sunucusu, /api'yi çalışan bir ajana yönlendirir (VALTOPO_AGENT_URL)
bun run build    # tip denetimi yapar ve ../internal/localui/dist'e yazar
```

Sunucu adresi derleme sırasında gömülür ve çalışırken değiştirilemez. Yerel bir Valtopo backend'iyle denemek için:

```sh
go build -ldflags "-X github.com/sudoraft/valtopo-agent/internal/buildinfo.ServerURL=http://localhost:8080" -o valtopo-agent ./cmd/valtopo-agent
VALTOPO_DATA_DIR=./.data VALTOPO_TOKEN_ID=vt_id_XXXX VALTOPO_TOKEN_SECRET=vt_sec_YYYY ./valtopo-agent run
```

Düz HTTP yalnızca `localhost` / `127.0.0.1` / `::1` için kabul edilir; diğer her adres HTTPS kullanmalıdır.

Çeviriler `internal/i18n/locales/*.json` (komut satırı, hatalar, toplayıcı nedenleri) ve `ui/src/locales/*.json`
(web arayüzü) içindedir. Her anahtar beş dilde de bulunmalıdır; testler Go kataloğunu denetler.

## Depo yapısı

```
cmd/valtopo-agent/     komut satırı giriş noktası
internal/
  collector/           toplayıcı başına bir dosya (platforma özel kısımlar _linux/_windows/_darwin dosyalarında)
  engine/              zamanlayıcı, gönderim döngüsü (30 saniye kuralı), kayıt, son anlık görüntü
  config/              config.yaml: yerel arayüz adresi, port, izinli IP'ler, TLS, oturumlar, eşikler, günlük düzeyi
  transport/           HTTPS istemcisi, Ed25519 imzaları, gzip
  store/               SQLite: ayarlar, kimlik, giden kutusu, denetim kaydı, olaylar
  localui/             JSON API ve gömülü web arayüzü (dist/)
  i18n/                beş dilde ileti kataloğu
  service/             systemd / Windows Service / launchd
  protocol/            protokol tipleri ve paket özeti
  auth/                yönetici şifresi (argon2id)
  buildinfo/           sürüm ve gömülü sunucu adresi (ldflags)
ui/                    web arayüzü kaynakları (Vue 3, Vite, Tailwind CSS, vue-i18n)
packaging/             kurulum betikleri, systemd birimi, Dockerfile
docs/                  protokol ve toplayıcılar
```

Güvenlik sorunlarını [SECURITY.md](SECURITY.md) içinde anlatıldığı gibi bildirin. Lisans: [MIT](LICENSE).
