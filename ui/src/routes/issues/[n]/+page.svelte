<script lang="ts">
  import { page } from '$app/state';
  import { onMount } from 'svelte';
  import {
    type FlowDetail,
    type IssueDetail,
    type PromptResult,
    type Step,
    ago,
    api,
    localFolder,
    scope,
    setLocalFolder,
  } from '$lib/api';
  import LineView from '$lib/LineView.svelte';
  import StateBadge from '$lib/StateBadge.svelte';
  import { auth, canWrite } from '$lib/auth.svelte';
  import { i18n, reasonText, stateName, t } from '$lib/i18n.svelte';

  const n = $derived(Number(page.params.n));
  let issue = $state<IssueDetail | null>(null);
  let flow = $state<FlowDetail | null>(null);
  let prompt = $state<PromptResult | null>(null);
  let note = $state('');
  let notice = $state('');
  let error = $state('');
  // On a live server the app's folder is the container's; the developer says where the code is
  // on this computer, once per project, and the browser remembers it (docs/12 §13.2).
  const live = $derived(auth.mode === 'server');
  let folder = $state('');
  let folderInput = $state('');
  let sendBox = $state<HTMLElement | null>(null);

  const text = $derived(issue?.plain ? (i18n.lang === 'tr' ? issue.plain.tr : issue.plain.en) : null);
  const appFrames = $derived(issue?.frames?.filter((f) => f.in_app) ?? []);
  // Slowness issues carry their measurement in the occurrence (F8): measured, target, repeats.
  const measure = $derived.by(() => {
    if (issue?.kind !== 'performans') return null;
    const r = issue.occurrences?.[0]?.request as Record<string, number> | undefined;
    return r ? { ms: r.sure_ms, target: r.esik_ms, repeat: r.tekrar } : null;
  });
  const writable = $derived(canWrite());
  // Where the issue stands on the three "what happens next" steps (docs/00 §10 state names).
  const nextDone = $derived.by(() => {
    switch (issue?.state) {
      case 'Gönderildi':
        return 0;
      case 'Düzeltme bekleniyor':
        return 1;
      case 'Doğrulandı':
        return 3;
      case 'Yok sayıldı':
        return -1;
      default:
        return 0;
    }
  });

  // The line drawn is the flow's main path (a run that got through), with the broken step
  // marked: everything after it is what the user never reached.
  const line = $derived.by((): { steps: Step[]; key: string } => {
    if (!flow || !issue) return { steps: [], key: '' };
    const occ = issue.occurrences?.[0];
    const failRun = flow.runs.find((r) => r.trace_id === occ?.trace_id);
    const failShape = flow.shapes.find((s) => s.shape_id === failRun?.shape_id);
    const key = failShape && occ && occ.failed_seq >= 0 ? (failShape.steps[occ.failed_seq]?.key ?? '') : '';
    const good = flow.shapes.find((s) => !s.ends_in_error && s.steps.some((x) => x.key === key));
    return { steps: (good ?? failShape ?? flow.shapes[0])?.steps ?? flow.steps, key };
  });

  async function load() {
    try {
      issue = await api.issue(n);
      const fid = issue.occurrences?.[0]?.flow_id;
      if (fid) flow = await api.flow(fid);
      error = '';
    } catch (e) {
      error = (e as Error).message;
    }
  }
  async function loadPrompt() {
    try {
      prompt = await api.prompt(n, i18n.lang, note, live ? folder : '');
    } catch {
      prompt = null;
    }
  }
  function saveFolder(e: SubmitEvent) {
    e.preventDefault();
    folder = folderInput.trim();
    setLocalFolder(scope.project, folder);
    loadPrompt();
  }
  onMount(() => {
    folder = folderInput = localFolder(scope.project);
    // An alert's "send to agent" link lands here with ?send=1: go straight to the hand-off.
    const toSend = page.url.searchParams.get('send') === '1';
    load()
      .then(loadPrompt)
      .then(() => {
        if (toSend) {
          sendBox?.scrollIntoView({ block: 'center' });
          sendBox?.querySelector<HTMLElement>('a, button, input')?.focus();
        }
      });
    const h = setInterval(load, 4000);
    return () => clearInterval(h);
  });
  $effect(() => {
    // Re-render the prompt when the language changes.
    void i18n.lang;
    if (issue) loadPrompt();
  });

  async function send(via: 'baglanti' | 'vscode') {
    // The <a href> opens the agent; this records the hand-off and moves the issue to Sent.
    try {
      await api.dispatch(n, via, note, i18n.lang, live ? folder : '');
      notice = t('sentNote');
      await load();
    } catch (e) {
      notice = (e as Error).message;
    }
  }
  async function copy() {
    if (!prompt) return;
    try {
      await navigator.clipboard.writeText(prompt.long);
      await api.dispatch(n, 'kopya', note, i18n.lang, live ? folder : '');
      notice = t('copied');
      await load();
    } catch (e) {
      notice = (e as Error).message;
    }
  }
  async function setState(s: string) {
    await api.setState(n, s, s === 'Yok sayıldı' ? 'panel' : '');
    await load();
  }
</script>

{#if error}
  <p class="panel pad">{error}</p>
{:else if issue}
  <a class="back" href="/issues">← {t('back')}</a>

  <div class="head">
    <div class="titles">
      <span class="no mono">#{issue.numara}</span>
      <h1>{text?.title ?? issue.title}</h1>
      <div class="row">
        <StateBadge state={issue.state} />
        {#if issue.plain}
          <span class="conf">{issue.plain.confidence === 'kesin' ? t('certain') : issue.plain.confidence === 'olasi' ? t('possible') : t('unknown')}</span>
        {/if}
      </div>
    </div>
    <div class="actions">
      {#if !writable}
        <span class="muted">{t('readOnly')}</span>
      {:else if issue.state === 'Yok sayıldı'}
        <button type="button" class="btn" onclick={() => setState('Yeni')}>{t('reopen')}</button>
      {:else if issue.state === 'Yeni'}
        <button type="button" class="btn" onclick={() => setState('Yok sayıldı')}>{t('ignore')}</button>
      {/if}
    </div>
  </div>

  <div class="grid">
    <div class="main">
      <section class="panel pad">
        <h2>{t('whatHappened')}</h2>
        <p class="big">{text?.what}</p>
        {#if issue.plain && !issue.plain.known && issue.message}
          <p class="msg mono">{issue.message}</p>
        {/if}
        {#if measure}
          <ul class="measure">
            {#if measure.ms != null}<li><span class="muted">{t('measured')}</span> <b class="mono">{measure.ms} ms</b></li>{/if}
            {#if measure.target}<li><span class="muted">{t('target')}</span> <b class="mono">≤ {measure.target} ms</b></li>{/if}
            {#if measure.repeat}<li><span class="muted">{t('repeats')}</span> <b class="mono">×{measure.repeat}</b></li>{/if}
          </ul>
        {/if}
        <h3>{t('likelyCause')}</h3>
        <p class="muted">{text?.cause}</p>
      </section>

      <section class="panel pad">
        <h2>{t('where')}</h2>
        {#if line.steps.length}<LineView steps={line.steps} failedKey={line.key} />{/if}
        <h3>{t('yourCode')}</h3>
        {#if appFrames.length}
          <ul class="frames">
            {#each appFrames.slice(0, 4) as f, i}
              <li class:first={i === 0}>
                <span class="mono">{f.file}:{f.line}</span>
                {#if f.function}<span class="muted"> — {f.function}</span>{/if}
                {#if !f.resolved}<span class="muted"> ({t('approx')})</span>{/if}
              </li>
            {/each}
          </ul>
        {:else}
          <p class="muted">{t('noLocation')}</p>
        {/if}
      </section>

      {#if prompt}
        <details class="panel pad preview">
          <summary>{t('promptPreview')}</summary>
          <pre class="code prompt">{prompt.long}</pre>
        </details>
      {/if}
    </div>

    <aside class="side">
      <section class="panel pad send-box" bind:this={sendBox}>
        <h2>{t('prompt')}</h2>
        <p class="muted">{t('promptLede')}</p>
        {#if live && writable}
          <form class="folder" onsubmit={saveFolder}>
            <label>
              <span>{t('localFolder')}</span>
              <input bind:value={folderInput} placeholder={t('localFolderHint')} autocomplete="off" spellcheck="false" />
            </label>
            <button class="btn" type="submit">{t('save')}</button>
          </form>
          <p class="muted small">{t('localFolderLede')}</p>
        {/if}
        <label class="note">
          <span>{t('note')}</span>
          <textarea rows="2" bind:value={note} onchange={loadPrompt}></textarea>
        </label>
        {#if !writable}<p class="muted">{t('readOnlyPrompt')}</p>{/if}
        <div class="send" hidden={!writable}>
          {#if prompt?.claude_link}
            <a class="btn btn-primary" href={prompt.claude_link} onclick={() => send('baglanti')}>{t('sendClaude')}</a>
            <button type="button" class="btn" onclick={copy}>{t('copy')}</button>
          {:else}
            <button type="button" class="btn btn-primary" onclick={copy} disabled={!prompt}>{t('copy')}</button>
          {/if}
          {#if prompt?.vscode_link}
            <a class="btn" href={prompt.vscode_link} onclick={() => send('vscode')}>{t('openVSCode')}</a>
          {/if}
        </div>
        {#if prompt?.link_error && !live}<p class="muted small">{t('linkMissing')}</p>{/if}
        {#if notice}<p class="notice" role="status">{notice}</p>{/if}

        <h3>{t('nextTitle')}</h3>
        <ol class="next">
          {#each [t('next1'), t('next2', { n: 3 }), t('next3')] as step, i}
            <li data-s={i < nextDone ? 'done' : i === nextDone ? 'now' : 'later'}>
              <span class="tick" aria-hidden="true"></span>
              <span>{step}{#if i === nextDone}<span class="sr"> ({t('nextNow')})</span>{/if}</span>
            </li>
          {/each}
        </ol>
        {#if live}<p class="muted small">{t('verifyLive')}</p>{/if}
      </section>
      <section class="panel pad">
        <h2>{t('whoAffected')}</h2>
        <p><b class="bignum">{issue.count}</b> {t('occurrences')}</p>
        <p class="muted">{issue.sessions_24h} {t('sessions')}</p>
        <p class="muted">{t('firstSeen')}: {ago(issue.first_seen, i18n.lang)} · {t('lastSeen')}: {ago(issue.last_seen, i18n.lang)}</p>
        {#if issue.first_release}<p class="muted">{t('firstRelease')}: <span class="mono">{issue.first_release.slice(0, 12)}</span></p>{/if}
      </section>
      <section class="panel pad">
        <h2>{t('history')}</h2>
        <ol class="hist">
          {#each issue.history as h}
            <li><b>{stateName(h.to)}</b> <span class="muted">· {ago(h.ts, i18n.lang)}</span>{#if h.reason}<br /><span class="muted">{reasonText(h.reason)}</span>{/if}</li>
          {/each}
        </ol>
      </section>
      <details class="panel pad">
        <summary>{t('technical')}</summary>
        <p class="muted">{t('technicalNote')}</p>
        <dl>
          <dt>{t('type')}</dt>
          <dd class="mono">{issue.error_type}</dd>
          {#if issue.message}<dt>{t('message')}</dt><dd class="mono">{issue.message}</dd>{/if}
        </dl>
        {#if issue.frames?.length}
          <h3>{t('frames')}</h3>
          <pre class="code">{issue.frames.map((f) => `${f.in_app ? '→' : ' '} ${f.function ?? ''} ${f.file}:${f.line ?? ''}`).join('\n')}</pre>
        {/if}
      </details>
    </aside>
  </div>
{/if}

<style>
  .folder {
    display: flex;
    flex-wrap: wrap;
    gap: 8px;
    align-items: end;
    margin: 8px 0;
  }
  .folder label {
    display: grid;
    gap: 4px;
    flex: 1 1 320px;
  }
  .folder input {
    min-height: 44px;
    padding: 0 12px;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 8px;
    background: var(--yuzey);
    color: var(--murekkep);
    font: 400 13px var(--mono);
  }
  .back {
    display: inline-flex;
    align-items: center;
    min-height: 44px;
    color: var(--murekkep-2);
    text-decoration: none;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    justify-content: space-between;
    gap: 16px;
  }
  .titles {
    display: grid;
    gap: 8px;
  }
  .no {
    color: var(--murekkep-3);
  }
  .row {
    display: flex;
    gap: 10px;
    align-items: center;
  }
  .conf {
    font-size: 12px;
    color: var(--murekkep-2);
  }
  .grid {
    display: grid;
    grid-template-columns: minmax(0, 1fr) 360px;
    gap: 24px;
    align-items: start;
  }
  @media (max-width: 1000px) {
    .grid {
      grid-template-columns: 1fr;
    }
  }
  .main,
  .side {
    display: grid;
    gap: 16px;
    min-width: 0;
  }
  .pad {
    padding: 20px;
    display: grid;
    gap: 10px;
  }
  .big {
    margin: 0;
    font-size: 16px;
    line-height: 24px;
    max-width: 70ch;
  }
  h3 {
    margin: 6px 0 0;
    font: 600 13px/18px var(--sans);
    color: var(--murekkep-2);
  }
  p {
    margin: 0;
  }
  .frames {
    margin: 0;
    padding: 0;
    list-style: none;
    display: grid;
    gap: 6px;
  }
  .frames .first .mono {
    color: var(--hata);
    font-weight: 600;
  }
  .note {
    display: grid;
    gap: 6px;
    font-size: 13px;
    color: var(--murekkep-2);
  }
  textarea {
    font: inherit;
    padding: 10px;
    border: 1px solid var(--cizgi-koyu);
    border-radius: 8px;
    background: var(--yuzey);
    color: var(--murekkep);
    resize: vertical;
  }
  .send {
    display: flex;
    flex-wrap: wrap;
    gap: 10px;
  }
  .send .btn {
    flex: 1 1 auto;
  }
  .small {
    font-size: 13px;
    line-height: 18px;
  }
  .next {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 10px;
  }
  .next li {
    display: grid;
    grid-template-columns: 18px 1fr;
    gap: 10px;
    align-items: start;
    color: var(--murekkep-2);
  }
  .tick {
    width: 14px;
    height: 14px;
    margin-top: 3px;
    border-radius: 50%;
    border: 2px solid var(--cizgi-koyu);
  }
  .next li[data-s='done'] .tick {
    border-color: var(--murekkep);
    background: var(--murekkep);
  }
  .next li[data-s='now'] {
    color: var(--murekkep);
    font-weight: 600;
  }
  .next li[data-s='now'] .tick {
    border-color: var(--murekkep);
    border-width: 4px;
  }
  .sr {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    clip-path: inset(50%);
  }
  .notice {
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--gonderildi);
    color: var(--gonderildi-yazi);
  }
  .prompt {
    max-height: 360px;
    overflow: auto;
  }
  .bignum {
    font-size: 28px;
  }
  .hist {
    margin: 0;
    padding-left: 18px;
    display: grid;
    gap: 8px;
  }
  details summary {
    cursor: pointer;
    font-weight: 600;
    padding-block: 12px;
    line-height: 20px;
  }
  dl {
    margin: 0;
    display: grid;
    gap: 4px;
  }
  dt {
    font-size: 12px;
    color: var(--murekkep-3);
  }
  dd {
    margin: 0 0 6px;
    overflow-wrap: anywhere;
  }
  .msg {
    margin: 8px 0 0;
    padding: 10px 12px;
    border-radius: 8px;
    background: var(--gomuk);
    overflow-wrap: anywhere;
  }
  .measure {
    list-style: none;
    margin: 10px 0 0;
    padding: 0;
    display: flex;
    flex-wrap: wrap;
    gap: 8px 20px;
  }
</style>
