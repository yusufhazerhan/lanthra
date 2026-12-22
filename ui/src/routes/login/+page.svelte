<script lang="ts">
  import { page } from '$app/state';
  import { api } from '$lib/api';
  import { auth } from '$lib/auth.svelte';
  import { t } from '$lib/i18n.svelte';

  let email = $state('');
  let password = $state('');
  let error = $state('');
  let busy = $state(false);

  // Only same-site paths: never send the user to another site after login.
  function next(): string {
    const n = page.url.searchParams.get('next') ?? '/';
    // "//x" and "/\x" are other sites to a browser.
    return n.startsWith('/') && !n.startsWith('//') && !n.startsWith('/\\') ? n : '/';
  }

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    busy = true;
    error = '';
    try {
      const r = await api.login(email, password);
      auth.user = r.user;
      // A full load: next may be a page the server adds outside the panel (Options.Links).
      location.assign(next());
    } catch (err) {
      error = (err as Error).message;
    } finally {
      busy = false;
    }
  }
</script>

<form class="panel card" onsubmit={submit}>
  <h1>{t('signInTitle')}</h1>
  <label>
    <span>{t('email')}</span>
    <input type="email" autocomplete="username" required bind:value={email} />
  </label>
  <label>
    <span>{t('password')}</span>
    <input type="password" autocomplete="current-password" required bind:value={password} />
  </label>
  {#if error}<p class="err" role="alert">{error}</p>{/if}
  <button class="btn btn-primary" type="submit" disabled={busy}>{t('signIn')}</button>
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
