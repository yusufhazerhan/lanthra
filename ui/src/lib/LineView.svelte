<script lang="ts">
  import type { Step } from './api';
  import { ms } from './api';
  import { t } from './i18n.svelte';

  // A flow drawn as a transit line: stops left to right (docs/10 §2 "hat şeması").
  // failedKey marks where it broke; later stops under the same request are drawn faded.
  let { steps, failedKey = '', durations = null }: { steps: Step[]; failedKey?: string; durations?: Record<string, number> | null } =
    $props();

  const failedIdx = $derived(steps.findIndex((s) => s.key === failedKey));
  function state(i: number): 'ok' | 'broken' | 'after' {
    if (failedIdx < 0) return 'ok';
    if (i === failedIdx) return 'broken';
    const f = steps[failedIdx];
    if (i > failedIdx && steps[i].parent === f.parent) return 'after';
    if (i > failedIdx && steps[i].parent === f.seq) return 'after';
    return 'ok';
  }
  function dur(s: Step): number {
    if (durations && durations[String(s.seq)] !== undefined) return durations[String(s.seq)];
    return s.duration_us;
  }
</script>

<div class="scroll">
  <ol class="line" style="--n: {steps.length}">
    {#each steps as s, i (s.seq)}
      {@const st = state(i)}
      <li class="stop {st}">
        <span class="dot" class:pulse={st === 'broken'} aria-hidden="true"></span>
        <span class="kind">{t(`lane_${s.kind}`)}</span>
        <span class="tech mono">{s.technical}{#if s.repeat > 1}<b class="rep"> ×{s.repeat}</b>{/if}</span>
        <span class="meta mono">
          {#if st === 'broken'}{t('brokeHere')}{:else if st === 'after'}{t('notReached')}{:else}{ms(dur(s))}{/if}
        </span>
      </li>
    {/each}
  </ol>
</div>

<style>
  .scroll {
    overflow-x: auto;
    padding-bottom: 4px;
  }
  .line {
    list-style: none;
    margin: 0;
    padding: 12px 0 0;
    display: grid;
    grid-template-columns: repeat(var(--n), minmax(150px, 1fr));
    min-width: calc(var(--n) * 150px);
    position: relative;
  }
  .line::before {
    content: '';
    position: absolute;
    left: 12px;
    right: 12px;
    top: 23px;
    height: 3px;
    background: var(--cizgi-koyu);
    border-radius: 2px;
  }
  .stop {
    position: relative;
    display: grid;
    gap: 4px;
    padding-right: 12px;
    align-content: start;
  }
  .dot {
    width: 24px;
    height: 24px;
    border-radius: 50%;
    background: var(--yuzey);
    border: 3px solid var(--murekkep);
    position: relative;
    z-index: 1;
  }
  .kind {
    margin-top: 10px;
    font: 600 11px/16px var(--sans);
    letter-spacing: 0.06em;
    color: var(--murekkep-3);
  }
  .tech {
    overflow-wrap: anywhere;
    font-weight: 500;
  }
  .rep {
    color: var(--yavas);
  }
  .meta {
    color: var(--murekkep-2);
    font-variant-numeric: tabular-nums;
  }
  .broken .dot {
    border-color: var(--hata);
    background: var(--hata-acik);
  }
  .broken .meta {
    color: var(--hata);
    font-weight: 600;
  }
  .after {
    opacity: 0.45;
  }
  .after .dot {
    border-style: dashed;
    border-color: var(--cizgi-koyu);
  }
</style>
