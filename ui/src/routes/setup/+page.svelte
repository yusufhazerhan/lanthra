<script lang="ts">
  import { onMount } from 'svelte';
  import { type Ready, type Setup, type SetupCheck, ago, api } from '$lib/api';
  import { i18n, t } from '$lib/i18n.svelte';

  let ready = $state<Ready | null>(null);
  let setup = $state<Setup | null>(null);
  const origin = typeof location !== 'undefined' ? location.origin : 'http://localhost:4400';
  const receiving = $derived((ready?.depolama.spans ?? 0) > 0);

  onMount(() => {
    const load = () => {
      api.ready().then((r) => (ready = r)).catch(() => {});
      api.setup().then((s) => (setup = s)).catch(() => {});
    };
    load();
    const h = setInterval(load, 4000);
    return () => clearInterval(h);
  });

  async function copy(s: string) {
    try {
      await navigator.clipboard.writeText(s);
    } catch {
      /* select manually */
    }
  }

  function note(c: SetupCheck): string {
    if (c.id === 'locations') {
      if (c.status === 'na') return t('check_locations_na');
      return t('check_locations_n', { n: c.n ?? 0, of: c.of ?? 0 });
    }
    if (c.status === 'wait') return t(`check_${c.id}_wait`);
    return c.at ? t('lastAt', { t: ago(c.at, i18n.lang) }) : '';
  }

  const ask = 'Install Lanthra in this project';
  const init = 'npx lanthra@latest init';
  const doctor = 'npx lanthra doctor';
  const mcp = `claude mcp add --transport http lanthra ${origin}/mcp`;
</script>

<div>
  <h1>{t('setupTitle')}</h1>
  <p class="lede">{t('setupLede')}</p>
</div>

<section class="panel pad status" class:ok={receiving}>
  <span class="dot" aria-hidden="true"></span>
  <div>
    <h2>{receiving ? t('receiving') : t('notReceiving')}</h2>
    {#if ready}
      <p class="muted">
        {#if setup}<span class="mono">{setup.project}</span> · {/if}{ready.depolama.spans} {t('spans')}{#if ready.depolama.last_write && !ready.depolama.last_write.startsWith('0001')} · {ago(ready.depolama.last_write, i18n.lang)}{/if}
      </p>
    {/if}
  </div>
</section>

{#if setup}
  <section class="panel pad">
    <h2>{t('checksTitle')}</h2>
    <ul class="checks">
      {#each setup.checks as c (c.id)}
        <li class="check {c.status}">
          <span class="mark" aria-hidden="true">{c.status === 'ok' ? '✓' : c.status === 'warn' ? '!' : c.status === 'na' ? '–' : '…'}</span>
          <div>
            <strong>{t(`check_${c.id}`)}</strong>
            <span class="muted">{note(c)}</span>
          </div>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<ol class="steps">
  <li class="panel pad">
    <h2>1. {t('setupAsk')}</h2>
    <div class="cmd"><pre class="code">{ask}</pre><button type="button" class="btn" onclick={() => copy(ask)}>{t('copy')}</button></div>
  </li>
  <li class="panel pad">
    <h2>2. {t('setupInit')}</h2>
    <div class="cmd"><pre class="code">{init}</pre><button type="button" class="btn" onclick={() => copy(init)}>{t('copy')}</button></div>
    <p class="muted small">{t('setupInitNote')}</p>
  </li>
  <li class="panel pad">
    <h2>3. {t('setupDoctor')}</h2>
    <div class="cmd"><pre class="code">{doctor}</pre><button type="button" class="btn" onclick={() => copy(doctor)}>{t('copy')}</button></div>
  </li>
  <li class="panel pad">
    <h2>{t('setupMCP')}</h2>
    <div class="cmd"><pre class="code">{mcp}</pre><button type="button" class="btn" onclick={() => copy(mcp)}>{t('copy')}</button></div>
  </li>
  <li class="panel pad">
    <h2>{t('setupLive')}</h2>
    <p class="muted">{t('setupLiveLede')}</p>
    <a href="https://github.com/yusufhazerhan/lanthra/blob/main/deploy/README.md" target="_blank" rel="noreferrer">{t('setupLiveLink')}</a>
  </li>
</ol>

<style>
  .pad {
    padding: 20px;
    display: grid;
    gap: 10px;
  }
  .status {
    display: flex;
    align-items: center;
    gap: 14px;
  }
  .status p {
    margin: 0;
  }
  .dot {
    width: 14px;
    height: 14px;
    border-radius: 50%;
    background: var(--cizgi-koyu);
    flex: none;
  }
  .status.ok .dot {
    background: var(--dogrulandi);
  }
  .checks {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 12px;
  }
  .check {
    display: flex;
    gap: 12px;
    align-items: flex-start;
  }
  .check div {
    display: grid;
    gap: 2px;
  }
  .mark {
    flex: none;
    width: 24px;
    height: 24px;
    border-radius: 50%;
    display: grid;
    place-items: center;
    font: 600 13px / 1 var(--sans);
    background: var(--gomuk);
    color: var(--murekkep-2);
  }
  .check.ok .mark {
    background: var(--dogrulandi-acik);
    color: var(--dogrulandi);
  }
  .check.warn .mark {
    background: var(--yavas-acik);
    color: var(--yavas);
  }
  .small {
    margin: 0;
    font-size: 13px;
  }
  .steps {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 16px;
    max-width: 860px;
  }
  .cmd {
    display: flex;
    gap: 10px;
    align-items: stretch;
  }
  .cmd pre {
    flex: 1;
    min-width: 0;
  }
  @media (max-width: 560px) {
    .cmd {
      flex-direction: column;
    }
  }
</style>
