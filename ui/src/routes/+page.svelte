<script lang="ts">
  import { onMount } from 'svelte';
  import { type Flow, type FlowDetail, type Issue, ago, api, ms } from '$lib/api';
  import StateBadge from '$lib/StateBadge.svelte';
  import LineView from '$lib/LineView.svelte';
  import { i18n, t } from '$lib/i18n.svelte';

  let flows = $state<Flow[]>([]);
  let loaded = $state(false);
  let selected = $state<string | null>(null);
  let detail = $state<FlowDetail | null>(null);
  let issues = $state<Issue[]>([]);
  // A break lives on a step of its flow (docs/10 T3): the selected flow names its open issues.
  const flowIssues = $derived(
    issues.filter((i) => selected && i.flows?.includes(selected) && i.state !== 'Doğrulandı' && i.state !== 'Yok sayıldı'),
  );
  function issueTitle(i: Issue) {
    return i.plain ? (i18n.lang === 'tr' ? i.plain.tr.title : i.plain.en.title) : i.title;
  }

  // Background requests of the dev tools are not the user's flows; show what people do first.
  const order: Record<string, number> = { eylem: 0, yukleme: 1, istek: 2, is: 3 };
  const visible = $derived(
    flows
      .filter((f) => f.runs_24h > 0)
      .sort((a, b) => order[a.trigger_kind] - order[b.trigger_kind] || b.errors_24h - a.errors_24h || b.last_seen.localeCompare(a.last_seen)),
  );
  const failing = $derived(visible.filter((f) => f.errors_24h > 0).length);

  function name(f: Flow) {
    return f.plain_name ? (i18n.lang === 'tr' ? f.plain_name.tr : f.plain_name.en) : f.name;
  }

  async function load() {
    try {
      [flows, issues] = await Promise.all([api.flows(), api.issues()]);
      loaded = true;
      if (!selected && visible.length) selected = visible[0].flow_id;
      if (selected) detail = await api.flow(selected);
    } catch {
      /* keep the last view */
    }
  }
  async function pick(id: string) {
    selected = id;
    detail = await api.flow(id);
  }
  onMount(() => {
    load();
    const h = setInterval(load, 4000);
    return () => clearInterval(h);
  });

  const failedKey = $derived.by(() => {
    if (!detail) return '';
    // An open issue names the step where the flow really stops (the deepest error); the last run's
    // first failing span is often its parent request. Mark the same step the issue page marks.
    const open = flowIssues[0];
    if (open?.step_kind && open.step) {
      const hit = detail.steps.find((s) => s.kind === open.step_kind && s.technical === open.step);
      if (hit) return hit.key;
    }
    const last = detail.runs?.[0];
    if (!last || last.outcome !== 'hata' || last.failed_seq < 0) return '';
    const shape = detail.shapes?.find((s) => s.shape_id === last.shape_id);
    return shape?.steps[last.failed_seq]?.key ?? '';
  });
</script>

<div class="head">
  <div>
    <h1>{t('flows')}</h1>
    {#if loaded}<p class="lede">{t('flowsLede', { n: visible.length, e: failing })}</p>{/if}
  </div>
</div>

{#if loaded && visible.length === 0}
  <p class="panel empty">{t('flowsEmpty')}</p>
{:else}
  <div class="split">
    <section class="list" aria-label={t('flows')}>
      {#each visible as f (f.flow_id)}
        <button type="button" class="row" class:active={f.flow_id === selected} onclick={() => pick(f.flow_id)}>
          <span class="icon {f.errors_24h > 0 ? 'bad' : 'good'}" role="img" aria-label={f.errors_24h > 0 ? t('failing') : t('healthy')}
            ><svg viewBox="0 0 16 16" width="12" height="12" aria-hidden="true"
              >{#if f.errors_24h > 0}<path d="M4 4l8 8M12 4l-8 8" />{:else}<path d="M3.5 8.5l3 3 6-7" />{/if}</svg
            ></span
          >
          <span class="txt">
            <span class="name">{name(f)}</span>
            <span class="sub" title={f.estimated ? t('estimatedHint') : undefined}>{f.estimated ? '~' : ''}{f.runs_24h} {t('runs')}{#if f.errors_24h > 0} · <b class="err">{f.errors_24h} {t('errors')}</b>{/if}</span>
          </span>
          <span class="speed {f.speed}" title={t('speedHint')}>
            <span class="mono">{f.p75_us ? ms(f.p75_us) : ms(f.last_duration_us)}</span>
            <span class="lbl">{t(`speed_${f.speed}`)}</span>
          </span>
        </button>
      {/each}
    </section>

    {#if detail}
      <section class="panel detail">
        <div class="dhead">
          <h2>{name(detail)}</h2>
          <span class="muted">{ago(detail.last_seen, i18n.lang)}</span>
        </div>
        <LineView steps={detail.steps} {failedKey} />
        {#each flowIssues as i (i.issue_id)}
          <a class="issue" href={`/issues/${i.numara}`}>
            <span class="itxt">
              <span class="ilbl">{t('flowIssue')}</span>
              <b>{issueTitle(i)}</b>
            </span>
            <StateBadge state={i.state} />
            <span class="go">{t('openIssue')} →</span>
          </a>
        {/each}
        {#if detail.shapes && detail.shapes.length > 1}
          <h3>{t('variants')}</h3>
          <ul class="shapes">
            {#each detail.shapes as s (s.shape_id)}
              <li>
                <span class="mono">{s.runs}×</span>
                <span class:err={s.ends_in_error}>{s.steps.map((x) => x.technical + (x.http_status ? ` (${x.http_status})` : '')).join(' → ')}</span>
              </li>
            {/each}
          </ul>
        {/if}
        <h3>{t('recentRuns')}</h3>
        <table>
          <tbody>
            {#each detail.runs.slice(0, 8) as r (r.trace_id)}
              <tr>
                <td class:err={r.outcome === 'hata'}>{r.outcome === 'hata' ? t('failed') : t('ok')}</td>
                <td class="mono">{ms(r.duration_us)}</td>
                <td class="muted">{ago(r.ts, i18n.lang)}</td>
                <td class="mono muted" title={r.sampled_out ? t('sampledOutHint') : undefined}
                  >{r.trace_id.slice(0, 8)}{#if r.sampled_out} · {t('sampledOut')}{/if}</td
                >
              </tr>
            {/each}
          </tbody>
        </table>
      </section>
    {/if}
  </div>
{/if}

<style>
  .split {
    display: grid;
    grid-template-columns: minmax(280px, 380px) 1fr;
    gap: 24px;
    align-items: start;
  }
  @media (max-width: 900px) {
    .split {
      grid-template-columns: 1fr;
    }
  }
  .list {
    display: grid;
    gap: 8px;
    min-width: 0;
  }
  .row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-height: 64px;
    padding: 10px 14px;
    text-align: left;
    background: var(--yuzey);
    border: 1px solid var(--cizgi);
    border-radius: 8px;
    color: var(--murekkep);
    font: inherit;
    cursor: pointer;
  }
  .row.active {
    border-color: var(--murekkep);
  }
  .icon {
    flex: 0 0 22px;
    height: 22px;
    border-radius: 50%;
    display: inline-grid;
    place-items: center;
    font-size: 12px;
    font-weight: 700;
    border: 2px solid currentColor;
  }
  .icon svg {
    fill: none;
    stroke: currentColor;
    stroke-width: 2.4;
  }
  .good {
    color: var(--murekkep-2);
  }
  .issue {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    gap: 8px 16px;
    padding: 12px 16px;
    border: 1px solid var(--hata);
    border-radius: 8px;
    background: var(--hata-acik);
    color: var(--murekkep);
    text-decoration: none;
  }
  .issue:hover .go {
    text-decoration: underline;
  }
  .itxt {
    flex: 1 1 260px;
    display: grid;
    gap: 2px;
  }
  .ilbl {
    font-size: 12px;
    color: var(--murekkep-2);
  }
  .go {
    color: var(--baglanti);
    font-weight: 600;
  }
  .bad {
    color: var(--hata);
  }
  .txt {
    flex: 1;
    min-width: 0;
    display: grid;
  }
  .name {
    font-weight: 600;
    overflow-wrap: anywhere;
  }
  .sub {
    color: var(--murekkep-2);
    font-size: 13px;
  }
  .err {
    color: var(--hata);
  }
  .dur {
    color: var(--murekkep-2);
  }
  .detail {
    padding: 20px;
    display: grid;
    gap: 16px;
    min-width: 0;
  }
  .dhead {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    flex-wrap: wrap;
  }
  h3 {
    margin: 4px 0 0;
    font: 600 13px/18px var(--sans);
    color: var(--murekkep-2);
  }
  .shapes {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 6px;
    font-size: 13px;
  }
  .shapes li {
    display: flex;
    gap: 10px;
  }
  table {
    border-collapse: collapse;
    width: 100%;
  }
  td {
    padding: 8px 8px 8px 0;
    border-bottom: 1px solid var(--gomuk);
  }
  .empty {
    padding: 24px;
    color: var(--murekkep-2);
  }
  .speed {
    display: grid;
    justify-items: end;
    gap: 2px;
    font-size: 12px;
  }
  .speed .lbl {
    color: var(--murekkep-2);
  }
  .speed.yavas .lbl {
    color: var(--yavas);
    font-weight: 600;
  }
  .speed.hizli .lbl {
    color: var(--dogrulandi);
  }
</style>
