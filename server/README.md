# server

Lanthra'nın yerel sunucusu: Go ile yazılmış tek ikili dosya. Gereken: Go 1.25 veya üstü. CGO gerekmez (F0.8).

## Çalıştırma

```
cd server
go run ./cmd/lanthra
```

Varsayılanlar: panel ve API `http://127.0.0.1:4400`, OTLP/HTTP hem `4400` hem `4318` portunda, veri `~/.lanthra/data/lanthra.db`.

| Ortam değişkeni | Varsayılan | Anlamı |
|-----------------|-----------|--------|
| `LANTHRA_MODE` | `local` | `local`: yalnız 127.0.0.1, giriş yok. `server`: giriş, alım anahtarları, denetim kaydı (aşağıda) |
| `LANTHRA_BIND` | `127.0.0.1` | Dinlenen adres. Yerel kipte 127.0.0.1 dışı reddedilir (konteyner hariç); dışa açmak için `LANTHRA_MODE=server` |
| `LANTHRA_PORT` | `4400` | API, OTLP/HTTP (ileride arayüz ve MCP) |
| `LANTHRA_OTLP_PORT` | `4318` | Standart OTLP/HTTP portu; `0` kapatır |
| `LANTHRA_DATA_DIR` | `~/.lanthra/data` | SQLite dosyasının klasörü |
| `LANTHRA_PROJECT` | `varsayilan` | `lanthra.project` göndermeyen veriler için proje |
| `LANTHRA_ENV` | `yerel` (sunucu kipinde `canli`) | Ortam bildirmeyen veriler için ortam |
| `LANTHRA_RETENTION_HOURS` | `72` | Ham verinin saklanma süresi |
| `LANTHRA_MAX_BODY_MB` | `16` | OTLP gövde sınırı |
| `LANTHRA_ALLOWED_ORIGINS` | yerel kökenler | Tarayıcıdan gönderime izinli kökenler, virgülle |
| `LANTHRA_LANG` | `en` | Ajana giden istemin dili (`en`, `tr`) |
| `LANTHRA_TRUSTED_PROXIES` | boş | Ters vekil adresleri (IP ya da CIDR, virgülle). Yalnız bunlardan gelen `X-Forwarded-*` başlıklarına güvenilir |
| `LANTHRA_SAMPLING` | sunucu kipinde `on`, yerelde `off` | Kuyruk örnekleme (aşağıda) |
| `LANTHRA_SAMPLE_BASE_RATE` | `0.05` | Sıradan izlerden tutulan pay |
| `LANTHRA_SAMPLE_FLOOR` | `10` | Akış başına saatte hep tutulan iz sayısı |
| `LANTHRA_SLOW_MS` | `3000` | Bu süreyi aşan izler hep tutulur |
| `LANTHRA_PROJECT_SPANS_PER_SEC` | sunucu kipinde `2000`, yerelde `0` (sınırsız) | Proje başına alım kotası; aşılınca 429 + `Retry-After` |
| `LANTHRA_MAX_DISK_MB` | `0` (sınırsız) | Veritabanı bu boyutu aşarsa en eski ham veri silinir; %80'de uyarı |
| `LANTHRA_TLS_CERT`, `LANTHRA_TLS_KEY` | boş | İkisi birlikte verilirse TLS sunucuda sonlanır. Önerilen yol ters vekil |

## Sunucu kipi (F12)

`LANTHRA_MODE=server` ile başlatılan sunucu:

- **İlk açılış:** Hesap yoksa günlüğe tek kullanımlık `kurulum_kodu` yazar. Panel `/welcome` sayfasında bu kodla ilk yönetici oluşturulur. Kod kullanıldıktan sonra geçersizdir.
- **Giriş:** E-posta ve parola. Parola en az 12 karakter, Argon2id ile saklanır. Aynı hesapta 5 başarısız denemeden sonra hesap 15 dakika kilitlenir; bir IP'den 15 dakikada en çok 20 başarısız deneme yapılabilir. Oturum çerezi `HttpOnly`, `Secure` ve `SameSite=Lax`. Oturum boşta 12 saat, en çok 7 gün sürer. Çerezle yapılan değişiklik istekleri aynı kökenden gelmek zorunda.
- **Kişisel belirteç** (`lth_pat_…`): API, MCP ve kancalar için `Authorization: Bearer` başlığıyla kullanılır. Kapsamı `read` ya da `write`; `read` kapsamı MCP'nin yazan araçlarını (`mark_fix_attempted`, `ignore_issue`) da kapatır.
- **Alım anahtarları** proje başınadır:
  - Gizli `lth_sec_…`: OTLP ve sunucu paketleri. `x-lanthra-key` başlığıyla gönderilir; paket `LANTHRA_KEY` değişkeninden okur.
  - Genel `lth_pub_…`: Yalnız `/ingest/browser`. Anahtar `/ingest/browser/<anahtar>` yolunda taşınır; uygulamada `NEXT_PUBLIC_LANTHRA_KEY` olarak verilir.

  Anahtar projeyi belirler: verinin kendi `lanthra.project` alanı yok sayılır. İptal, varsayılan olarak 24 saatlik bekleme süresiyle yapılır; "hemen" seçeneği de vardır.
- **Roller:** `viewer` (görür), `developer` (sorun işlemleri), `admin` (anahtarlar, kişiler, denetim kaydı). Roller şimdilik sunucu genelidir.
- **Denetim kaydı** şunları tutar: girişler (başarısızlar dahil), ilk yönetici, belirteç ve anahtar üretme/iptal, kişi ekleme, parola değişikliği, sorun gönderme ve durum değişikliği. Panelde Ayarlar → Denetim kaydı altında görünür.
- **Kişisel veri:** Her metin alanı depolamadan önce temizlenir: e-posta, TCKN (sağlama haneli), kart (Luhn), IBAN (mod 97), telefon, JWT, `Bearer`, bilinen anahtar önekleri, bağlantı dizgisi parolası, özel anahtar bloğu ve `parola=`/`token=` gibi çiftler. Hata iletilerinde ayrıca yüksek entropili dizgiler (büyük harf, küçük harf ve rakam karışık, en az 32 karakter) maskelenir. IP adresleri kısaltılır (IPv4 /24, IPv6 /48). Kullanıcı kimliği (`enduser.id`, tarayıcıda `lanthra.setUser`) tuzlu özet olarak saklanır; tuz veri klasöründe `kullanici-tuzu` dosyasındadır. Bu dosya silinirse kullanıcıya göre silme eski verileri bulamaz.
- **Kuyruk örnekleme:** Her izin özeti (`flow_runs`) tutulur, böylece sayılar, hata oranları ve doğrulama kesin kalır. İz 30 saniye sessiz kaldıktan sonra karar verilir.
  - Hep tutulanlar: hatalı izler, doğrulama bekleyen akışın izleri, yavaş izler (eşiğin ya da akışın p95'inin üstü), yeni şekiller ve akış başına saatin ilk 10 izi.
  - Gerisi temel oranla tutulur.
  - Atılan izin ham kaydı silinir; sonradan gelen parçaları da atılır.
  - Panelde bu izler "yalnız özet" diye görünür.
- **Baş örnekleme** (uygulamada, isteğe bağlı): `LANTHRA_SAMPLE_RATE` ve `NEXT_PUBLIC_LANTHRA_SAMPLE_RATE` aynı oranla verilir. Sayılar `1/oran` ile büyütülür ve panelde `~` ile "tahmini" diye işaretlenir.
- **Açık kalan uçlar:** `/healthz`, `/api/auth/*`, panel dosyaları ve anahtarla korunan alım uçları. Geri kalan her şey giriş ister.

## Uçlar

| Uç | Ne |
|----|----|
| `POST /v1/traces` | OTLP izleri: protobuf ya da JSON, gzip'li ya da değil |
| `POST /v1/logs`, `/v1/metrics` | Kabul edilir, henüz saklanmaz (F1.5, F1.6) |
| `GET /healthz` | Canlılık |
| `GET /readyz` | Hazır olma: kuyruk doluluğu, depolama, alım sayaçları |
| `POST /api/data/erase` | Bir kişinin verisini sil: `{"session": "..."}` ya da `{"user": "<uygulamanın kullanıcı kimliği>"}` (yönetici) |
| `GET /metrics` | Prometheus biçiminde sunucu ölçümleri (sunucu kipinde okuma belirteci) |
| `POST /ingest/sourcemaps?release=&path=` | Kaynak haritası yükleme (sunucu kipinde gizli anahtar) |
| `GET /api/sourcemaps` | Yüklenmiş sürümler |
| `/mcp?project=&env=` | MCP; proje ve ortam verilmezse sunucunun varsayılanı |
| `GET /api/envs` | Projenin ortamları (panelin ortam seçicisi) |
| `GET /api/auth/state`, `POST /api/auth/{setup,login,logout,password}` | Sunucu kipi girişi |
| `GET/POST /api/tokens`, `DELETE /api/tokens/{id}` | Kişisel belirteçler |
| `GET/POST /api/keys`, `POST /api/keys/{id}/revoke` | Alım anahtarları (yönetici) |
| `GET/POST /api/users`, `GET /api/audit` | Kişiler ve denetim kaydı (yönetici) |
| `GET /api/setup` | Kurulum ekranı: hangi servisler veri gönderiyor, ajan araçları ve kancalar en son ne zaman kullanıldı |
| `POST /api/hooks/{ajan}/{olay}` | Ajan kancası (`user-prompt-submit`, `session-start`): oturuma eklenecek kısa bağlam (docs/09 §3) |
| `GET /api/version` | Sürüm, şema sürümü, panelin gösterdiği proje ve ortam (`lanthra doctor` kullanır) |
| `GET /api/traces?limit=50&project=&env=` | Son izler |
| `GET /api/traces/{trace_id}` | Bir izin bütün span'leri ve istisnaları |
| `POST /ingest/browser` | `@lanthra/browser` olayları (eylem, istek, açılış, hata) |
| `GET /api/flows`, `GET /api/flows/{id}` | Akışlar (F3): adımlar, dallar, son çalıştırmalar |
| `GET /api/issues`, `GET /api/issues/{n}` | Sorunlar (F5): başlık, adım, dosya:satır, olaylar, durum geçmişi |
| `POST /api/issues/{n}/state` | `{"state": "Yok sayıldı"}` ya da `{"state": "yok_sayildi"}`; panelden izinli geçişler |
| `GET /api/issues/{n}/prompt?lang=tr` | Sorunun hazır istemi (uzun, kısa) ve `claude-cli://` / `vscode://` bağlantıları; göndermeden önizleme |
| `POST /api/issues/{n}/dispatch` | `{"via": "baglanti" \| "vscode" \| "kopya" \| "mcp", "note": "…"}`; gönderim kaydı, sorun `Gönderildi` |
| `/mcp` | MCP (streamable HTTP): `get_setup_status`, `list_issues`, `get_issue`, `list_flows`, `get_flow`, `get_trace`, `mark_fix_attempted`, `ignore_issue` |

## Paketler

| Paket | Görev | Durum |
|-------|-------|-------|
| `internal/config` | Ortam değişkenlerinden ayarlar | F1.2 |
| `internal/ingest` | OTLP/HTTP alımı, OTLP/JSON'daki onaltılık kimliklerin doğru çözümü (R53), gzip, boyut sınırı, CORS, 503 + `Retry-After` | F1.3, F1.4, F1.8, F1.9, F1.10 (kısmen) |
| `internal/normalize` | Eski ve yeni OpenTelemetry adlarını tek alana çevirme; Supabase REST çağrılarını veri adımına çevirme; istisna olaylarını ayırma | F1.11, F0.18 |
| `internal/scrub` | Başlıklar, sorgu değerleri, SQL değişmezleri, e-posta ve belirteç maskeleme | F1.12 |
| `internal/store` | Depolama arayüzü, SQLite uygulaması, şema göçleri, yazma kuyruğu, saklama | F1.13–F1.17 |
| `internal/api` | Sağlık ve ham okuma uçları | F1.18, F1.23 |
| `internal/flows`, `flows/engine` | Akış çıkarımı ve artımlı motor | F3 |
| `internal/issues`, `internal/symbolicate` | Sorun kök nedeni, parmak izi, gürültü; stack ayrıştırma ve kaynak haritası çözümü | F5 |
| `internal/plain` | Sade dil kataloğu, adım ve akış adları | F6 |
| `internal/prompt`, `dispatch`, `mcp` | İstem üretimi, ajana gönderim, MCP sunucusu | F7 |
| `internal/perf` | Boş | F8 |

## F1'de kalanlar

OTLP/gRPC (F1.7), günlük ve ölçüm saklama (F1.5, F1.6), istek hızı sınırları (F1.10), Docker imajı ve compose (F1.20, F1.21), gerçek paket gövdeleriyle altın dosya testleri (F1.22).

## Komutlar

| Komut | Ne yapar |
| --- | --- |
| `lanthra` | Sunucuyu başlatır |
| `lanthra backup <klasör>` | Çalışırken tutarlı yedek: veritabanı, kullanıcı tuzu, kaynak haritaları |
| `lanthra restore <klasör> [--force]` | Durmuş sunucuya geri yükler; `--force` mevcut veriyi kenara alır |
| `lanthra health` | `/healthz` denetimi (konteyner HEALTHCHECK) |
| `lanthra version` | Sürüm |

Şema değişen bir sürüme geçilirken eski veritabanının kopyası `lanthra-yukseltme-oncesi-v<N>.db` olarak yanında tutulur (son 3). Canlı kurulum rehberi: [deploy/README.md](../deploy/README.md).
