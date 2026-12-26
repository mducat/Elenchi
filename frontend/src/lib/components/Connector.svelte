<script lang="ts">
	// The connector of the reader: linking the one that just opened this page, how to open one, and those there are.
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { linked, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';

	// What the program that opened the page says of itself: never its key.
	const asked = $derived.by(() => {
		const said = new URLSearchParams(page.url.hash.slice(1));
		const hash = said.get('connector') ?? '';
		return /^[0-9a-f]{64}$/.test(hash) ? { hash, name: (said.get('name')?.trim() || '?').slice(0, 60) } : null;
	});
	let answered = $state('');
	let done = $state(false);
	let error = $state('');
	const pending = $derived(asked && asked.hash !== answered ? asked : null);

	$effect(() => watchConnectors());
	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
			linked.list = await api.connectors();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	function close() {
		answered = asked?.hash ?? '';
		replaceState(page.url.pathname, {});
	}
	const link = (c: { hash: string; name: string }) => act(async () => {
		await api.linkConnector(c.name, c.hash);
		done = true;
		close();
	});
	const command = `python scripts/connector.py --url ${location.origin}`;
</script>

<section aria-labelledby="connector-h">
	<h2 id="connector-h">{t('connector.title')}</h2>
	{#if error}<p class="error" role="alert">{error}</p>{/if}
	{#if pending}
		<div class="card ask">
			<h3>{t('connector.ask', { x: pending.name })}</h3>
			<p>{t('connector.warn')}</p>
			{#if session.handle}
				<p>{t('connector.account', { x: session.handle })}</p>
				<div class="row">
					<button class="primary" onclick={() => link(pending)}>{t('connector.link')}</button>
					<button onclick={close}>{t('connector.not')}</button>
				</div>
			{:else}<p><strong>{t('connector.signIn')}</strong></p>{/if}
		</div>
	{/if}
	{#if done}<p role="status"><strong>{t('connector.linked')}</strong></p>{/if}
	<p class="muted">{t('connector.intro')}</p>
	{#if linked.list?.length}
		<ul>
			{#each linked.list as c (c.id)}
				<li class="card">
					<span><strong>{c.name}</strong> <span class="muted">{t(c.open ? 'connector.open' : 'connector.closed')}</span></span>
					<button onclick={() => act(() => api.unlinkConnector(c.id))}>{t('connector.unlink')}</button>
				</li>
			{/each}
		</ul>
	{/if}
	{#if !linked.list?.some((c) => c.open) && !pending}
		<p class="muted">{t('connector.how')}</p>
		<pre>{command}</pre>
		{#if !linked.list?.length}<p class="muted">{t('connector.first')}</p>{/if}
	{/if}
</section>

<style>
	section { display: grid; gap: 12px; margin: 0 0 32px; }
	h2, h3, p, pre { margin: 0; }
	p { max-width: 46rem; }
	.ask { display: grid; gap: 12px; }
	pre { padding: 10px 14px; border: 1px solid var(--rule); border-radius: 8px; white-space: pre-wrap; overflow-wrap: anywhere; }
	ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .6rem; }
	li.card { margin: 0; display: flex; flex-wrap: wrap; gap: .6rem; align-items: center; justify-content: space-between; }
	button { min-height: 44px; }
</style>
