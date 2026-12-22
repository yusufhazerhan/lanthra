<script lang="ts">
  import { onMount } from 'svelte';
  import { type AuditEntry, type IngestKey, type Token, type User, ago, api } from '$lib/api';
  import { auth, canWrite, isAdmin, isServerAdmin } from '$lib/auth.svelte';
  import { i18n, t } from '$lib/i18n.svelte';

  let tokens = $state<Token[]>([]);
  let keys = $state<IngestKey[]>([]);
  let users = $state<User[]>([]);
  let audit = $state<AuditEntry[]>([]);
  let releases = $state<{ release: string; maps: number; uploaded: string }[]>([]);
  let eraseBy = $state<'user' | 'session'>('user');
  let eraseValue = $state('');
  let eraseMsg = $state('');
  let error = $state('');

  // A secret is shown once, right after it is created.
  let shown = $state<{ what: 'token' | 'public' | 'secret'; value: string } | null>(null);

  let tokName = $state('Claude Code');
  let tokScope = $state('write');
  let tokDays = $state(90);
  let keyKind = $state<'public' | 'secret'>('secret');
  let keyProject = $state('');
  let keyEnv = $state('');
  let keyName = $state('');
  let uEmail = $state('');
  let uName = $state('');
  let uRole = $state('developer');
  let uPass = $state('');
  let pwCur = $state('');
  let pwNew = $state('');
  let pwMsg = $state('');

  async function load() {
    try {
      tokens = await api.tokens();
      if (isAdmin()) [keys, releases] = await Promise.all([api.keys(), api.sourcemaps()]);
      if (isServerAdmin()) [users, audit] = await Promise.all([api.users(), api.audit()]);
    } catch (e) {
      error = (e as Error).message;
    }
  }
  // Accounts, keys and the audit log exist only in server mode; a local panel has nothing to load.
  onMount(() => {
    if (auth.mode === 'server') load();
  });

  async function act(fn: () => Promise<unknown>) {
    error = '';
    try {
      await fn();
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }

  const newToken = (e: SubmitEvent) => {
    e.preventDefault();
    act(async () => {
      const r = await api.createToken(tokName, tokScope, tokDays);
      shown = { what: 'token', value: r.secret };
    });
  };
  const newKey = (e: SubmitEvent) => {
    e.preventDefault();
    act(async () => {
      const r = await api.createKey(keyKind, keyProject, keyEnv, keyName);
      shown = { what: r.key.kind, value: r.secret };
    });
  };
  const newUser = (e: SubmitEvent) => {
    e.preventDefault();
    act(async () => {
      await api.createUser(uEmail, uName, uRole, uPass);
      uEmail = uName = uPass = '';
    });
  };
  const changePw = (e: SubmitEvent) => {
    e.preventDefault();
    pwMsg = '';
    act(async () => {
      await api.changePassword(pwCur, pwNew);
      pwCur = pwNew = '';
      pwMsg = t('saved');
    });
  };

  const eraseData = (e: SubmitEvent) => {
    e.preventDefault();
    if (!confirm(t('eraseConfirm', { v: eraseValue }))) return;
    eraseMsg = '';
    act(async () => {
      const r = await api.erase(eraseBy, eraseValue.trim());
      eraseMsg = t('erased', { n: r.traces });
      eraseValue = '';
    });
  };

  async function copy(s: string) {
    try {
      await navigator.clipboard.writeText(s);
    } catch {
      /* select it by hand */
    }
  }

  function when(iso?: string): string {
    return iso ? ago(iso, i18n.lang) : '';
  }
  const live = (k: IngestKey) => !k.ends_at || new Date(k.ends_at) > new Date();
</script>

<div>
  <h1>{t('settings')}</h1>
</div>

{#if auth.mode !== 'server'}
  <section class="panel pad">
    <h2>{t('settingsLocalTitle')}</h2>
    <p class="muted">{t('settingsLocalLede')}</p>
    <p><a href="/setup">{t('settingsLocalLink')}</a></p>
  </section>
{:else}

{#if error}<p class="err" role="alert">{error}</p>{/if}

{#if shown}
  <section class="panel pad secret" aria-live="polite">
    <strong>{t('showOnce')}</strong>
    <div class="cmd">
      <pre class="code">{shown.value}</pre>
      <button type="button" class="btn" onclick={() => copy(shown?.value ?? '')}>{t('copy')}</button>
    </div>
    {#if shown.what === 'secret'}
      <p class="muted mono">{t('keyUseSecret', { k: shown.value })}</p>
    {:else if shown.what === 'public'}
      <p class="muted mono">{t('keyUsePublic', { k: shown.value })}</p>
    {:else}
      <p class="muted mono">LANTHRA_TOKEN={shown.value}</p>
    {/if}
  </section>
{/if}

{#if auth.user}
  <section class="panel pad">
    <h2>{t('accountTitle')}</h2>
    <p>{auth.user.email} · {t(`role_${auth.user.role}`)}</p>
    <form class="row" onsubmit={changePw}>
      <label><span>{t('currentPassword')}</span><input type="password" autocomplete="current-password" required bind:value={pwCur} /></label>
      <label><span>{t('newPassword')}</span><input type="password" autocomplete="new-password" minlength="12" required bind:value={pwNew} /></label>
      <button class="btn" type="submit">{t('changePassword')}</button>
      {#if pwMsg}<span class="ok">{pwMsg}</span>{/if}
    </form>
  </section>
{/if}

<section class="panel pad">
  <h2>{t('tokensTitle')}</h2>
  <p class="muted">{t('tokensLede')}</p>
  <form class="row" onsubmit={newToken}>
    <label><span>{t('tokenName')}</span><input required maxlength="80" bind:value={tokName} /></label>
    <label
      ><span>{t('scope')}</span>
      <select bind:value={tokScope}>
        <option value="read">{t('scope_read')}</option>
        {#if canWrite()}<option value="write">{t('scope_write')}</option>{/if}
      </select></label
    >
    <label class="narrow"><span>{t('days')}</span><input type="number" min="0" max="366" bind:value={tokDays} /></label>
    <button class="btn btn-primary" type="submit">{t('create')}</button>
  </form>
  {#if tokens.length === 0}<p class="muted">{t('noneYet')}</p>{/if}
  <ul class="list">
    {#each tokens as tk (tk.id)}
      <li class:off={!!tk.revoked_at}>
        <span class="mono">{tk.prefix}</span>
        <strong>{tk.name}</strong>
        <span class="muted">{t(`scope_${tk.scope}`)} · {tk.last_used ? t('lastUsed', { t: when(tk.last_used) }) : t('neverUsed')}{#if tk.expires_at} · {t('expires', { t: when(tk.expires_at) })}{/if}</span>
        {#if tk.revoked_at}
          <span class="tag">{t('revoked')}</span>
        {:else}
          <button type="button" class="btn small" onclick={() => act(() => api.revokeToken(tk.id))}>{t('revoke')}</button>
        {/if}
      </li>
    {/each}
  </ul>
</section>

{#if isAdmin()}
  <section class="panel pad">
    <h2>{t('keysTitle')}</h2>
    <p class="muted">{t('keysLede')}</p>
    <form class="row" onsubmit={newKey}>
      <label
        ><span>{t('kind')}</span>
        <select bind:value={keyKind}>
          <option value="secret">{t('kind_secret')}</option>
          <option value="public">{t('kind_public')}</option>
        </select></label
      >
      <label><span>{t('project')}</span><input required pattern="[a-z0-9][a-z0-9._\-]*" bind:value={keyProject} /></label>
      <label class="narrow"><span>{t('environment')}</span><input placeholder="canli" bind:value={keyEnv} /></label>
      <label><span>{t('name')}</span><input bind:value={keyName} /></label>
      <button class="btn btn-primary" type="submit">{t('create')}</button>
    </form>
    {#if keys.length === 0}<p class="muted">{t('noneYet')}</p>{/if}
    <ul class="list">
      {#each keys as k (k.id)}
        <li class:off={!live(k)}>
          <span class="mono">{k.prefix}</span>
          <strong>{k.project}</strong>
          <span class="muted"
            >{t(`kind_${k.kind}`)} · {k.env}{#if k.name} · {k.name}{/if} · {k.last_used ? t('lastUsed', { t: when(k.last_used) }) : t('neverUsed')}{#if k.ends_at} · {t('endsAt', { t: when(k.ends_at) })}{/if}</span
          >
          {#if !k.ends_at}
            <span class="btns">
              <button type="button" class="btn small" onclick={() => act(() => api.revokeKey(k.id, 24))}>{t('revoke')}</button>
              <button type="button" class="btn small" onclick={() => act(() => api.revokeKey(k.id, 0))}>{t('revokeNow')}</button>
            </span>
          {:else if live(k)}
            <button type="button" class="btn small" onclick={() => act(() => api.revokeKey(k.id, 0))}>{t('revokeNow')}</button>
          {:else}
            <span class="tag">{t('revoked')}</span>
          {/if}
        </li>
      {/each}
    </ul>
  </section>
{/if}

{#if isServerAdmin()}
  <section class="panel pad">
    <h2>{t('usersTitle')}</h2>
    <ul class="list">
      {#each users as u (u.id)}
        <li class:off={u.disabled}>
          <strong>{u.email}</strong>
          <span class="muted">{u.name}{#if u.last_login} · {t('lastUsed', { t: when(u.last_login) })}{/if}{#if u.disabled} · {t('accessOff')}{/if}</span>
          {#if u.id !== auth.user?.id}
            <select
              aria-label={t('role')}
              value={u.role}
              onchange={(e) => act(() => api.updateUser(u.id, { role: (e.currentTarget as HTMLSelectElement).value }))}
            >
              <option value="viewer">{t('role_viewer')}</option>
              <option value="developer">{t('role_developer')}</option>
              <option value="admin">{t('role_admin')}</option>
            </select>
            <button type="button" class="btn small" onclick={() => act(() => api.updateUser(u.id, { disabled: !u.disabled }))}
              >{u.disabled ? t('turnOn') : t('turnOff')}</button
            >
          {:else}
            <span class="tag">{t(`role_${u.role}`)}</span>
          {/if}
        </li>
      {/each}
    </ul>
    <form class="row" onsubmit={newUser}>
      <label><span>{t('email')}</span><input type="email" required bind:value={uEmail} /></label>
      <label><span>{t('name')}</span><input bind:value={uName} /></label>
      <label
        ><span>{t('role')}</span>
        <select bind:value={uRole}>
          <option value="viewer">{t('role_viewer')}</option>
          <option value="developer">{t('role_developer')}</option>
          <option value="admin">{t('role_admin')}</option>
        </select></label
      >
      <label><span>{t('password')}</span><input type="password" autocomplete="new-password" minlength="12" required bind:value={uPass} /></label>
      <button class="btn" type="submit">{t('addUser')}</button>
    </form>
  </section>
{/if}

{#if isAdmin()}
  <section class="panel pad">
    <h2>{t('mapsTitle')}</h2>
    <p class="muted">{t('mapsLede')}</p>
    {#if releases.length === 0}<p class="muted">{t('noneYet')}</p>{/if}
    <ul class="list">
      {#each releases as r (r.release)}
        <li><span class="mono">{r.release.slice(0, 16)}</span><span class="muted">{r.maps} · {when(r.uploaded)}</span></li>
      {/each}
    </ul>
  </section>

  <section class="panel pad">
    <h2>{t('eraseTitle')}</h2>
    <p class="muted">{t('eraseLede')}</p>
    <form class="row" onsubmit={eraseData}>
      <label class="narrow"
        ><span>{t('eraseBy')}</span>
        <select bind:value={eraseBy}>
          <option value="user">{t('eraseUser')}</option>
          <option value="session">{t('eraseSession')}</option>
        </select></label
      >
      <label><span>{t('eraseValue')}</span><input required bind:value={eraseValue} /></label>
      <button class="btn" type="submit">{t('eraseButton')}</button>
      {#if eraseMsg}<span class="ok" role="status">{eraseMsg}</span>{/if}
    </form>
  </section>
{/if}

{#if isServerAdmin()}
  <section class="panel pad">
    <h2>{t('auditTitle')}</h2>
    <p class="muted">{t('auditLede')}</p>
    <div class="scroll">
      <table>
        <thead><tr><th>{t('when')}</th><th>{t('who')}</th><th>{t('what')}</th><th>IP</th></tr></thead>
        <tbody>
          {#each audit as a, i (i)}
            <tr>
              <td title={a.ts}>{when(a.ts)}</td>
              <td>{a.actor || '–'}</td>
              <td><span class="mono">{a.action}</span> {a.target ?? ''} <span class="muted">{a.detail ?? ''}</span></td>
              <td class="mono">{a.ip ?? ''}</td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>
  </section>
{/if}

{/if}

<style>
  .pad {
    padding: 20px;
    display: grid;
    gap: 12px;
  }
  p {
    margin: 0;
  }
  .err {
    color: var(--hata);
  }
  .ok {
    color: var(--dogrulandi);
    align-self: center;
  }
  .secret {
    border-color: var(--baglanti);
  }
  .cmd {
    display: flex;
    gap: 10px;
  }
  .cmd pre {
    flex: 1;
    min-width: 0;
    word-break: break-all;
  }
  .row {
    display: flex;
    flex-wrap: wrap;
    gap: 12px;
    align-items: flex-end;
  }
  label {
    display: grid;
    gap: 6px;
    font-weight: 500;
    min-width: 180px;
    flex: 1;
  }
  label.narrow {
    flex: 0 1 140px;
    min-width: 120px;
  }
  input,
  select {
    min-height: 44px;
    padding: 0 12px;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 8px;
    background: var(--yuzey);
    color: var(--murekkep);
    font: 400 14px / 1 var(--sans);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
  }
  .list li {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 6px 12px;
    padding: 10px 0;
    border-top: 1px solid var(--cizgi);
  }
  .list li.off {
    opacity: 0.55;
  }
  .list .muted {
    flex: 1;
    min-width: 200px;
  }
  .btns {
    display: inline-flex;
    gap: 8px;
  }
  .btn.small {
    min-height: 44px;
    padding: 0 12px;
    font-size: 13px;
  }
  .tag {
    font-size: 12px;
    color: var(--murekkep-2);
    border: 1px solid var(--cizgi-koyu);
    border-radius: 4px;
    padding: 2px 6px;
  }
  .scroll {
    overflow-x: auto;
  }
  table {
    width: 100%;
    border-collapse: collapse;
    font-size: 13px;
  }
  th,
  td {
    text-align: left;
    padding: 8px 10px 8px 0;
    border-top: 1px solid var(--cizgi);
    vertical-align: top;
  }
  th {
    color: var(--murekkep-2);
    font-weight: 600;
  }
  @media (max-width: 560px) {
    .cmd {
      flex-direction: column;
    }
  }
</style>
