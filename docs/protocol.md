# Valtopo ajan protokolü (v1)

Tüm istekler `https://agent.valtopo.com/v1/…` adresine `POST` ile, `Content-Type: application/json` gövdeyle gider.
1 KB'tan büyük gövdeler `Content-Encoding: gzip` ile sıkıştırılır. TLS 1.2+ zorunludur; ajan yönlendirme izlemez.

Sunucu cevapları ortak zarftadır:

```json
{ "code": 200, "message": "AGENT_REPORT_ACCEPTED", "messageCode": "AGENT_REPORT_ACCEPTED", "data": { } }
```

Hata cevaplarında ek ayrıntı varsa `error` nesnesinde gelir; içeriği koda göre değişir (ör. `AGENT_IP_DENIED` için
`{ "ip": "198.51.100.7" }`). Ajan tanımadığı ayrıntıları yok sayar.

## 1. Kayıt — `POST /v1/enroll` (imzasız)

Ajan kurulumda kendi **Ed25519** anahtar çiftini üretir. Özel anahtar makineden hiç çıkmaz; sunucuya açık anahtar gider.

```json
{
  "tokenId": "vt_id_8Qm3Lw7aC2RkPz9xYt4N",
  "tokenSecret": "vt_sec_…40 karakter…",
  "publicKey": "ed25519:MCowBQYDK2VwAyEA…",
  "hostname": "web-01",
  "machineId": "4c4c4544-0042-3510-8051-b4c04f4d3032",
  "platform": "linux",
  "arch": "amd64",
  "agentVersion": "1.0.0",
  "displayName": "web-01 (Frankfurt)"
}
```

- Kurulum tokenı iki parçadır ve panelde **İzleme → Ajanlar → Ajan kur** ekranında üretilir:
  - `tokenId`: `vt_id_` + 20 karakter (toplam 26). Gizli değildir; panelde her zaman görünür.
  - `tokenSecret`: `vt_sec_` + 40 karakter (toplam 47). Yalnızca üretildiği anda bir kez gösterilir; sunucuda SHA-256
    özeti tutulur.
  - Alfabe: `ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz23456789`. Ajan önekleri ve üst sınırları (ID ≤ 40,
    Secret ≤ 64 karakter) göndermeden önce denetler, baştaki/sondaki boşlukları atar.
  - Token yalnızca kayıtta kullanılır; ajan iki parçayı da **saklamaz**. Eski tek parçalı `vt_enr_…` tokenı geçersizdir.
- **İzinli IP listesi:** Token üretilirken zorunlu olarak 1–20 IP veya CIDR (`203.0.113.10`, `10.0.0.0/24`,
  `2001:db8::/48`) girilir; tüm adreslere izin vermek için bilinçli olarak `0.0.0.0/0` ve/veya `::/0` yazılır. Liste
  panelden sonradan düzenlenebilir ve o tokenla kaydolmuş ajanlara **anında** uygulanır. İstemci IP'si sunucunun
  gördüğü adrestir (NAT arkasındaysa dış/genel IP).
- `publicKey`: `"ed25519:"` + Base64(SPKI/PKIX DER). `openssl pkey -pubin -inform DER` ile okunabilir.
- `machineId`: Linux `/etc/machine-id`, Windows `MachineGuid`, macOS `IOPlatformUUID`.
- `platform`: `linux` | `windows` | `darwin` · `arch`: `amd64` | `arm64` | `arm` | `386`.
- `displayName` isteğe bağlıdır: makinedeki yöneticinin yerel arayüzden önerdiği panel adı. Panelde ad verilmişse
  panelinki geçerlidir; `hostname` her zaman ayrıca saklanır.

Cevap `201`:

```json
{ "agentId": "7f3a91c2-…", "environmentId": "45d3197c-…", "environmentName": "Production", "reportIntervalSec": 30 }
```

| Durum | Kod | Anlamı |
|---|---|---|
| 401 | `AGENT_ENROLL_DENIED` | Token ID veya Secret yanlış, token süresi dolmuş, iptal edilmiş veya kullanım sınırı dolmuş (hangisi olduğu söylenmez) |
| 403 | `AGENT_IP_DENIED` | ID ve Secret doğru ama istemci IP'si tokenın izinli listesinde değil. `error.ip` sunucunun gördüğü IP'dir (yönetici panelde bu adresi listeye ekleyebilsin diye) |
| 400 | `AGENT_PUBLIC_KEY_INVALID` | Açık anahtar Ed25519 SPKI değil |
| 402 | `PLAN_AGENT_LIMIT` | Organizasyonun paketindeki ajan sınırı dolu (Başlangıç 1, Ekip 10, Kurum 100; iptal edilen ajanlar sayılmaz). Panelden bir ajanı iptal etmek veya paketi yükseltmek gerekir |
| 402 | `BILLING_LOCKED` | Organizasyonun deneme süresi veya ödenmiş dönemi doldu; ödeme yapılana (ya da ücretsiz pakete geçilene) kadar yeni ajan kaydedilemez. Kayıtlı ajanların raporları kabul edilmeye devam eder |
| 429 | `AGENT_TOO_SOON` | Aynı makine 30 saniye içinde ikinci kez kayıt denedi (`Retry-After`) |
| 429 | `TOO_MANY_REQUESTS` | IP sınırı (10 dk'da 30 kayıt veya 15 dk'da 10 geçersiz token) |

- Aynı `machineId` aynı ortamda zaten kayıtlıysa yeni ajan açılmaz; kayıt yeni anahtarla güncellenir ve tokenın
  kullanım sayısı artmaz (yeniden kurulum).
- Panelden **iptal edilmiş** bir ajan yalnızca iptalden **sonra** üretilmiş bir tokenla yeniden kaydolabilir.

`403 AGENT_IP_DENIED` cevabı:

```json
{ "code": 403, "messageCode": "AGENT_IP_DENIED", "message": "AGENT_IP_DENIED", "error": { "ip": "198.51.100.7" } }
```

Ajan `error.ip` değerini yalnızca geçerli bir IP adresiyse kullanır (IPv4'e eşlenmiş IPv6 adresi IPv4 olarak
gösterilir) ve kurulum çıktısında / yerel arayüzde "Valtopo bu makinenin IP adresini (198.51.100.7) kabul etmiyor;
paneldeki tokenın izinli IP listesine ekleyin" der.

## 2. İmzalı istekler

Kayıttan sonraki her istekte:

```
X-Valtopo-Agent:     <agentId>
X-Valtopo-Timestamp: 2026-11-11T08:30:00Z            (RFC 3339, UTC)
X-Valtopo-Signature: base64(ed25519_sign(METOT + "\n" + YOL + "\n" + ZAMAN + "\n" + hex(sha256(gövde))))
```

- `YOL` sorgu dizgisi olmadan yoldur (`/v1/report`). `gövde`, **kablodaki** baytlardır (gzip ise sıkıştırılmış hâli).
- Sunucu imzayı doğrulamadan gövdeyi açmaz ve çözümlemez.
- İmza standart, dolgulu ve **kanonik** Base64'tür (Go `base64.StdEncoding`); sunucu katı çözer ve dolgu bitleri
  değiştirilmiş yazımı reddeder, böylece aynı imza farklı metinlerle yeniden oynatılamaz.
- İmza doğrulandıktan sonra istemci IP'si, ajanın kaydolduğu tokenın **güncel** izinli IP listesiyle karşılaştırılır.
  Listede olmayan IP'den gelen veri işlenmez (`403 AGENT_IP_DENIED`). Liste panelden düzenlenir ve değişiklik anında
  geçerli olur.

| Durum | Kod | Ajanın davranışı |
|---|---|---|
| 401 | `AGENT_AUTH_FAILED` | İmza, ajan kimliği veya tekrar kullanılan imza. 5 dk bekler, hatayı yerel arayüzde gösterir |
| 401 | `AGENT_CLOCK_SKEW` | Zaman damgası ±5 dakika dışında. "Saati düzeltin (NTP)" der |
| 403 | `AGENT_IP_DENIED` | İstemci IP'si tokenın izinli listesinde değil (`error.ip` = sunucunun gördüğü IP). `AGENT_AUTH_FAILED` gibi 5 dk bekler; kuyruktaki ölçümleri **silmez**, biriktirmeye devam eder; yerel arayüzde ve `status` çıktısında IP'yi göstererek "paneldeki tokenın izinli IP listesine ekleyin" der. Liste düzeltilince sonraki denemede kendiliğinden devam eder |
| 410 | `AGENT_GONE` | Ajan panelden iptal edildi. Göndermeyi durdurur; yerel arayüzde uyarı gösterir |
| 429 | `AGENT_TOO_SOON` | 30 saniye kuralı. `Retry-After` kadar bekler |
| 429 | `TOO_MANY_REQUESTS` | IP sınırı. Bir dakika bekler |
| 413 | `PAYLOAD_TOO_LARGE` | Kabloda 1 MB veya açılmış 8 MB üstü |
| 400 | `VALIDATION_ERROR` | Alan doğrulaması. Ajan o grubu atar (sonsuz tekrar olmaz) |

## 3. 30 saniye kuralı

Sunucu, aynı ajandan kabul ettiği iki imzalı istek arasında **en az 30 saniye** olmasını şart koşar; rapor ve envanter
**aynı** kapıyı paylaşır. Kapı yalnızca imza doğrulandıktan sonra açılır: başkası ajanın kimliğiyle sahte istek atıp
gerçek ajanı susturamaz.

Ajan bunu şöyle uygular:

- Tek bir gönderim döngüsü vardır; bir istek bitmeden diğeri başlamaz.
- Sonraki istek, önceki isteğin **cevabı alındıktan** 30 saniye (+0–3 sn rastgele sapma) sonra gider. Böylece ağ
  gecikmesi ne olursa olsun sunucu tarafında aradaki süre 30 saniyeden kısa olmaz.
- Son istek zamanı veritabanına yazılır; ajan yeniden başlasa da bekleme korunur.
- Hata sonrası bekleme 30 sn'den başlar, katlanarak 5 dk'ya kadar çıkar (±%20 sapma); asla 30 sn'nin altına inmez.
- Ölçümler her 30 saniyede bir alınır ve kuyrukta birikir; her rapor kuyruktaki en eski 500 örneği (≤ 1 MB) götürür.
- Bekleyen envanter varsa sıradaki istek envanterdir; rapor bir tur (30 sn) sonra gider.

## 4. Rapor — `POST /v1/report`

```json
{
  "samples": [
    {
      "at": "2026-11-11T08:30:00Z",
      "cpu": { "usage": 41.2, "load1": 1.84, "cores": 8 },
      "memory": { "usedPct": 63.1, "totalBytes": 34359738368, "swapUsedPct": 2.0 },
      "disks": [{ "mount": "/", "usedPct": 71.4, "inodesUsedPct": 12.0, "totalBytes": 107374182400, "readBps": 0, "writeBps": 4096 }],
      "network": [{ "iface": "eth0", "rxBps": 182340, "txBps": 90211, "errorsIn": 0, "errorsOut": 0 }],
      "services": [{ "name": "nginx", "state": "running" }],
      "containers": [{
        "id": "a4b14ea7ed81", "name": "api", "image": "ghcr.io/acme/api:1.4", "state": "running",
        "status": "Up 3 days (healthy)", "health": "healthy", "project": "shop", "service": "api",
        "ports": ["*:8080→8080/tcp"], "networks": ["shop_default"], "createdAt": 1762850000,
        "cpuPct": 12.4, "memBytes": 268435456, "memLimit": 1073741824,
        "netRxBps": 18200, "netTxBps": 9100, "blockReadBps": 0, "blockWriteBps": 4096, "pids": 16
      }],
      "processes": [{ "name": "postgres", "cpuPct": 12.5, "memPct": 8.1 }],
      "diskHealth": [{ "device": "/dev/sda", "healthy": true, "tempC": 34 }]
    }
  ],
  "collectors": [
    { "id": "cpu", "state": "ok" },
    { "id": "containers", "state": "denied", "reason": "/var/run/docker.sock: permission denied" }
  ]
}
```

Sınırlar: 500 örnek; örnek başına 64 disk, 64 arayüz, 1000 servis, 500 konteyner, 10 süreç, 64 SMART diski.
Konteynerlerde `health` yalnızca sağlık denetimi tanımlıysa (`healthy` | `unhealthy` | `starting`); en fazla 32 port,
16 ağ. Kaynak alanları yalnızca çalışan konteynerler için doludur; `cpuPct` "docker stats" gibi çekirdek başınadır
(iki tam çekirdek = 200), hızlar bir önceki toplamadan bu yana saniye başınadır.
Yüzdeler 0–100 aralığındadır. Kapalı veya izinsiz toplayıcıların alanları gönderilmez. Sunucu gelecekteki (5 dk'dan
fazla) veya 8 günden eski örnekleri atlar; aynı `(ajan, at)` örneğini ikinci kez yazmaz (kaybolan cevaptan sonra
yeniden gönderim güvenlidir).

Cevap: `{ "accepted": 1, "nextRequestSec": 30 }`

## 5. Envanter — `POST /v1/inventory`

```json
{
  "host": {
    "hostname": "web-01", "os": "Ubuntu", "osVersion": "24.04.1 LTS (Noble Numbat)",
    "kernel": "6.8.0-48-generic", "arch": "amd64", "uptimeSec": 1209600,
    "cpuModel": "AMD EPYC 7543P", "ips": ["10.20.1.11"], "displayName": "web-01 (Frankfurt)"
  },
  "packages": {
    "manager": "dpkg",
    "hash": "sha256:9b1f…",
    "full": false,
    "added":   [{ "name": "nginx", "version": "1.27.3-1" }],
    "removed": [{ "name": "apache2", "version": "2.4.58-1" }],
    "changed": [{ "name": "openssl", "from": "3.0.13-0ubuntu3.3", "to": "3.0.13-0ubuntu3.4" }]
  }
}
```

- Paketler ada göre tekildir. Aynı adla birden fazla sürüm kuruluysa sürümler sıralanıp `", "` ile birleştirilir.
- `hash` = `"sha256:"` + hex(sha256(adlara göre sıralı `ad + "\t" + sürüm + "\n"` satırları)).
- `full: true` ise tam liste `added` içindedir (ilk gönderim, yeniden kayıt veya sunucu istediğinde).
- Sunucu farkı uygular ve birleşik listenin özetini hesaplar. Tutmazsa cevapta `resyncPackages: true` döner ve ajan
  sıradaki envanterde tam listeyi gönderir. Bu, ajanın davranışını değiştiren **tek** sunucu işaretidir ve yalnızca
  veri gönderir; komut çalıştırmaz.
- `host.displayName` önerilen panel adıdır; boş gönderilirse sunucudaki öneri temizlenir. Değişince envanter
  bekleyen olarak işaretlenir ve sıradaki istekle gider.
- `host.ips` içinde IPv4 adresleri önce gelir; ilk adres panelde ajanın IP'si olarak görünür.

Cevap: `{ "resyncPackages": false, "nextRequestSec": 30 }`

## 5b. Bağlantıyı kesme — `POST /v1/disconnect`

Makinedeki yönetici bağlantıyı yerel arayüzden veya `valtopo-agent disconnect` ile kestiğinde gönderilir (imzalı,
gövde `{}`). Rapor ve envanterle aynı 30 saniye kapısını paylaşır; `429` gelirse ajan `Retry-After` kadar bekleyip
tekrar dener. Sunucu ajanın durumunu `disconnected` yapar ve kaydı silmez (geçmiş ve envanter bağlantısı korunur).
Ardından ajan kimliğini, kuyruğunu ve paket durumunu siler ve **bağımsız** çalışmaya devam eder. Sunucuya
ulaşılamasa da yerel bağlantı kesilir; panel ajanı bu durumda çevrimdışı gösterir.

Bağlantısı kesilmiş ajanın sonraki imzalı istekleri `410 AGENT_GONE` alır. Aynı makine yeni bir tokenla (Token ID +
Token Secret) yeniden kaydolabilir.

## 5c. Bağlantı isteğe bağlıdır

- **Bağımsız:** kayıt yok. Ajan veri toplar, yerel arayüzde gösterir; hiçbir istek göndermez, kuyruğa da yazmaz.
- **Bağlı:** yukarıdaki protokol.
- **Duraklatılmış:** kayıt durur ama hiçbir şey kuyruğa yazılmaz ve gönderilmez (sunucu ajanı 105 sn sonra
  çevrimdışı gösterir). Sürdürülünce yalnızca o andan sonraki ölçümler gider.

Bu kararların hepsi makinede verilir; sunucunun ajana bağlanma, duraklatma veya bağlantıyı kesmeyi engelleme yolu yoktur.

## 6. Bağlantı kopması

- Gönderilemeyen ölçümler SQLite `outbox` tablosunda bekler.
- Sınır: 50 MB veya 7 gün; dolarsa **en eski ölçümler** silinir. Envanter kuyrukta değil, en güncel hâliyle tutulur.

## 7. Çevrimdışı ve iptal

- Sunucu, 3 rapor aralığı (+15 sn) boyunca istek gelmeyen ajanı **çevrimdışı** yapar.
- Panelden iptal edilen ajan sonraki isteğinde `410` alır ve gönderimi durdurur. Yerel arayüzdeki **Bakım → Yeniden
  kaydol** ekranından iptalden sonra üretilmiş bir tokenla tekrar kaydolabilir.

## 8. Sürümleme

Alan eklemek geriye uyumludur; sunucu ve ajan bilmedikleri alanları yok sayar. Alan silmek veya anlamını değiştirmek
yeni bir protokol sürümü (`/v2`) gerektirir. 1.0 sürümüyle `v1` dondurulur.
