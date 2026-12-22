<script lang="ts">
  import '$lib/tokens.css';
  import { page } from '$app/state';
  import { onMount, type Snippet } from 'svelte';
  import { goto } from '$app/navigation';
  import { api, scope, setEnv, setProject } from '$lib/api';
  import { auth, loadAuth } from '$lib/auth.svelte';
  import { i18n, setLang, t } from '$lib/i18n.svelte';
  import Logo from '$lib/Logo.svelte';

  let { children }: { children: Snippet } = $props();
  let openIssues = $state(0);
  let envs = $state<string[]>([]);
  let envDefault = $state('');
  const envNow = $derived(scope.env || envDefault);

  let projects = $state<string[]>([]);
  // Roles are per project and this person has none yet.
  let noProject = $state(false);
  // The project's own limits (set by a program that embeds the server) sample its ordinary traces.
  let sampling = $state(false);
  let projectDefault = $state('');
  const projectNow = $derived(scope.project || projectDefault);

  async function loadProjects() {
    try {
      const r = await api.projects();
      projectDefault = r.default;
      projects = [...new Set([r.default, ...r.projects.map((p) => p.project)])].filter(Boolean);
      auth.perProject = r.projects.some((p) => p.role);
      noProject = projects.length === 0;
      // The server's default project may be hidden (per-project roles): show the first one the
      // person may see instead of an empty screen.
      if (!projects.includes(projectNow) && projects.length > 0) {
        setProject(projects[0]);
        location.reload();
        return;
      }
      const current = r.projects.find((p) => p.project === projectNow);
      auth.projectRole = current?.role ?? '';
      sampling = current?.sampling ?? false;
    } catch {
      /* not signed in yet */
    }
  }
  function switchProject(e: Event) {
    const v = (e.currentTarget as HTMLSelectElement).value;
    setProject(v === projectDefault ? '' : v);
    location.reload();
  }

  async function loadEnvs() {
    try {
      const r = await api.envs();
      envDefault = r.default;
      envs = [...new Set([r.default, ...r.envs.map((e) => e.env)])];
    } catch {
      /* not signed in yet */
    }
  }
  function switchEnv(e: Event) {
    const v = (e.currentTarget as HTMLSelectElement).value;
    setEnv(v === envDefault ? '' : v);
    location.reload(); // every screen reloads its data for the new environment
  }

  // Pages that work without an account (server mode).
  const open = ['/login', '/welcome'];
  const bare = $derived(open.includes(page.url.pathname));
  const signedIn = $derived(auth.mode === 'local' || !!auth.user);

  function route() {
    if (auth.mode !== 'server') return;
    const p = page.url.pathname;
    if (auth.needs_setup && p !== '/welcome') goto('/welcome');
    else if (!auth.needs_setup && !auth.user && p !== '/login')
      goto(`/login?next=${encodeURIComponent(p + page.url.search)}`);
  }

  async function signOut() {
    await api.logout().catch(() => {});
    auth.user = undefined;
    goto('/login');
  }

  async function refresh() {
    if (!signedIn || bare) return;
    try {
      const list = await api.issues();
      openIssues = list.filter((i) => ['Yeni', 'Tekrarladı'].includes(i.state)).length;
    } catch {
      /* server restarting; keep the last value */
    }
  }
  onMount(() => {
    document.documentElement.lang = i18n.lang;
    loadAuth().then(() => {
      route();
      refresh();
      loadEnvs();
      loadProjects();
    });
    const h = setInterval(refresh, 4000);
    return () => clearInterval(h);
  });

  const tabs = $derived([
    { href: '/', key: 'flows' },
    { href: '/issues', key: 'issues' },
    { href: '/setup', key: 'setup' },
    ...(auth.mode === 'server' ? [{ href: '/settings', key: 'settings' }] : []),
  ]);
  function active(href: string) {
    const p = page.url.pathname;
    return href === '/' ? p === '/' || p.startsWith('/flows') : p.startsWith(href);
  }
</script>

{#if !bare}
<header class="top">
  <a class="brand" href="/">
    <Logo />
    lanthra
  </a>
  {#if projects.length > 1}
    <select class="env" aria-label={t('project')} value={projectNow} onchange={switchProject}>
      {#each projects as p (p)}<option value={p}>{p}</option>{/each}
    </select>
  {/if}
  {#if envs.length > 1}
    <select class="env" aria-label={t('environment')} value={envNow} onchange={switchEnv}>
      {#each envs as e (e)}<option value={e}>{e}</option>{/each}
    </select>
  {:else}
    <span class="env">{auth.mode === 'server' ? envNow || t('server') : t('local')}</span>
  {/if}
  <nav aria-label="Lanthra">
    {#each tabs as tab (tab.href)}
      <a href={tab.href} aria-current={active(tab.href) ? 'page' : undefined}>
        {t(tab.key)}
        {#if tab.key === 'issues' && openIssues > 0}<span class="count">{openIssues}</span>{/if}
      </a>
    {/each}
    {#each auth.links ?? [] as l (l.href)}
      <a href={l.href} data-sveltekit-reload>{i18n.lang === 'tr' && l.label_tr ? l.label_tr : l.label}</a>
    {/each}
  </nav>
  <div class="right">
    {#if auth.user}
      <span class="agent">{auth.user.email}</span>
      <button type="button" class="link" onclick={signOut}>{t('signOut')}</button>
    {:else}
      <span class="agent"><span class="dotok" aria-hidden="true"></span>{t('agentConnected')}</span>
    {/if}
    <div class="lang" role="group" aria-label="Language">
      <button type="button" aria-pressed={i18n.lang === 'en'} onclick={() => setLang('en')}>EN</button>
      <button type="button" aria-pressed={i18n.lang === 'tr'} onclick={() => setLang('tr')}>TR</button>
    </div>
  </div>
</header>
{/if}

<main class:bare>
  {#if !bare && sampling}
    <p class="sampling" role="status"><strong>{t('samplingOn')}</strong> {t('samplingOnHint')}</p>
  {/if}
  {#if !bare && signedIn && noProject}
    <p class="sampling" role="status"><strong>{t('noProjectTitle')}</strong> {t('noProjectHint')}</p>
  {/if}
  {#if bare || (auth.loaded && signedIn)}
    {@render children()}
  {/if}
</main>

<style>
  .sampling {
    margin: 0 0 16px;
    padding: 10px 14px;
    border: 1px solid var(--yavas);
    border-radius: 8px;
    background: var(--yavas-acik);
    color: var(--murekkep);
  }
  .top {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 0 20px;
    padding: 0 max(16px, 32px);
    min-height: 56px;
    background: var(--yuzey);
    border-bottom: 1px solid var(--cizgi);
  }
  .brand {
    min-height: 44px;
    display: inline-flex;
    align-items: center;
    gap: 8px;
    color: var(--murekkep);
    text-decoration: none;
    font: 800 19px / 1 var(--marka-yazi-tipi);
    letter-spacing: -0.03em;
  }
  .env {
    display: inline-flex;
    align-items: center;
    height: 22px;
    padding: 0 8px;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 4px;
    font-size: 12px;
    color: var(--murekkep-2);
  }
  select.env {
    height: 26px;
    background: var(--yuzey);
    color: var(--murekkep);
    font: 500 12px / 1 var(--sans);
    cursor: pointer;
  }
  nav {
    display: flex;
    gap: 4px;
  }
  nav a {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 56px;
    padding: 0 12px;
    color: var(--murekkep-2);
    text-decoration: none;
    font-weight: 500;
  }
  nav a[aria-current='page'] {
    color: var(--murekkep);
    font-weight: 600;
    background: var(--marka-gradyan) left bottom / 100% 3px no-repeat;
  }
  .count {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    min-width: 20px;
    height: 20px;
    padding: 0 6px;
    border-radius: 10px;
    background: var(--hata);
    color: var(--hata-yazi);
    font-size: 12px;
    font-weight: 600;
  }
  .right {
    display: flex;
    align-items: center;
    gap: 16px;
    margin-left: auto;
  }
  .agent {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    font-size: 13px;
    color: var(--murekkep-2);
  }
  .dotok {
    width: 8px;
    height: 8px;
    border-radius: 50%;
    background: var(--dogrulandi);
  }
  .lang {
    display: inline-flex;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 6px;
    overflow: hidden;
  }
  .lang button {
    min-height: 44px;
    min-width: 44px;
    padding: 0 10px;
    border: 0;
    background: transparent;
    color: var(--murekkep-2);
    font: 600 12px/1 var(--sans);
    cursor: pointer;
  }
  .lang button[aria-pressed='true'] {
    background: var(--gomuk);
    color: var(--murekkep);
  }
  .link {
    min-height: 44px;
    border: 0;
    background: none;
    padding: 0 4px;
    color: var(--baglanti);
    font: 500 13px / 1 var(--sans);
    cursor: pointer;
  }
  main.bare {
    max-width: 420px;
    padding-top: 12vh;
  }
  main {
    max-width: 1360px;
    margin: 0 auto;
    padding: 32px max(16px, 32px) 64px;
    display: grid;
    gap: 24px;
  }
  @media (max-width: 720px) {
    .agent {
      display: none;
    }
  }
</style>
