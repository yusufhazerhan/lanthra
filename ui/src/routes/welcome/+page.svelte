<script lang="ts">
  import { goto } from '$app/navigation';
  import { api } from '$lib/api';
  import { auth } from '$lib/auth.svelte';
  import { t } from '$lib/i18n.svelte';

  let code = $state('');
  let email = $state('');
  let name = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const r = await api.createFirstAdmin(code, email, name, password);
      auth.user = r.user;
      auth.needs_setup = false;
      goto('/settings');
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<form class="panel card" onsubmit={submit}>
  <h1>{t('welcomeTitle')}</h1>
  <p class="muted">{t('welcomeLede')}</p>
  <label>
    <span>{t('setupCode')}</span>
    <input class="mono" autocomplete="one-time-code" required placeholder="XXXX-XXXX-XXXX" bind:value={code} />
  </label>
  <label>
    <span>{t('email')}</span>
    <input type="email" autocomplete="username" required bind:value={email} />
  </label>
  <label>
    <span>{t('name')}</span>
    <input autocomplete="name" bind:value={name} />
  </label>
  <label>
    <span>{t('password')}</span>
    <input type="password" autocomplete="new-password" minlength="12" required bind:value={password} />
    <small class="muted">{t('passwordHint')}</small>
  </label>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  <button class="btn btn-primary" type="submit" disabled={busy}>{t('createAccount')}</button>
</form>

<style>
  .card {
    padding: 28px;
    display: grid;
    gap: 16px;
  }
  h1 {
    font-size: 22px;
    line-height: 28px;
  }
  p {
    margin: 0;
  }
  label {
    display: grid;
    gap: 6px;
    font-weight: 500;
  }
  input {
    min-height: 44px;
    padding: 0 12px;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 8px;
    background: var(--yuzey);
    color: var(--murekkep);
    font: 400 15px / 1 var(--sans);
  }
  .err {
    margin: 0;
    color: var(--hata);
  }
</style>
