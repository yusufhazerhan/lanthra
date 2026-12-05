// Package plain is the plain-language layer (F6): it recognises an issue from its technical
// signs and describes it so someone who does not read code understands what broke.
// No AI call: rules and templates only. When nothing matches it says so instead of guessing
// (docs/07-hata-ve-istem.md §9, §9.1).
package plain

import (
	"regexp"
	"strconv"
	"strings"
)

// Input is what the catalog looks at.
type Input struct {
	Kind          string // hata, http, tarayici
	ErrorType     string
	Message       string
	HTTPStatus    int
	StepKind      string // ekran, istek, veri, dis, ...
	StepTechnical string // "POST /api/siparis", "select urunler", "POST 127.0.0.1/odeme"
	Screen        string
	// FailedSteps lists the other failing steps of the run (kind|technical|status), so an
	// app error caused by an external service can be described as such.
	FailedSteps []string
}

// Match is a catalog hit: rule id plus the values its templates need.
type Match struct {
	ID         string            `json:"id"`
	Confidence string            `json:"confidence"` // kesin, olasi
	Vars       map[string]string `json:"vars"`
}

// Text is one language's rendering.
type Text struct {
	Title string `json:"title"`          // ≤ 60 characters, no technical terms, does not blame
	What  string `json:"what"`           // one sentence: what the user saw
	Cause string `json:"cause"`          // likely cause; never stated as certain
	Hint  string `json:"hint,omitempty"` // for the agent prompt (F7)
}

// Description is what the API returns.
type Description struct {
	CatalogID  string `json:"catalog_id,omitempty"`
	Confidence string `json:"confidence"` // kesin, olasi, tanimsiz
	TR         Text   `json:"tr"`
	EN         Text   `json:"en"`
	Known      bool   `json:"known"`
}

type rule struct {
	id         string
	confidence string
	match      func(in Input) (map[string]string, bool)
	tr, en     Text
}

var (
	identRe     = regexp.MustCompile(`^[\p{L}\p{N}_.$-]{1,64}$`)
	nullRead    = regexp.MustCompile(`(?i)cannot read propert(?:y|ies) of (?:null|undefined)(?: \(reading '([^']+)'\))?|null ?reference|nullpointer`)
	notDefined  = regexp.MustCompile(`(?i)\b(\w+) is not (?:defined|a function)`)
	uniqueViol  = regexp.MustCompile(`(?i)23505|duplicate key|unique constraint failed|violates unique constraint`)
	constraint  = regexp.MustCompile(`(?i)unique constraint "?(\w+)"?`)
	fkViol      = regexp.MustCompile(`(?i)23503|23502|foreign key constraint|not-null constraint|null value in column`)
	schemaMiss  = regexp.MustCompile(`(?i)42703|42P01|column .* does not exist|relation .* does not exist|no such (column|table)|could not find the '?(\w+)'? column`)
	rlsDenied   = regexp.MustCompile(`(?i)42501|row-level security|permission denied for table`)
	timeout     = regexp.MustCompile(`(?i)timeout|timed out|ETIMEDOUT|aborted due to timeout`)
	connRefused = regexp.MustCompile(`(?i)ECONNREFUSED|connection refused|fetch failed|could not connect|ENOTFOUND|getaddrinfo`)
	envMissing  = regexp.MustCompile(`\b([A-Z][A-Z0-9]*_[A-Z0-9_]+)\b.*(?i:tanımlı değil|not (?:set|defined)|missing|is undefined|eksik)|(?i:missing required environment variable)\s*:?\s*([A-Z0-9_]+)?`)
	badJSON     = regexp.MustCompile(`(?i)in JSON at position|Unexpected token .* in JSON|is not valid JSON|JSON\.parse|Unexpected end of JSON input|Expected .* in JSON`)
	heap        = regexp.MustCompile(`(?i)heap out of memory|OutOfMemory`)
	recursion   = regexp.MustCompile(`(?i)maximum call stack|stackoverflow|too many re-renders`)
	moduleMiss  = regexp.MustCompile(`(?i)cannot find module|ERR_MODULE_NOT_FOUND|module not found`)
	hydration   = regexp.MustCompile(`(?i)hydration failed|did not match.*server|hydration mismatch|text content does not match`)
	networkBrw  = regexp.MustCompile(`(?i)failed to fetch|NetworkError|ERR_CONNECTION`)
	extStatus   = regexp.MustCompile(`^dis\|([^|]+)\|(\d{3})$`)
)

var rules = []rule{
	{id: "bos_deger", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			m := nullRead.FindStringSubmatch(in.Message)
			if m == nil && !strings.Contains(in.ErrorType, "NullReference") && !strings.Contains(in.ErrorType, "NullPointer") {
				return nil, false
			}
			v := map[string]string{}
			if m != nil && m[1] != "" {
				v["alan"] = m[1]
			}
			return v, true
		},
		tr: Text{Title: "Beklenen bir bilgi boş geldi",
			What:  "{yer} çalışırken kod, orada olması gereken bir bilginin boş olduğunu gördü ve durdu.",
			Cause: "Bazı kayıtlarda bir alan boş olabilir ya da bir istek beklenen veriyi döndürmemiş olabilir; kod bu durumu karşılamıyor olabilir.",
			Hint:  "Hata, boş (null/undefined) bir değer üzerinde işlem yapılırken oluştu{alan_tr}. Değerin neden boş geldiğini bul ve boş durumunu güvenli biçimde ele al; yalnızca hatayı susturma."},
		en: Text{Title: "Something expected came back empty",
			What:  "While {yer} ran, the code found that a value it needed was empty and stopped.",
			Cause: "Some records may have an empty field, or a request may not have returned the expected data; the code may not handle that case.",
			Hint:  "The error happened while operating on a null/undefined value{alan_en}. Find why the value is empty and handle the empty case safely; do not just silence the error."}},

	{id: "tanimsiz", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			m := notDefined.FindStringSubmatch(in.Message)
			if m == nil {
				return nil, false
			}
			return map[string]string{"ad": m[1]}, true
		},
		tr: Text{Title: "Kod var olmayan bir şeyi çağırdı", What: "{yer} sırasında kod, tanımlı olmayan \"{ad}\" adını kullanmaya çalıştı.",
			Cause: "Bir ad yanlış yazılmış, bir içe aktarma eksik ya da bir değer beklenen türde olmayabilir.",
			Hint:  "\"{ad}\" tanımlı değil ya da işlev değil. İçe aktarmayı, yazımı ve değerin türünü denetle."},
		en: Text{Title: "The code called something that does not exist", What: "During {yer}, the code tried to use \"{ad}\", which is not defined.",
			Cause: "A name may be misspelled, an import may be missing, or a value may not be the expected type.",
			Hint:  "\"{ad}\" is not defined or not a function. Check the import, spelling and the value's type."}},

	{id: "benzersizlik", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			if !uniqueViol.MatchString(in.Message) {
				return nil, false
			}
			v := map[string]string{}
			if m := constraint.FindStringSubmatch(in.Message); m != nil {
				v["kisit"] = m[1]
			}
			return v, true
		},
		tr: Text{Title: "Aynı kayıt ikinci kez eklenmek istendi", What: "{yer} sırasında veritabanı, zaten var olan bir kaydı tekrar eklemeyi reddetti.",
			Cause: "Aynı işlem iki kez çalışmış (çift tıklama, yeniden deneme) ya da kod aynı kaydı iki kez yazıyor olabilir.",
			Hint:  "Veritabanı benzersizlik kısıtı ihlal edildi{kisit_tr}. Aynı kaydın neden iki kez yazıldığını bul; gerekiyorsa işlemi tekrarlanabilir (idempotent) yap."},
		en: Text{Title: "The same record was added twice", What: "During {yer}, the database refused to add a record that already exists.",
			Cause: "The same operation may have run twice (double click, retry), or the code may write the same record twice.",
			Hint:  "A database unique constraint was violated{kisit_en}. Find why the record is written twice; make the operation idempotent if needed."}},

	{id: "eksik_kayit", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, fkViol.MatchString(in.Message) },
		tr: Text{Title: "Kayıt eksik ya da bağlı olduğu kayıt yok", What: "{yer} sırasında veritabanı, eksik ya da bağlantısı kopuk bir kaydı kabul etmedi.",
			Cause: "Zorunlu bir alan boş gönderilmiş ya da bağlı olduğu kayıt silinmiş olabilir.",
			Hint:  "Yabancı anahtar ya da boş olamaz kısıtı ihlal edildi. Gönderilen alanları ve ilişkili kaydın varlığını denetle."},
		en: Text{Title: "A record is incomplete or points to nothing", What: "During {yer}, the database rejected a record that is incomplete or linked to a missing one.",
			Cause: "A required field may have been sent empty, or the related record may have been deleted.",
			Hint:  "A foreign key or not-null constraint was violated. Check the fields sent and that the related record exists."}},

	{id: "sema", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, schemaMiss.MatchString(in.Message) },
		tr: Text{Title: "Veritabanında beklenen alan ya da tablo yok", What: "{yer} sırasında kod, veritabanında bulunmayan bir alanı ya da tabloyu kullanmaya çalıştı.",
			Cause: "Kod değişti ama veritabanı göçü (migration) uygulanmamış olabilir.",
			Hint:  "Kodun beklediği sütun/tablo veritabanında yok. Eksik göçü yaz ya da uygula; kodu şemayla uyumlu hâle getir."},
		en: Text{Title: "A field or table the code expects is missing", What: "During {yer}, the code used a field or table the database does not have.",
			Cause: "The code changed but the database migration may not have been applied.",
			Hint:  "The column/table the code expects does not exist. Write or apply the missing migration; align the code with the schema."}},

	{id: "veri_kurali", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) { return nil, rlsDenied.MatchString(in.Message) },
		tr: Text{Title: "Veritabanı kuralı bu işleme izin vermedi", What: "{yer} sırasında veritabanının erişim kuralı bu kaydı okumaya ya da yazmaya izin vermedi.",
			Cause: "Supabase satır düzeyi güvenlik (RLS) politikası bu kullanıcıya izin vermiyor olabilir.",
			Hint:  "RLS ya da tablo izni isteği engelledi. Politikayı ve isteğin hangi rolle yapıldığını denetle; güvenliği kapatarak çözme."},
		en: Text{Title: "A database rule blocked this action", What: "During {yer}, the database's access rule did not allow reading or writing this record.",
			Cause: "A Supabase row-level security (RLS) policy may not allow this user.",
			Hint:  "RLS or a table permission blocked the request. Check the policy and which role made the request; do not fix it by disabling security."}},

	{id: "eksik_ayar", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			m := envMissing.FindStringSubmatch(in.Message)
			if m == nil {
				return nil, false
			}
			name := m[1]
			if name == "" {
				name = m[2]
			}
			return map[string]string{"ayar": name}, true
		},
		tr: Text{Title: "Gerekli bir ayar tanımlı değil", What: "{yer} sırasında uygulama \"{ayar}\" ayarını aradı ama bulamadı.",
			Cause: "Ortam değişkeni .env dosyasında ya da barındırma ayarlarında tanımlanmamış olabilir.",
			Hint:  "\"{ayar}\" ortam değişkeni tanımlı değil. .env.example'a ve barındırmanın ayarlarına ekle; değeri koda gömme."},
		en: Text{Title: "A required setting is missing", What: "During {yer}, the app looked for the \"{ayar}\" setting and did not find it.",
			Cause: "The environment variable may be missing from the .env file or the hosting settings.",
			Hint:  "The \"{ayar}\" environment variable is not set. Add it to .env.example and the hosting settings; do not hard-code the value."}},

	{id: "dis_servis", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			for _, f := range in.FailedSteps {
				if m := extStatus.FindStringSubmatch(f); m != nil {
					if code, _ := strconv.Atoi(m[2]); code >= 500 {
						return map[string]string{"servis": m[1]}, true
					}
				}
			}
			if in.StepKind == "dis" && in.HTTPStatus >= 500 {
				return map[string]string{"servis": hostOf(in.StepTechnical)}, true
			}
			return nil, false
		},
		tr: Text{Title: "Kullandığın dış hizmet hata verdi", What: "{yer} sırasında \"{servis}\" hizmeti bir hata döndürdü ve işlem tamamlanamadı.",
			Cause: "Dış hizmet geçici olarak çökmüş olabilir ya da ona gönderilen istek hatalı olabilir.",
			Hint:  "\"{servis}\" 5xx döndü. Hatanın kullanıcıya düzgün yansıdığından, gerekiyorsa yeniden denendiğinden ve yarım kalan kayıt bırakılmadığından emin ol."},
		en: Text{Title: "An outside service returned an error", What: "During {yer}, the \"{servis}\" service returned an error and the action could not finish.",
			Cause: "The outside service may be down for a moment, or the request sent to it may be wrong.",
			Hint:  "\"{servis}\" returned 5xx. Make sure the failure is shown to the user properly, retried if appropriate, and leaves no half-written records."}},

	{id: "zaman_asimi", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			if timeout.MatchString(in.Message) || strings.Contains(in.ErrorType, "Timeout") || in.HTTPStatus == 504 {
				return map[string]string{}, true
			}
			return nil, false
		},
		tr: Text{Title: "İşlem çok uzun sürdü ve yarıda kesildi", What: "{yer} beklenen süre içinde yanıt vermedi ve kesildi.",
			Cause: "Çağrılan servis yavaş ya da yanıt vermiyor olabilir.",
			Hint:  "Çağrı zaman aşımına uğradı. Karşı tarafın neden yavaş olduğunu incele; zaman aşımını büyütmek tek başına çözüm değil, kullanıcıya anlaşılır bir sonuç göster."},
		en: Text{Title: "It took too long and was cut off", What: "{yer} did not answer in time and was stopped.",
			Cause: "The service being called may be slow or not answering.",
			Hint:  "The call timed out. Look at why the other side is slow; raising the timeout alone is not a fix, and the user should see a clear result."}},

	{id: "baglanti", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) {
			if in.Kind == "tarayici" || !connRefused.MatchString(in.Message) {
				return nil, false
			}
			return map[string]string{}, true
		},
		tr: Text{Title: "Uygulamanın bir parçasına ulaşılamıyor", What: "{yer} sırasında uygulama bağlanması gereken yere bağlanamadı.",
			Cause: "Veritabanı ya da çağrılan servis kapalı olabilir, ya da adresi yanlış ayarlanmış olabilir.",
			Hint:  "Bağlantı kurulamadı (bağlantı reddedildi ya da adres çözülemedi). Hedef servisin çalıştığını ve adres ayarının doğru olduğunu denetle."},
		en: Text{Title: "A part of the app cannot be reached", What: "During {yer}, the app could not connect to where it needed to.",
			Cause: "The database or the called service may be down, or its address may be set wrong.",
			Hint:  "Could not connect (connection refused or address not resolved). Check that the target service runs and its address setting is right."}},

	{id: "gecersiz_json", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			return nil, badJSON.MatchString(in.Message) || (in.ErrorType == "SyntaxError" && strings.Contains(in.Message, "JSON"))
		},
		tr: Text{Title: "Beklenen veri yerine başka bir şey geldi", What: "{yer} sırasında gelen yanıt okunamadı; beklenen biçimde değildi.",
			Cause: "Karşı taraf hata sayfası, boş ya da yarım bir yanıt göndermiş olabilir.",
			Hint:  "Yanıt JSON olarak ayrıştırılamadı. Ayrıştırmadan önce yanıtın durum kodunu ve türünü denetle; bozuk yanıtı anlaşılır bir hataya çevir."},
		en: Text{Title: "Something other than the expected data came back", What: "During {yer}, the response could not be read; it was not in the expected format.",
			Cause: "The other side may have sent an error page, an empty or a partial response.",
			Hint:  "The response could not be parsed as JSON. Check the status code and content type before parsing; turn a broken response into a clear error."}},

	{id: "bellek", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) {
			return nil, heap.MatchString(in.Message) || heap.MatchString(in.ErrorType)
		},
		tr: Text{Title: "Uygulamanın belleği doldu", What: "{yer} sırasında uygulama kullanabileceği belleğin tamamını kullandı.", Cause: "Çok büyük bir veri tek seferde yükleniyor ya da bellek sızıntısı olabilir.", Hint: "Bellek tükendi. Büyük verileri parça parça işle; sızıntı olup olmadığını incele."},
		en: Text{Title: "The app ran out of memory", What: "During {yer}, the app used all the memory it can.", Cause: "Very large data may be loaded at once, or memory may be leaking.", Hint: "Out of memory. Process large data in chunks; check for leaks."}},

	{id: "sonsuz_dongu", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, recursion.MatchString(in.Message) },
		tr:    Text{Title: "Kod kendini durmadan çağırdı", What: "{yer} sırasında kod kendi kendini çağırmaktan çıkamadı.", Cause: "Bir döngünün ya da yeniden çizimin durma koşulu eksik olabilir.", Hint: "Sonsuz özyineleme ya da yeniden çizim döngüsü. Durma koşulunu ve durum güncellemelerinin tetiklenme yerini incele."},
		en:    Text{Title: "The code kept calling itself", What: "During {yer}, the code could not stop calling itself.", Cause: "A loop or re-render may be missing its stop condition.", Hint: "Infinite recursion or re-render loop. Check the stop condition and where state updates are triggered."}},

	{id: "modul_yok", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, moduleMiss.MatchString(in.Message) },
		tr:    Text{Title: "Gerekli bir parça yüklenemedi", What: "{yer} sırasında uygulama gereken bir dosyayı ya da paketi bulamadı.", Cause: "Paket kurulmamış ya da içe aktarma yolu yanlış olabilir.", Hint: "Modül bulunamadı. package.json'ı, kurulumu ve içe aktarma yolunu denetle."},
		en:    Text{Title: "A required piece could not be loaded", What: "During {yer}, the app could not find a file or package it needs.", Cause: "The package may not be installed, or the import path may be wrong.", Hint: "Module not found. Check package.json, the install and the import path."}},

	{id: "hydration", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, hydration.MatchString(in.Message) },
		tr:    Text{Title: "Sayfa sunucuda ve tarayıcıda farklı çizildi", What: "{yer} açılırken sunucunun hazırladığı içerik tarayıcıdakiyle uyuşmadı.", Cause: "Tarih, rastgele sayı ya da yalnız tarayıcıda olan bir bilgi çizimde kullanılıyor olabilir.", Hint: "Hydration uyuşmazlığı. Sunucu ile istemcide farklı sonuç veren değerleri (Date, Math.random, window) çizimden çıkar ya da istemciye taşı."},
		en:    Text{Title: "The page rendered differently on server and browser", What: "When {yer} opened, the server's content did not match the browser's.", Cause: "A date, random number or browser-only value may be used while rendering.", Hint: "Hydration mismatch. Move values that differ between server and client (Date, Math.random, window) out of render or to the client."}},

	{id: "ag", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) {
			return nil, in.Kind == "tarayici" && networkBrw.MatchString(in.Message) || (in.Kind == "http" && in.HTTPStatus == 0)
		},
		tr: Text{Title: "İstek sunucuya ulaşamadı", What: "{yer} sırasında tarayıcı isteği gönderemedi.", Cause: "Sunucu kapalı, adres yanlış ya da tarayıcı isteği engellemiş (CORS) olabilir.", Hint: "Tarayıcı isteği tamamlayamadı. Sunucunun çalıştığını, adresi ve CORS ayarlarını denetle."},
		en: Text{Title: "The request did not reach the server", What: "During {yer}, the browser could not send the request.", Cause: "The server may be down, the address wrong, or the browser blocked it (CORS).", Hint: "The browser could not complete the request. Check that the server runs, the address, and CORS settings."}},

	// HTTP rules last: an exception with a known cause wins over the status code.
	{id: "giris_gerekli", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) { return nil, in.Kind == "http" && in.HTTPStatus == 401 },
		tr:    Text{Title: "Bu işlem için giriş gerekiyor", What: "{yer} sırasında sunucu, giriş yapılmadığı için işlemi reddetti.", Cause: "Kullanıcı giriş yapmamış, oturumu sona ermiş ya da oturum bilgisi isteğe eklenmemiş olabilir.", Hint: "İstek 401 aldı. Ekran girişsiz kullanıcıya bu işlemi sunmamalı ya da oturum bilgisi isteğe eklenmeli; girişli kullanıcıda oluyorsa oturum doğrulamasını incele."},
		en:    Text{Title: "This action needs you to be signed in", What: "During {yer}, the server refused the action because nobody was signed in.", Cause: "The user may not be signed in, the session may have expired, or the session was not sent with the request.", Hint: "The request got 401. The screen should not offer this action to signed-out users, or the session must be sent; if it happens while signed in, check session validation."}},
	{id: "yetki_yok", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) { return nil, in.Kind == "http" && in.HTTPStatus == 403 },
		tr:    Text{Title: "Bu işlem için yetki yok denildi", What: "{yer} sırasında sunucu bu kullanıcının bu işlemi yapamayacağını söyledi.", Cause: "Kullanıcının rolü yetmiyor ya da bir yetki kuralı fazla sıkı olabilir.", Hint: "İstek 403 aldı. Yetki kuralını ve kullanıcının rolünü denetle; kuralı gevşetmeden önce doğru davranışın ne olduğunu belirle."},
		en:    Text{Title: "Told this action is not allowed", What: "During {yer}, the server said this user may not do this.", Cause: "The user's role may not be enough, or a permission rule may be too strict.", Hint: "The request got 403. Check the permission rule and the user's role; decide the intended behaviour before loosening it."}},
	{id: "adres_yok", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, in.Kind == "http" && in.HTTPStatus == 404 },
		tr:    Text{Title: "Ekranın çağırdığı adres yok", What: "{yer} sırasında ekran, uygulamada olmayan bir adrese istek gönderdi.", Cause: "Adres yanlış yazılmış ya da sunucudaki rota taşınmış/silinmiş olabilir.", Hint: "İstek 404 aldı: {istek}. Ekrandaki çağrının yolunu sunucudaki rotalarla karşılaştır ve uyumlu hâle getir."},
		en:    Text{Title: "The screen called an address that does not exist", What: "During {yer}, the screen sent a request to an address the app does not have.", Cause: "The address may be misspelled, or the server route may have moved or been removed.", Hint: "The request got 404: {istek}. Compare the call's path with the server's routes and make them match."}},
	{id: "hiz_siniri", confidence: "kesin",
		match: func(in Input) (map[string]string, bool) { return nil, in.Kind == "http" && in.HTTPStatus == 429 },
		tr:    Text{Title: "Çok sık istek gönderildi", What: "{yer} sırasında karşı taraf çok sık istek geldiği için yanıt vermedi.", Cause: "Bir döngü ya da tekrar eden çizim aynı isteği çok kez gönderiyor olabilir.", Hint: "429 alındı. İsteğin neden bu kadar sık gittiğini bul; gerekiyorsa önbellek ya da bekleme ekle."},
		en:    Text{Title: "Too many requests were sent", What: "During {yer}, the other side stopped answering because requests came too often.", Cause: "A loop or a repeating render may send the same request many times.", Hint: "Got 429. Find why the request is sent so often; add caching or backoff if needed."}},
	{id: "sunucu_coktu", confidence: "olasi",
		match: func(in Input) (map[string]string, bool) { return nil, in.Kind == "http" && in.HTTPStatus >= 500 },
		tr:    Text{Title: "Sunucu bu isteği işlerken çöktü", What: "{yer} sırasında sunucu bir hata döndürdü.", Cause: "Sunucu kodunda yakalanmayan bir hata olabilir; ayrıntı sunucu günlüğünde olabilir.", Hint: "Sunucu {durum} döndü ama istisna kaydı yok. İşleyicide hatanın nerede oluştuğunu bul ve anlamlı bir hata ilet."},
		en:    Text{Title: "The server crashed while handling this", What: "During {yer}, the server returned an error.", Cause: "There may be an uncaught error in the server code; the details may be in the server log.", Hint: "The server returned {durum} with no exception recorded. Find where the handler fails and return a meaningful error."}},
}

// Describe matches an issue against the catalog and fills the texts. The second value says
// whether a rule matched.
func Describe(in Input) (Match, bool) {
	for _, r := range rules {
		vars, ok := r.match(in)
		if !ok {
			continue
		}
		if vars == nil {
			vars = map[string]string{}
		}
		for k, v := range vars {
			if !identRe.MatchString(v) {
				delete(vars, k) // app text that is not a field or constraint name stays out (F13.7)
			}
		}
		return Match{ID: r.id, Confidence: r.confidence, Vars: vars}, true
	}
	return Match{}, false
}

// Render turns a stored match (or no match) into texts for both languages.
func Render(m *Match, in Input) Description {
	vars := map[string]string{
		"yer_tr": PlaceTR(in.StepKind, in.StepTechnical, in.Screen),
		"yer_en": PlaceEN(in.StepKind, in.StepTechnical, in.Screen),
		"istek":  in.StepTechnical,
		"durum":  strconv.Itoa(in.HTTPStatus),
	}
	if m == nil || m.ID == "" {
		tr := Text{Title: capitalize(vars["yer_tr"], "tr") + " sırasında beklenmeyen bir hata",
			What:  "Uygulamanın verdiği teknik ileti teknik ayrıntılarda.",
			Cause: "Bu hata türünü henüz tanımıyorum. Ajan ayrıntıya bakıp açıklayabilir."}
		en := Text{Title: "Unexpected error during " + vars["yer_en"],
			What:  "The app's technical message is in the technical details.",
			Cause: "I don't recognise this kind of error yet. Your agent can read the details and explain it."}
		return Description{Confidence: "tanimsiz", TR: tr, EN: en}
	}
	for k, v := range m.Vars {
		vars[k] = v
	}
	if a := m.Vars["alan"]; a != "" {
		vars["alan_tr"], vars["alan_en"] = " ('"+a+"' okunurken)", " (while reading '"+a+"')"
	}
	if k := m.Vars["kisit"]; k != "" {
		vars["kisit_tr"], vars["kisit_en"] = " ("+k+")", " ("+k+")"
	}
	var r *rule
	for i := range rules {
		if rules[i].id == m.ID {
			r = &rules[i]
		}
	}
	if r == nil {
		return Render(nil, in)
	}
	return Description{CatalogID: m.ID, Confidence: m.Confidence, Known: true,
		TR: fill(r.tr, vars, "tr"), EN: fill(r.en, vars, "en")}
}

var placeholder = regexp.MustCompile(`\{(\w+)\}`)

func fill(t Text, vars map[string]string, lang string) Text {
	f := func(s string) string {
		out := placeholder.ReplaceAllStringFunc(s, func(p string) string {
			k := p[1 : len(p)-1]
			if v, ok := vars[k+"_"+lang]; ok {
				return v
			}
			return vars[k]
		})
		return capitalize(out, lang)
	}
	return Text{Title: f(t.Title), What: f(t.What), Cause: f(t.Cause), Hint: f(t.Hint)}
}

// capitalize upper-cases the first letter; Turkish maps i → İ, English i → I.
func capitalize(s, lang string) string {
	for i, r := range s {
		up := strings.ToUpper(string(r))
		if r == 'i' && lang == "tr" {
			up = "İ"
		}
		return up + s[i+len(string(r)):]
	}
	return s
}

func hostOf(tech string) string {
	parts := strings.Fields(tech)
	if len(parts) < 2 {
		return tech
	}
	h := parts[1]
	if i := strings.IndexByte(h, '/'); i >= 0 {
		h = h[:i]
	}
	return h
}
