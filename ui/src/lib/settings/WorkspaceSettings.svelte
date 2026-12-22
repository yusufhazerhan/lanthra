<!-- Settings: which projects belong together and who sees them. Server admins manage; others see their own. -->
<script lang="ts">
  import { onMount } from 'svelte';
  import { type Workspace, api } from '$lib/api';
  import { isServerAdmin } from '$lib/auth.svelte';
  import { t } from '$lib/i18n.svelte';

  // E-mail addresses that have an account (server admins only).
  let { accounts }: { accounts: string[] } = $props();

  const roles = ['viewer', 'developer', 'admin'];
  let list = $state<Workspace[]>([]);
  let projects = $state<string[]>([]);
  let error = $state('');
  let name = $state('');
  // Per workspace: what is being typed into its two forms.
  let project = $state<Record<number, string>>({});
  let email = $state<Record<number, string>>({});
  let role = $state<Record<number, string>>({});

  const free = $derived(projects.filter((p) => !list.some((w) => w.projects.includes(p))));

  async function load() {
    list = await api.workspaces();
    if (isServerAdmin()) projects = (await api.projects()).projects.map((p) => p.project);
  }
  async function act(fn: () => Promise<unknown>) {
    error = '';
    try {
      await fn();
      await load();
    } catch (e) {
      error = (e as Error).message;
    }
  }
  onMount(() => act(async () => {}));

  function create(e: SubmitEvent) {
    e.preventDefault();
    if (list.length === 0 && !confirm(t('wsFirstConfirm'))) return;
    act(async () => {
      await api.createWorkspace(name);
      name = '';
    });
  }
  function remove(w: Workspace) {
    const last = list.length === 1 ? ` ${t('wsDeleteLast')}` : '';
    if (confirm(t('wsDeleteConfirm', { v: w.name }) + last)) act(() => api.deleteWorkspace(w.id));
  }
  function addProject(e: SubmitEvent, id: number) {
    e.preventDefault();
    act(async () => {
      await api.addWorkspaceProject(id, project[id]);
      project[id] = '';
    });
  }
  function addMember(e: SubmitEvent, id: number) {
    e.preventDefault();
    act(async () => {
      await api.setWorkspaceMember(id, email[id], role[id] ?? 'developer');
      email[id] = '';
    });
  }
  const hasAccount = (address: string) => accounts.some((a) => a.toLowerCase() === address);
</script>

{#if isServerAdmin()}
  <section class="panel settings">
    <h2>{t('wsTitle')}</h2>
    <p class="muted">{list.length ? t('wsLedeOn') : t('wsLede')}</p>
    {#if error}<p class="err" role="alert">{error}</p>{/if}
    <datalist id="ws-projects">{#each free as p (p)}<option value={p}></option>{/each}</datalist>
    <datalist id="ws-accounts">{#each accounts as a (a)}<option value={a}></option>{/each}</datalist>

    {#each list as w (w.id)}
      <section class="ws" aria-labelledby="ws-{w.id}">
        <div class="head">
          <h3 id="ws-{w.id}">{w.name}</h3>
          <button type="button" class="btn small" onclick={() => remove(w)}>{t('wsDelete')}</button>
        </div>

        <h4>{t('wsProjects')}</h4>
        {#if w.projects.length === 0}<p class="muted">{t('noneYet')}</p>{/if}
        <ul class="list">
          {#each w.projects as p (p)}
            <li>
              <strong class="grow">{p}</strong>
              <button type="button" class="btn small" aria-label={t('wsRemoveNamed', { v: p })} onclick={() => act(() => api.removeWorkspaceProject(w.id, p))}>{t('wsRemove')}</button>
            </li>
          {/each}
        </ul>
        <form class="row" onsubmit={(e) => addProject(e, w.id)}>
          <label><span>{t('project')}</span><input required list="ws-projects" maxlength="64" bind:value={project[w.id]} /></label>
          <button class="btn" type="submit">{t('wsAddProject')}</button>
        </form>

        <h4>{t('wsMembers')}</h4>
        {#if w.members.length === 0}<p class="muted">{t('noneYet')}</p>{/if}
        <ul class="list">
          {#each w.members as m (m.email)}
            <li>
              <strong>{m.email}</strong>
              <span class="muted">{#if !hasAccount(m.email)}{t('wsNoAccount')}{/if}</span>
              <select
                aria-label={`${t('role')}: ${m.email}`}
                value={m.role}
                onchange={(e) => act(() => api.setWorkspaceMember(w.id, m.email, (e.currentTarget as HTMLSelectElement).value))}
              >
                {#each roles as r (r)}<option value={r}>{t(`role_${r}`)}</option>{/each}
              </select>
              <button type="button" class="btn small" aria-label={t('wsRemoveNamed', { v: m.email })} onclick={() => act(() => api.removeWorkspaceMember(w.id, m.email))}>{t('wsRemove')}</button>
            </li>
          {/each}
        </ul>
        <form class="row" onsubmit={(e) => addMember(e, w.id)}>
          <label><span>{t('email')}</span><input type="email" required list="ws-accounts" bind:value={email[w.id]} /></label>
          <label class="narrow"
            ><span>{t('role')}</span>
            <select value={role[w.id] ?? 'developer'} onchange={(e) => (role[w.id] = (e.currentTarget as HTMLSelectElement).value)}>
              {#each roles as r (r)}<option value={r}>{t(`role_${r}`)}</option>{/each}
            </select></label
          >
          <button class="btn" type="submit">{t('wsAddMember')}</button>
        </form>
      </section>
    {/each}

    <form class="row" onsubmit={create}>
      <label><span>{t('wsName')}</span><input required maxlength="80" bind:value={name} /></label>
      <button class="btn btn-primary" type="submit">{t('wsCreate')}</button>
    </form>
  </section>
{:else if list.length}
  <section class="panel settings">
    <h2>{t('wsMine')}</h2>
    <ul class="list">
      {#each list as w (w.id)}
        <li>
          <strong>{w.name}</strong>
          <span class="muted">{w.projects.join(', ')}{#if w.members.length}<br />{t('wsMembers')}: {w.members.map((m) => m.email).join(', ')}{/if}</span>
          <span class="tag">{t(`role_${w.role}`)}</span>
        </li>
      {/each}
    </ul>
  </section>
{/if}

<style>
  .ws {
    display: grid;
    gap: 10px;
    padding: 16px;
    border: 1px solid var(--cizgi);
    border-radius: 8px;
  }
  .head {
    display: flex;
    flex-wrap: wrap;
    align-items: center;
    justify-content: space-between;
    gap: 8px;
  }
  .head h3 {
    margin: 0;
  }
  h4 {
    margin: 4px 0 0;
    font-size: 14px;
    font-weight: 600;
  }
  .grow {
    flex: 1;
  }
</style>
