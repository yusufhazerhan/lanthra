<script lang="ts">
  import { onMount } from 'svelte';
  import { type Issue, ago, api } from '$lib/api';
  import StateBadge from '$lib/StateBadge.svelte';
  import { i18n, t } from '$lib/i18n.svelte';

  let issues = $state<Issue[]>([]);
  let loaded = $state(false);
  let filter = $state<'open' | 'all'>('open');

  const openStates = ['Yeni', 'Gönderildi', 'Düzeltme bekleniyor', 'Tekrarladı'];
  const shown = $derived(issues.filter((i) => filter === 'all' || openStates.includes(i.state)));
  const needsYou = $derived(issues.filter((i) => i.state === 'Yeni' || i.state === 'Tekrarladı').length);

  function title(i: Issue) {
    return i.plain ? (i18n.lang === 'tr' ? i.plain.tr.title : i.plain.en.title) : i.title;
  }
  function what(i: Issue) {
    return i.plain ? (i18n.lang === 'tr' ? i.plain.tr.what : i.plain.en.what) : '';
  }

  async function load() {
    try {
      issues = (await api.issues()).sort((a, b) => b.last_seen.localeCompare(a.last_seen));
      loaded = true;
    } catch {
      /* keep */
    }
  }
  onMount(() => {
    load();
    const h = setInterval(load, 4000);
    return () => clearInterval(h);
  });
</script>

<div class="head">
  <div>
    <h1>{t('issues')}</h1>
    {#if loaded}<p class="lede">{t('issuesLede', { n: needsYou })}</p>{/if}
  </div>
  <div class="filters" role="group" aria-label="Filter">
    <button type="button" class="btn" aria-pressed={filter === 'open'} onclick={() => (filter = 'open')}>{t('open')}</button>
    <button type="button" class="btn" aria-pressed={filter === 'all'} onclick={() => (filter = 'all')}>{t('all')} · {issues.length}</button>
  </div>
</div>

{#if loaded && shown.length === 0}
  <p class="panel empty">{t('issuesEmpty')}</p>
{:else}
  <ul class="list">
    {#each shown as i (i.issue_id)}
      <li>
        <a class="row panel" href={`/issues/${i.numara}`}>
          <span class="no mono">#{i.numara}</span>
          <span class="txt">
            <span class="title">{#if i.kind === 'performans'}<span class="kind">{t('kindPerf')}</span> {/if}{title(i)}</span>
            {#if what(i)}<span class="what">{what(i)}</span>{/if}
            <span class="sub">
              {#if i.screen}<span class="mono">{i.screen}</span>{" → "}{/if}{#if i.step_kind}<span class="lane">{t(`lane_${i.step_kind}`)}</span> <span class="mono">{i.step}</span>{/if}
              {#if i.top_frame}<span class="mono"> · {i.top_frame.file}:{i.top_frame.line}</span>{/if}
            </span>
          </span>
          <span class="nums">
            <span><b>{i.count}</b> {t('times')}</span>
            <span class="muted">{ago(i.last_seen, i18n.lang)}</span>
          </span>
          <StateBadge state={i.state} />
        </a>
      </li>
    {/each}
  </ul>
{/if}

<style>
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    align-items: flex-end;
    gap: 16px;
  }
  .filters {
    display: flex;
    gap: 8px;
  }
  .filters .btn[aria-pressed='true'] {
    background: var(--murekkep);
    color: var(--zemin);
    border-color: var(--murekkep);
  }
  .list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 8px;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 16px;
    padding: 14px 16px;
    color: var(--murekkep);
    text-decoration: none;
  }
  .row:hover {
    border-color: var(--cizgi-koyu);
  }
  .no {
    color: var(--murekkep-3);
    min-width: 36px;
  }
  .txt {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 2px;
  }
  .title {
    font-size: 15px;
    font-weight: 600;
  }
  .what {
    color: var(--murekkep-2);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }
  .sub {
    color: var(--murekkep-3);
    font-size: 13px;
    overflow-wrap: anywhere;
  }
  .lane {
    font-size: 11px;
    font-weight: 600;
    letter-spacing: 0.06em;
  }
  .nums {
    display: grid;
    gap: 2px;
    text-align: right;
    font-size: 13px;
    white-space: nowrap;
    font-variant-numeric: tabular-nums;
  }
  .nums b {
    font-size: 15px;
  }
  .empty {
    padding: 24px;
    color: var(--murekkep-2);
  }
  @media (max-width: 720px) {
    .row {
      flex-wrap: wrap;
      gap: 8px 12px;
    }
    /* Title gets the full width; number, counts and state sit on the line below. */
    .txt {
      flex: 1 1 calc(100% - 60px);
      min-width: 0;
    }
    .nums {
      text-align: left;
      margin-left: 48px;
    }
    .sub {
      overflow-wrap: anywhere;
    }
  }
  .kind {
    display: inline-block;
    margin-right: 6px;
    padding: 0 6px;
    border-radius: 4px;
    background: var(--yavas-acik);
    color: var(--yavas);
    font-size: 12px;
    font-weight: 600;
    vertical-align: 1px;
  }
</style>
