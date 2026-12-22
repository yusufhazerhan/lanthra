<!-- Settings: who hears when something breaks, how often and where. Rules belong to a workspace. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { type Alerts, type Workspace, ago, api } from '$lib/api';
  import { isServerAdmin } from '$lib/auth.svelte';
  import { i18n, t } from '$lib/i18n.svelte';

  let workspaces = $state<Workspace[]>([]);
  let ws = $state(0);
  let data = $state<Alerts | null>(null);
  let error = $state('');
  let saved = $state(''); // which part was just saved
  let secret = $state('');

  let mine = $state<string[]>([]);
  let repeat = $state(60);
  let quiet = $state(false);
  let from = $state('22:00');
  let to = $state('07:00');
  let tz = $state('');
  let lang = $state('en');
  let kind = $state('slack');
  let url = $state('');
  let when = $state<string[]>(['opened', 'regressed', 'fix_failed']);

  // Projects in no workspace: everyone's while there are no workspaces, then server admins'.
  const scopes = $derived([
    ...workspaces.map((w) => ({ id: w.id, name: w.name })),
    ...(workspaces.length === 0 || isServerAdmin() ? [{ id: 0, name: t('alNoWs') }] : []),
  ]);

  const clock = (m: number) =>
    `${String(Math.floor(m / 60)).padStart(2, '0')}:${String(m % 60).padStart(2, '0')}`;
  const minutes = (c: string) => Number(c.slice(0, 2)) * 60 + Number(c.slice(3, 5));

  async function load() {
    const d = await api.alerts(ws);
    data = d;
    mine = d.mine;
    repeat = d.settings.repeat_minutes;
    lang = d.settings.lang;
    quiet = d.settings.quiet_start >= 0;
    if (quiet) {
      from = clock(d.settings.quiet_start);
      to = clock(d.settings.quiet_end);
    }
    // Until someone sets quiet hours, offer the time zone of the person setting them.
    tz = quiet ? d.settings.tz : Intl.DateTimeFormat().resolvedOptions().timeZone;
  }

  async function act(part: string, fn: () => Promise<unknown>) {
    error = saved = secret = '';
    try {
      await fn();
      saved = part;
    } catch (e) {
      error = (e as Error).message;
    }
    await load().catch((e) => {
      error ||= (e as Error).message;
    });
  }

  onMount(() => {
    act('', async () => {
      workspaces = await api.workspaces();
      ws = workspaces[0]?.id ?? 0;
    });
  });

  function saveMine(e: SubmitEvent) {
    e.preventDefault();
    act('mine', () => api.setMyAlerts(ws, mine));
  }
  function saveRules(e: SubmitEvent) {
    e.preventDefault();
    act('rules', () =>
      api.setAlertSettings(ws, {
        repeat_minutes: repeat,
        quiet_start: quiet ? minutes(from) : -1,
        quiet_end: quiet ? minutes(to) : -1,
        tz,
        lang,
      }),
    );
  }
  function add(e: SubmitEvent) {
    e.preventDefault();
    let key = '';
    act('', async () => {
      const r = await api.addAlertChannel(ws, kind, url.trim(), when);
      key = r.secret ?? '';
      url = '';
    }).then(() => {
      secret = key;
    });
  }
  // "email:<address>" or "channel:<id>", in words.
  function target(key: string): string {
    const [what, id] = [key.slice(0, key.indexOf(':')), key.slice(key.indexOf(':') + 1)];
    if (what === 'email') return id;
    const c = data?.channels?.find((x) => String(x.id) === id);
    return t(c ? `alk_${c.kind}` : 'alGone');
  }
  const kindList = (kinds: string[]) => kinds.map((k) => t(`al_${k}`)).join(' · ');
</script>

{#if data || error}
  <section class="panel settings">
    <h2>{t('alTitle')}</h2>
    <p class="muted">{t('alLede')}</p>
    {#if error}<p class="err" role="alert">{error}</p>{/if}

    {#if scopes.length > 1}
      <label class="scope"
        ><span>{t('alFor')}</span>
        <select bind:value={ws} onchange={() => act('', async () => {})}>
          {#each scopes as s (s.id)}<option value={s.id}>{s.name}</option>{/each}
        </select></label
      >
    {/if}

    {#if data}
      {#if !data.email_enabled}
        <p class="muted">{data.admin ? t('alEmailOff') : t('alEmailOffPlain')}</p>
      {:else if !data.member}
        <p class="muted">{t('alNotMember')}</p>
      {:else}
        <form onsubmit={saveMine} class="part">
          <fieldset>
            <legend>{t('alEmailTitle')}</legend>
            {#each data.kinds as k (k)}
              <label class="check"><input type="checkbox" value={k} bind:group={mine} />{t(`al_${k}`)}</label>
            {/each}
          </fieldset>
          <div class="row">
            <button class="btn" type="submit">{t('alSave')}</button>
            {#if saved === 'mine'}<span class="ok" role="status">{t('saved')}</span>{/if}
          </div>
        </form>
      {/if}

      {#if data.admin}
        {#if !data.links_enabled}<p class="muted">{t('alLinksOff')}</p>{/if}

        <h3>{t('alHooks')}</h3>
        <p class="muted">{t('alHooksLede')}</p>
        {#if secret}
          <div aria-live="polite">
            <p>{t('alSecret')}</p>
            <pre class="code">{secret}</pre>
          </div>
        {/if}
        <ul class="list">
          {#each data.channels ?? [] as c (c.id)}
            <li>
              <strong>{t(`alk_${c.kind}`)}</strong>
              <span class="muted"><span class="mono">{c.url}</span><br />{kindList(c.kinds)}</span>
              {#if saved === `test${c.id}`}<span class="ok" role="status">{t('alTested')}</span>{/if}
              <span class="btns">
                <button type="button" class="btn small" onclick={() => act(`test${c.id}`, () => api.testAlertChannel(ws, c.id))}>{t('alTest')}</button>
                <button type="button" class="btn small" aria-label={t('wsRemoveNamed', { v: c.url })} onclick={() => act('', () => api.deleteAlertChannel(ws, c.id))}>{t('wsRemove')}</button>
              </span>
            </li>
          {/each}
        </ul>
        <form onsubmit={add} class="part">
          <div class="row">
            <label class="narrow"
              ><span>{t('alKind')}</span>
              <select bind:value={kind}>
                {#each ['slack', 'discord', 'webhook'] as k (k)}<option value={k}>{t(`alk_${k}`)}</option>{/each}
              </select></label
            >
            <label><span>{t('alUrl')}</span><input type="url" required placeholder="https://" autocomplete="off" bind:value={url} /></label>
          </div>
          <fieldset>
            <legend>{t('alHookWhen')}</legend>
            {#each data.kinds as k (k)}
              <label class="check"><input type="checkbox" value={k} bind:group={when} />{t(`al_${k}`)}</label>
            {/each}
          </fieldset>
          <div class="row"><button class="btn" type="submit">{t('alAdd')}</button></div>
        </form>

        <h3>{t('alRules')}</h3>
        <form onsubmit={saveRules} class="part">
          <div class="row">
            <label><span>{t('alRepeat')}</span><input type="number" min="1" max="10080" required bind:value={repeat} /></label>
            <label
              ><span>{t('alLang')}</span>
              <select bind:value={lang}><option value="en">English</option><option value="tr">Türkçe</option></select></label
            >
          </div>
          <label class="check"><input type="checkbox" bind:checked={quiet} />{t('alQuiet')}</label>
          {#if quiet}
            <p class="muted">{t('alQuietHint')}</p>
            <div class="row">
              <label class="narrow"><span>{t('alFrom')}</span><input type="time" required bind:value={from} /></label>
              <label class="narrow"><span>{t('alTo')}</span><input type="time" required bind:value={to} /></label>
              <label><span>{t('alTz')}</span><input required placeholder="Europe/Istanbul" bind:value={tz} /></label>
            </div>
          {/if}
          <div class="row">
            <button class="btn" type="submit">{t('alSave')}</button>
            {#if saved === 'rules'}<span class="ok" role="status">{t('saved')}</span>{/if}
          </div>
        </form>

        {#if data.recent?.length}
          <details>
            <summary>{t('alRecent')}</summary>
            <ul class="list">
              {#each data.recent as r, i (i)}
                <li>
                  <strong>{t(`alo_${r.outcome}`)}</strong>
                  <span class="muted"
                    >{[t(`al_${r.kind}`), r.issue ? `${r.project} #${r.issue}` : '', target(r.target), ago(r.at, i18n.lang)].filter(Boolean).join(' · ')}{#if r.detail}<br /><span class="mono">{r.detail}</span>{/if}</span
                  >
                </li>
              {/each}
            </ul>
          </details>
        {/if}
      {/if}
    {/if}
  </section>
{/if}

<style>
  .part {
    display: grid;
    gap: 10px;
  }
  .scope {
    max-width: 420px;
  }
  summary {
    padding: 12px 0; /* 44px with its line; flex would hide the arrow */
    cursor: pointer;
    font-weight: 600;
  }
</style>
