# Security / Güvenlik

[English](#english) · [Türkçe](#türkçe)

## English

### Reporting a vulnerability

If you have found a security vulnerability, please do not open a public issue. Report it through GitHub's
**Security → Report a vulnerability** (private vulnerability reporting). We will confirm receipt within a few
business days and share the fix and release plan with you.

### Threat model (summary)

| Asset | Protection |
|---|---|
| Agent identity | The Ed25519 private key is generated on the machine and never sent. Linux/macOS: 0600 file, 0700 directory; Windows: DPAPI + an ACL open only to SYSTEM/Administrators/the service account. |
| Enrollment token | Has two parts: the Token ID (`vt_id_…`, not secret) and the Token Secret (`vt_sec_…`, shown once; the server keeps only its SHA-256 hash). It only opens new enrollments; it is time-limited, usage-limited, revocable and bound to a mandatory allowed IP list: even if stolen, it cannot be used from an IP that is not on the list. The agent does not store the token. The documented install commands never put the Token Secret on the command line: called with only the Token ID, the script asks for the secret with hidden terminal input or reads it from the `VALTOPO_TOKEN_SECRET` environment variable, and passes it to the binary through an environment variable as well (it does not appear in `ps` output, shell history or the sudo log). `--token-secret` / `-TokenSecret` remain only as a fallback, and the script warns when they are used. |
| Signed requests | `METHOD \n PATH \n TIME \n sha256(body)` is signed. The server rejects a time outside ±5 min, a second use of the same signature and a second request from the same agent within 30 s. |
| Server compromise | The protocol has no commands; server responses cannot change the agent's behavior (the only signal, `resyncPackages`, merely asks for the full package list). The agent does not follow redirects and limits response bodies to 1 MB. |
| Local UI | 127.0.0.1 only by default. Host header check (DNS rebinding), CSRF token, `SameSite=Strict` + `HttpOnly` cookie that opens nothing without the session token kept in the page's own origin storage (cookies are not port-scoped, so another local port cannot reuse it), login attempt limit (exponentially growing delay after 5 attempts), strict CSP, mandatory HTTPS when exposed. The listen address, port and allowed IP list come only from `config.yaml`, which only the machine administrator can edit (they cannot be changed from the UI); connections from addresses not on the list are closed before TLS/HTTP starts. |
| Connection map and events | Listening ports, remote addresses and the event log stay on the machine only; they have no counterpart in the protocol, and not even the state of the `connections` collector is reported to the server. The agent opens no connection for these features. |
| Releases | Reproducible builds with goreleaser, cosign signatures (GitHub OIDC, keyless), SBOM. The install scripts verify that the signing certificate comes from this repository's release workflow. There is no automatic update. |
| Least privilege | A non-root/non-administrator account (UID 10001 in the Docker image); in the systemd unit `ProtectSystem=strict`, `NoNewPrivileges`, `SystemCallFilter=@system-service`, `MemoryDenyWriteExecute`, a limited `CapabilityBoundingSet`. Extra privileges are granted only by an explicit decision of the administrator. **Membership in the `docker` group, root and LocalSystem are root-equivalent** and remove this model; for containers, a read-only socket proxy or rootless Docker/Podman is recommended ([docs/collectors.md](docs/collectors.md)). |

### Limits enforced by the server

Because the agent is open source, anyone knows the protocol; the limits below are enforced on the server without
trusting the agent:

- At least **30 seconds** between two requests from the same agent (during enrollment, from the same machine) →
  otherwise `429 AGENT_TOO_SOON` + `Retry-After`.
- The token's allowed IP list is checked both at enrollment and on every signed request (after the signature is
  verified, against the token's current list) → an IP not on the list gets `403 AGENT_IP_DENIED`; no data is
  processed.
- Per IP: enrollment 30 per 10 minutes, invalid token 10 per 15 minutes, signed requests 1200 per minute, failed
  signatures 30 per 10 minutes.
- Body: 1 MB on the wire, 8 MB after gzip decompression; the body is not decompressed before the signature is
  verified.
- All fields are validated (ranges, lengths, list sizes); identity errors are collapsed into a single code.

## Türkçe

### Açık bildirimi

Bir güvenlik açığı bulduysanız lütfen herkese açık issue açmayın. GitHub'daki
**Security → Report a vulnerability** (özel güvenlik bildirimi) üzerinden bildirin. Bildirimi aldığımızı birkaç iş
günü içinde doğrular, düzeltme ve yayın planını sizinle paylaşırız.

### Tehdit modeli (özet)

| Varlık | Koruma |
|---|---|
| Ajanın kimliği | Ed25519 özel anahtarı makinede üretilir ve hiç gönderilmez. Linux/macOS: 0600 dosya, 0700 dizin; Windows: DPAPI + yalnızca SYSTEM/Yöneticiler/servis hesabına açık ACL. |
| Kurulum tokenı | İki parçadır: Token ID (`vt_id_…`, gizli değil) ve Token Secret (`vt_sec_…`, bir kez gösterilir, sunucuda SHA-256 özeti tutulur). Yalnızca yeni kayıt açar; süreli, kullanım sınırlı, iptal edilebilir ve zorunlu bir izinli IP listesine bağlıdır: çalınsa bile listede olmayan bir IP'den kullanılamaz. Ajan tokenı saklamaz. Belgelenen kurulum komutlarında Token Secret komut satırında yer almaz: betik yalnızca Token ID ile çağrılınca sırrı terminalden gizli girişle sorar ya da `VALTOPO_TOKEN_SECRET` ortam değişkeninden okur; binary'ye de ortam değişkeniyle geçirir (`ps` çıktısında, kabuk geçmişinde ve sudo kaydında görünmez). `--token-secret` / `-TokenSecret` yalnızca yedek olarak kalır ve kullanıldığında betik uyarır. |
| İmzalı istekler | `METOT \n YOL \n ZAMAN \n sha256(gövde)` imzalanır. Sunucu ±5 dk dışındaki zamanı, aynı imzanın ikinci kullanımını ve aynı ajandan 30 sn içinde gelen ikinci isteği reddeder. |
| Sunucunun ele geçirilmesi | Protokolde komut yoktur; sunucu cevapları ajanın davranışını değiştiremez (tek işaret `resyncPackages`: yalnızca tam paket listesini ister). Ajan yönlendirmeleri izlemez ve cevap gövdesini 1 MB ile sınırlar. |
| Yerel arayüz | Varsayılan yalnızca 127.0.0.1. Host başlığı denetimi (DNS rebinding), CSRF tokenı, `SameSite=Strict` + `HttpOnly` çerez (çerezler porta bağlı olmadığından tek başına bir şey açmaz; sayfanın kendi origin deposunda tutulan oturum anahtarı da gerekir), giriş deneme sınırı (5 denemeden sonra katlanarak artan bekleme), katı CSP, dışarı açılırsa zorunlu HTTPS. Dinleme adresi, port ve izinli IP listesi yalnızca makine yöneticisinin düzenleyebildiği `config.yaml` dosyasından gelir (arayüzden değiştirilemez); listede olmayan adreslerin bağlantısı TLS/HTTP başlamadan kapatılır. |
| Bağlantı haritası ve olaylar | Dinleyen portlar, uzak adresler ve olay kaydı yalnızca makinede kalır; protokolde karşılıkları yoktur ve `connections` toplayıcısının durumu bile sunucuya bildirilmez. Ajan bu özellikler için hiçbir bağlantı açmaz. |
| Sürümler | goreleaser ile tekrarlanabilir derleme, cosign (GitHub OIDC, anahtarsız) imzası, SBOM. Kurulum betikleri imza sertifikasının bu deponun yayın iş akışından geldiğini doğrular. Otomatik güncelleme yoktur. |
| En az yetki | Root/yönetici olmayan hesap (Docker imajında UID 10001); systemd biriminde `ProtectSystem=strict`, `NoNewPrivileges`, `SystemCallFilter=@system-service`, `MemoryDenyWriteExecute`, sınırlı `CapabilityBoundingSet`. Ek yetkiler yalnızca yöneticinin açık kararıyla verilir. **`docker` grubu üyeliği, root ve LocalSystem root eşdeğeridir** ve bu modeli ortadan kaldırır; konteynerler için salt okunur soket vekili veya rootless Docker/Podman önerilir ([docs/collectors.md](docs/collectors.md)). |

### Sunucunun uyguladığı sınırlar

Ajan açık kaynak olduğu için protokolü herkes bilir; aşağıdaki sınırlar ajana güvenmeden sunucuda uygulanır:

- Aynı ajandan (kayıtta aynı makineden) iki istek arasında en az **30 saniye** → aksi hâlde `429 AGENT_TOO_SOON` + `Retry-After`.
- Tokenın izinli IP listesi hem kayıtta hem her imzalı istekte (imza doğrulandıktan sonra, tokenın güncel listesiyle)
  denetlenir → listede olmayan IP'ye `403 AGENT_IP_DENIED`; veri işlenmez.
- IP başına: kayıt 10 dakikada 30, geçersiz token 15 dakikada 10, imzalı istek dakikada 1200, başarısız imza 10 dakikada 30.
- Gövde: kabloda 1 MB, gzip açıldıktan sonra 8 MB; gövde imza doğrulanmadan açılmaz.
- Tüm alanlar doğrulanır (aralıklar, uzunluklar, liste boyutları); kimlik hataları tek koda toplanır.
