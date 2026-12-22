// UI language: English first, Turkish second. Remembered per browser.

type Dict = Record<string, string>;

const en: Dict = {
  flows: 'Flows',
  issues: 'Issues',
  setup: 'Setup',
  local: 'Local',
  agentConnected: 'Agent tools at /mcp',
  flowsLede: '{n} flows ran in the last 24 hours. {e} of them failed at least once.',
  flowsEmpty:
    'No flows yet. Use your app once; every click and screen shows up here within seconds.',
  runs: 'runs',
  errors: 'errors',
  healthy: 'Healthy',
  failing: 'Failing',
  quiet: 'Quiet',
  lane_ekran: 'SCREEN',
  lane_istek: 'REQUEST',
  lane_veri: 'DATA',
  lane_dis: 'EXTERNAL',
  lane_servis: 'SERVICE',
  lane_is: 'JOB',
  brokeHere: 'Breaks here',
  notReached: 'not reached',
  recentRuns: 'Recent runs',
  flowIssue: 'This flow has an open issue',
  openIssue: 'See it and fix it',
  ok: 'OK',
  failed: 'Failed',
  variants: 'Variants',
  issuesLede: '{n} issues need your attention.',
  issuesEmpty: 'No issues. When something breaks, it appears here in plain words.',
  all: 'All',
  open: 'Open',
  times: 'times',
  lastSeen: 'Last seen',
  back: 'Issues',
  whatHappened: 'What happened',
  likelyCause: 'Likely cause',
  certain: 'Certain',
  possible: 'Possible',
  unknown: 'Not recognised',
  where: 'Where it broke',
  yourCode: 'In your code',
  noLocation:
    'Not matched to a line in your code yet. Your agent still gets the flow, the step and the error, which is usually enough to find it.',
  approx: 'approximate',
  whoAffected: 'Who it affects',
  occurrences: 'occurrences',
  sessions: 'sessions today',
  firstSeen: 'First seen',
  technical: 'Technical details',
  technicalNote: 'You do not need to read this; your agent gets it with the prompt.',
  type: 'Type',
  message: 'Message',
  frames: 'Frames',
  prompt: 'Fix it with your agent',
  promptLede:
    'Your agent gets one ready job: the flow, the step where it stopped, the error and the likely file.',
  promptPreview: 'What your agent receives',
  nextTitle: 'What happens next',
  next1: 'Your agent gets the job and makes the fix.',
  next2: 'You use the flow again. Lanthra watches it and needs {n} clean runs.',
  next3: 'Verified. If the break comes back, the issue reopens on its own.',
  nextNow: 'now',
  note: 'Note for the agent (optional)',
  sendClaude: 'Send to Claude Code',
  copy: 'Copy prompt',
  copied: 'Copied. Paste it into your agent.',
  openVSCode: 'Open in VS Code',
  sentNote:
    'Claude Code should open with the prompt filled in; press Enter there. Terminal did not open? Copy the prompt instead.',
  linkMissing:
    'Lanthra does not know where this project is on your computer, so it cannot open Claude Code for you. Copy the prompt and paste it into your agent.',
  localFolder: 'Where is this project on your computer?',
  localFolderHint: '/home/you/project or C:\\Users\\you\\project',
  save: 'Save',
  localFolderLede:
    'This server runs the live app, not your code. Claude Code opens in this folder; it is remembered in this browser only.',
  history: 'History',
  ignore: 'Ignore',
  reopen: 'Reopen',
  setupTitle: 'Connect your app',
  setupLede:
    'Your agent can do all of this for you. Paste one line into Claude Code, Cursor or Codex.',
  setupAsk: 'Ask your agent',
  setupMCP: 'Give your agent Lanthra tools',
  receiving: 'Lanthra is receiving data',
  notReceiving: 'No data yet',
  spans: 'spans stored',
  verify: 'Verification',
  verifyLive:
    'On a live server only runs of a release deployed after the fix count; for seldom-used flows, 24 hours without the error and at least one run also verify it.',
  verifyLede:
    'After your agent fixes it, use the flow once more. Lanthra marks it verified after {n} clean runs.',
  checksTitle: 'What Lanthra can see',
  check_app_server: 'Your app server sends data',
  check_app_server_wait: 'Nothing yet. Restart your dev server after setup, then use the app once.',
  check_browser: 'Clicks and screens arrive from the browser',
  check_browser_wait: 'Nothing yet. Open your app in the browser and click around once.',
  check_locations: 'Problems point to lines in your code',
  check_locations_n: '{n} of {of} open problems have a location in your code.',
  check_locations_na: 'No open problems to check yet.',
  check_agent_tools: 'Your agent uses the Lanthra tools',
  check_agent_tools_wait: 'Not yet. Restart your agent after setup so it loads .mcp.json.',
  check_agent_hooks: 'Your agent hears about new problems',
  check_agent_hooks_wait: 'Not yet. Hooks run when you send your agent a message.',
  lastAt: 'last {t}',
  setupInit: 'Or run it yourself',
  setupInitNote:
    'Shows every change first and changes nothing until you add --yes. Undo with npx lanthra init --undo.',
  setupDoctor: 'Full check from your project folder',
  settings: 'Settings',
  settingsLocalTitle: 'Nothing to set up here on your machine',
  settingsLocalLede:
    'People, tokens, ingest keys and the audit log are for a Lanthra server that watches a live app. Running locally, Lanthra listens only on this computer and needs none of them.',
  settingsLocalLink: 'See how to watch a live app',
  server: 'Server',
  signOut: 'Sign out',
  signIn: 'Sign in',
  signInTitle: 'Sign in to Lanthra',
  email: 'E-mail',
  password: 'Password',
  passwordHint: 'At least 12 characters.',
  name: 'Name',
  welcomeTitle: 'Create the first admin',
  welcomeLede:
    'This Lanthra server has no accounts yet. The one-time setup code is in the server log (look for "kurulum_kodu").',
  setupCode: 'Setup code',
  createAccount: 'Create account',
  accountTitle: 'Your account',
  role_admin: 'Admin',
  role_developer: 'Developer',
  role_viewer: 'Viewer',
  changePassword: 'Change password',
  currentPassword: 'Current password',
  newPassword: 'New password',
  saved: 'Saved.',
  tokensTitle: 'Personal tokens',
  tokensLede:
    'For your agent (MCP), hooks and scripts. Put it in an environment variable, never in a file you commit.',
  tokenName: 'Token name',
  scope: 'Scope',
  scope_read: 'Read only',
  scope_write: 'Read and act on issues',
  days: 'Valid for (days, 0 = no end)',
  create: 'Create',
  revoke: 'Revoke',
  revokeNow: 'Revoke now',
  revoked: 'Revoked',
  showOnce: 'Copy it now. Lanthra keeps only a fingerprint and cannot show it again.',
  lastUsed: 'last used {t}',
  neverUsed: 'never used',
  expires: 'expires {t}',
  endsAt: 'stops working {t}',
  keysTitle: 'Ingest keys',
  keysLede:
    'Each project gets a public key for the browser and a secret key for servers. Rotate by creating a new key and revoking the old one: it keeps working for 24 hours.',
  kind: 'Type',
  kind_public: 'Public (browser)',
  kind_secret: 'Secret (server)',
  project: 'Project',
  environment: 'Environment',
  keyUseSecret: 'On your server: LANTHRA_KEY={k}',
  keyUsePublic: 'In your app build: NEXT_PUBLIC_LANTHRA_KEY={k}',
  usersTitle: 'People',
  addUser: 'Add person',
  role: 'Role',
  auditTitle: 'Audit log',
  auditLede: 'Sign-ins, keys, tokens and issue actions: who, when and from where.',
  when: 'When',
  who: 'Who',
  what: 'What',
  noneYet: 'None yet.',
  sampledOut: 'summary only',
  sampledOutHint: 'Sampling kept only this run summary; the full record was not stored.',
  samplingOn: 'Sampling is on.',
  samplingOnHint:
    'This project used its monthly events, so only some ordinary requests are kept in full. Every error, slow request and fix check is still kept, and every count stays exact.',
  estimatedHint: 'The app samples traces, so this count is estimated from a sample.',
  speed_hizli: 'Fast',
  speed_kabul: 'OK',
  speed_yavas: 'Slow',
  speed_az_ornek: 'Few runs',
  speedHint: 'Typical time (p75 over the last 24 hours). Fast: under 1 s. Slow: over 3 s.',
  kindPerf: 'Slowness',
  readOnly: 'Read only (viewer)',
  readOnlyPrompt: 'Viewers can read the prompt; a developer or admin sends it to the agent.',
  measured: 'Measured',
  target: 'Target',
  repeats: 'Repeats',
  firstRelease: 'First seen in release',
  accessOff: 'access turned off',
  turnOff: 'Turn off access',
  turnOn: 'Turn on access',
  mapsTitle: 'Source maps',
  mapsLede:
    'Releases with uploaded maps, newest first. Upload after each build: npx lanthra sourcemaps upload --delete',
  eraseTitle: "Delete a person's data",
  eraseLede:
    'For privacy requests: removes every recorded trace of one user or browser session in this project. Issues stay. This cannot be undone.',
  eraseBy: 'By',
  eraseUser: "User id (your app's own id)",
  eraseSession: 'Browser session id',
  eraseValue: 'Value',
  eraseButton: 'Delete their data',
  eraseConfirm: 'Delete every recorded trace for "{v}"? This cannot be undone.',
  erased: 'Deleted {n} traces.',
  setupLive: 'Watch your live app',
  setupLiveLede:
    'Run the same server in server mode behind HTTPS: accounts, project keys, sampling that keeps every error, and source maps for production builds.',
  setupLiveLink: 'Deployment guide',
};

const tr: Dict = {
  flows: 'Akışlar',
  issues: 'Sorunlar',
  setup: 'Kurulum',
  local: 'Yerel',
  agentConnected: 'Ajan araçları /mcp adresinde',
  flowsLede: 'Son 24 saatte {n} akış çalıştı. {e} tanesi en az bir kez hata verdi.',
  flowsEmpty:
    'Henüz akış yok. Uygulamanı bir kez kullan; her tıklama ve ekran saniyeler içinde burada görünür.',
  runs: 'çalışma',
  errors: 'hata',
  healthy: 'Sorunsuz',
  failing: 'Hatalı',
  quiet: 'Sessiz',
  lane_ekran: 'EKRAN',
  lane_istek: 'İSTEK',
  lane_veri: 'VERİ',
  lane_dis: 'DIŞ SERVİS',
  lane_servis: 'SERVİS',
  lane_is: 'İŞ',
  brokeHere: 'Burada kırılıyor',
  notReached: 'ulaşılamadı',
  recentRuns: 'Son çalışmalar',
  flowIssue: 'Bu akışta açık bir sorun var',
  openIssue: 'Gör ve düzelt',
  ok: 'Tamam',
  failed: 'Hatalı',
  variants: 'Dallar',
  issuesLede: '{n} sorun senden bir adım bekliyor.',
  issuesEmpty: 'Sorun yok. Bir şey bozulduğunda burada sade dille görünür.',
  all: 'Tümü',
  open: 'Açık',
  times: 'kez',
  lastSeen: 'Son görülme',
  back: 'Sorunlar',
  whatHappened: 'Ne oldu',
  likelyCause: 'Olası neden',
  certain: 'Kesin',
  possible: 'Olası',
  unknown: 'Tanınmıyor',
  where: 'Nerede kırıldı',
  yourCode: 'Senin kodunda',
  noLocation:
    'Henüz kodundaki bir satırla eşleşmedi. Ajanın yine de akışı, adımı ve hatayı alır; bulmak için çoğu zaman bu yeter.',
  approx: 'yaklaşık',
  whoAffected: 'Kimi etkiliyor',
  occurrences: 'olay',
  sessions: 'oturum (bugün)',
  firstSeen: 'İlk görülme',
  technical: 'Teknik ayrıntı',
  technicalNote: 'Bunu okuman gerekmez; ajan istemle birlikte alıyor.',
  type: 'Tür',
  message: 'İleti',
  frames: 'Çerçeveler',
  prompt: 'Ajanınla düzelt',
  promptLede: 'Ajanın hazır bir iş alır: akış, durduğu adım, hata ve olası dosya.',
  promptPreview: 'Ajanının alacağı',
  nextTitle: 'Sonra ne olur',
  next1: 'Ajanın işi alır ve düzeltmeyi yapar.',
  next2: 'Akışı yeniden kullanırsın. Lanthra izler ve {n} temiz çalışma bekler.',
  next3: 'Doğrulandı. Hata geri gelirse sorun kendiliğinden yeniden açılır.',
  nextNow: 'şimdi',
  note: 'Ajana not (isteğe bağlı)',
  sendClaude: "Claude Code'a gönder",
  copy: 'İstemi kopyala',
  copied: 'Kopyalandı. Ajanına yapıştır.',
  openVSCode: "VS Code'da aç",
  sentNote:
    "Claude Code istem dolu olarak açılmalı; orada Enter'a bas. Terminal açılmadı mı? İstemi kopyala.",
  linkMissing:
    "Lanthra bu projenin bilgisayarındaki yerini bilmiyor, bu yüzden Claude Code'u senin için açamıyor. İstemi kopyala ve ajanına yapıştır.",
  localFolder: 'Bu projenin kodu bilgisayarında nerede?',
  localFolderHint: '/home/sen/proje ya da C:\\Users\\sen\\proje',
  save: 'Kaydet',
  localFolderLede:
    'Bu sunucu canlı uygulamayı çalıştırıyor, senin kodunu değil. Claude Code bu klasörde açılır; yalnız bu tarayıcıda hatırlanır.',
  history: 'Geçmiş',
  ignore: 'Yok say',
  reopen: 'Yeniden aç',
  setupTitle: 'Uygulamanı bağla',
  setupLede:
    "Bunların hepsini ajanın senin yerine yapabilir. Claude Code, Cursor ya da Codex'e tek satır yapıştır.",
  setupAsk: 'Ajanına söyle',
  setupMCP: 'Ajanına Lanthra araçlarını ver',
  receiving: 'Lanthra veri alıyor',
  notReceiving: 'Henüz veri yok',
  spans: 'kayıt saklandı',
  verify: 'Doğrulama',
  verifyLive:
    'Canlıda yalnız düzeltmeden sonra dağıtılan sürümün çalıştırmaları sayılır; az kullanılan akışlarda 24 saat hatasız ve en az bir çalıştırma da yeter.',
  verifyLede:
    'Ajan düzelttikten sonra akışı bir kez daha kullan. Lanthra {n} temiz çalışmadan sonra doğrulandı olarak işaretler.',
  checksTitle: 'Lanthra ne görüyor',
  check_app_server: 'Uygulama sunucun veri gönderiyor',
  check_app_server_wait:
    'Henüz yok. Kurulumdan sonra geliştirme sunucunu yeniden başlat, sonra uygulamayı bir kez kullan.',
  check_browser: 'Tıklamalar ve ekranlar tarayıcıdan geliyor',
  check_browser_wait: 'Henüz yok. Uygulamanı tarayıcıda aç ve bir kez gezin.',
  check_locations: 'Sorunlar kodundaki satırları gösteriyor',
  check_locations_n: '{of} açık sorunun {n} tanesinde kodundaki yer bulundu.',
  check_locations_na: 'Denetlenecek açık sorun yok.',
  check_agent_tools: 'Ajanın Lanthra araçlarını kullanıyor',
  check_agent_tools_wait:
    'Henüz değil. .mcp.json yüklensin diye kurulumdan sonra ajanını yeniden başlat.',
  check_agent_hooks: 'Ajanın yeni sorunlardan haberdar oluyor',
  check_agent_hooks_wait: 'Henüz değil. Kancalar ajanına ileti gönderdiğinde çalışır.',
  lastAt: 'son: {t}',
  setupInit: 'Ya da kendin çalıştır',
  setupInitNote:
    'Önce her değişikliği gösterir; --yes eklemeden hiçbir şeyi değiştirmez. Geri almak için npx lanthra init --undo.',
  setupDoctor: 'Proje klasöründen tam denetim',
  settings: 'Ayarlar',
  settingsLocalTitle: 'Bilgisayarında burada ayarlanacak bir şey yok',
  settingsLocalLede:
    'Kişiler, belirteçler, alım anahtarları ve denetim kaydı canlı bir uygulamayı izleyen Lanthra sunucusu içindir. Yerelde Lanthra yalnızca bu bilgisayarı dinler ve bunlara ihtiyaç duymaz.',
  settingsLocalLink: 'Canlı uygulamayı izlemeyi gör',
  server: 'Sunucu',
  signOut: 'Çıkış yap',
  signIn: 'Giriş yap',
  signInTitle: "Lanthra'ya giriş yap",
  email: 'E-posta',
  password: 'Parola',
  passwordHint: 'En az 12 karakter.',
  name: 'Ad',
  welcomeTitle: 'İlk yöneticiyi oluştur',
  welcomeLede:
    'Bu Lanthra sunucusunda henüz hesap yok. Tek kullanımlık kurulum kodu sunucu günlüğünde ("kurulum_kodu").',
  setupCode: 'Kurulum kodu',
  createAccount: 'Hesap oluştur',
  accountTitle: 'Hesabın',
  role_admin: 'Yönetici',
  role_developer: 'Geliştirici',
  role_viewer: 'İzleyici',
  changePassword: 'Parolayı değiştir',
  currentPassword: 'Mevcut parola',
  newPassword: 'Yeni parola',
  saved: 'Kaydedildi.',
  tokensTitle: 'Kişisel belirteçler',
  tokensLede:
    'Ajanın (MCP), kancalar ve betikler için. Ortam değişkenine koy; depoya giren bir dosyaya asla yazma.',
  tokenName: 'Belirteç adı',
  scope: 'Kapsam',
  scope_read: 'Yalnız okuma',
  scope_write: 'Okuma ve sorun işlemleri',
  days: 'Geçerlilik (gün, 0 = süresiz)',
  create: 'Oluştur',
  revoke: 'İptal et',
  revokeNow: 'Hemen iptal et',
  revoked: 'İptal edildi',
  showOnce: 'Şimdi kopyala. Lanthra yalnız parmak izini saklar, bir daha gösteremez.',
  lastUsed: 'son kullanım {t}',
  neverUsed: 'hiç kullanılmadı',
  expires: 'bitiş {t}',
  endsAt: 'çalışmayı bırakır: {t}',
  keysTitle: 'Alım anahtarları',
  keysLede:
    'Her projenin tarayıcı için genel, sunucular için gizli anahtarı olur. Döndürmek için yeni anahtar üret, eskisini iptal et: 24 saat daha çalışır.',
  kind: 'Tür',
  kind_public: 'Genel (tarayıcı)',
  kind_secret: 'Gizli (sunucu)',
  project: 'Proje',
  environment: 'Ortam',
  keyUseSecret: 'Sunucunda: LANTHRA_KEY={k}',
  keyUsePublic: 'Uygulama derlemende: NEXT_PUBLIC_LANTHRA_KEY={k}',
  usersTitle: 'Kişiler',
  addUser: 'Kişi ekle',
  role: 'Rol',
  auditTitle: 'Denetim kaydı',
  auditLede: 'Girişler, anahtarlar, belirteçler ve sorun işlemleri: kim, ne zaman, nereden.',
  when: 'Ne zaman',
  who: 'Kim',
  what: 'Ne',
  noneYet: 'Henüz yok.',
  sampledOut: 'yalnız özet',
  sampledOutHint: 'Örnekleme bu çalışmanın yalnız özetini tuttu; tam kayıt saklanmadı.',
  samplingOn: 'Örnekleme açık.',
  samplingOnHint:
    'Bu proje aylık olaylarını doldurdu; sıradan isteklerin yalnız bir kısmı tam tutuluyor. Her hata, yavaş istek ve düzeltme denetimi yine tutuluyor, bütün sayılar doğru kalıyor.',
  estimatedHint: 'Uygulama izleri örnekliyor; bu sayı örnekten tahmin edildi.',
  speed_hizli: 'Hızlı',
  speed_kabul: 'Kabul edilebilir',
  speed_yavas: 'Yavaş',
  speed_az_ornek: 'Az örnek',
  speedHint: 'Tipik süre (son 24 saatte p75). Hızlı: 1 sn altı. Yavaş: 3 sn üstü.',
  kindPerf: 'Yavaşlık',
  readOnly: 'Salt okuma (izleyici)',
  readOnlyPrompt: 'İzleyiciler istemi okuyabilir; ajana geliştirici ya da yönetici gönderir.',
  measured: 'Ölçülen',
  target: 'Hedef',
  repeats: 'Tekrar',
  firstRelease: 'İlk görüldüğü sürüm',
  accessOff: 'erişim kapalı',
  turnOff: 'Erişimi kapat',
  turnOn: 'Erişimi aç',
  mapsTitle: 'Kaynak haritaları',
  mapsLede:
    'Haritası yüklenmiş sürümler, en yeni önce. Her derlemeden sonra yükle: npx lanthra sourcemaps upload --delete',
  eraseTitle: 'Bir kişinin verisini sil',
  eraseLede:
    'Gizlilik talepleri için: bu projede bir kullanıcının ya da tarayıcı oturumunun bütün kayıtlarını siler. Sorunlar kalır. Geri alınamaz.',
  eraseBy: 'Ölçüt',
  eraseUser: 'Kullanıcı kimliği (uygulamanın kendi kimliği)',
  eraseSession: 'Tarayıcı oturum kimliği',
  eraseValue: 'Değer',
  eraseButton: 'Verisini sil',
  eraseConfirm: '"{v}" için bütün kayıtlar silinsin mi? Geri alınamaz.',
  erased: '{n} iz silindi.',
  setupLive: 'Canlı uygulamanı izle',
  setupLiveLede:
    'Aynı sunucuyu HTTPS arkasında sunucu kipinde çalıştır: hesaplar, proje anahtarları, hiçbir hatayı atmayan örnekleme ve üretim derlemesi için kaynak haritaları.',
  setupLiveLink: 'Canlı kurulum rehberi',
};

function initial(): 'en' | 'tr' {
  try {
    const saved = localStorage.getItem('lanthra.lang');
    if (saved === 'en' || saved === 'tr') return saved;
  } catch {
    /* storage unavailable */
  }
  return 'en';
}

export const i18n = $state({ lang: initial() });

export function setLang(l: 'en' | 'tr') {
  i18n.lang = l;
  try {
    localStorage.setItem('lanthra.lang', l);
  } catch {
    /* ignore */
  }
  document.documentElement.lang = l;
}

export function t(key: string, vars: Record<string, string | number> = {}): string {
  const d = i18n.lang === 'tr' ? tr : en;
  let s = d[key] ?? en[key] ?? key;
  for (const [k, v] of Object.entries(vars)) s = s.replaceAll(`{${k}}`, String(v));
  return s;
}

/** Issue states are stored in Turkish; show them in the UI language. */
const states: Record<string, [string, string]> = {
  Yeni: ['New', 'Yeni'],
  Gönderildi: ['Sent', 'Gönderildi'],
  'Düzeltme bekleniyor': ['Awaiting fix', 'Düzeltme bekleniyor'],
  Doğrulandı: ['Verified', 'Doğrulandı'],
  Tekrarladı: ['Came back', 'Tekrarladı'],
  'Yok sayıldı': ['Ignored', 'Yok sayıldı'],
};

export function stateName(s: string): string {
  const v = states[s];
  return v ? v[i18n.lang === 'tr' ? 1 : 0] : s;
}

/** State-change reasons are stored in Turkish by the server (store/issues.go, dispatch.go,
 * verify.go); English gets a translation. Text after a known prefix is the agent's or the
 * user's own words and is shown as written. */
const reasons: Record<string, string> = {
  'ilk olay': 'first seen',
  'ajan düzeltmeyi bitirdiğini bildirdi': 'the agent reported the fix as done',
  'doğrulandıktan sonra yeniden görüldü': 'seen again after it was verified',
  'düzeltmeden sonra yeniden görüldü': 'seen again after the fix',
};

export function reasonText(r: string): string {
  if (i18n.lang === 'tr') return r;
  if (reasons[r]) return reasons[r];
  const clean = r.match(/^düzeltmeden sonra akış (\d+) kez hatasız çalıştı$/);
  if (clean) return `the flow ran ${clean[1]} times without the error after the fix`;
  // Live verification (server/internal/store/verify.go): the release is the app's own id.
  const live = r.match(/^canlıda doğrulandı: (\S+) sürümünde akış (\d+) kez hatasız çalıştı$/);
  if (live)
    return `verified on live: in release ${live[1]} the flow ran ${live[2]} times without the error`;
  const quiet = r.match(
    /^canlıda doğrulandı: (\S+) sürümü 24 saattir hatasız, akış (\d+) kez çalıştı$/,
  );
  if (quiet)
    return `verified on live: release ${quiet[1]} ran 24 hours without the error, the flow ran ${quiet[2]} times`;
  const norel = r.match(/^canlıda doğrulandı: düzeltmeden sonra akış (\d+) kez hatasız çalıştı/);
  if (norel)
    return `verified on live: the flow ran ${norel[1]} times without the error after the fix (the app reports no release)`;
  if (r.startsWith('gönderildi: ')) return `sent: ${r.slice(12)}`;
  if (r.startsWith('ajan: ')) return `agent: ${r.slice(6)}`;
  return r;
}
