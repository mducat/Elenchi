<script lang="ts">
	// The connector of the reader: linking the one that just opened this page, how to open one, and those there are.
	import { page } from '$app/state';
	import { replaceState } from '$app/navigation';
	import { linked, watchConnectors } from '$lib/agents.svelte';
	import { api, errorMessage } from '$lib/api';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { LlmOffer } from '$lib/types';

	const named = (all: LlmOffer[]) => all.map((o) => (o.paid ? t('connector.paid', { x: o.name }) : o.name)).join(', ') || t('connector.none');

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
	async function download() {
		error = '';
		try {
			const { connectorZip } = await import('$lib/connectorZip');
			const a = document.createElement('a');
			a.href = URL.createObjectURL(await connectorZip(location.origin, t('connector.noPython')));
			a.download = 'elenchi-connecteur.zip';
			a.click();
			setTimeout(() => URL.revokeObjectURL(a.href), 60_000);
		} catch (e) {
			error = errorMessage(e);
		}
	}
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
					<span><strong>{c.name}</strong> <span class="muted">{t(c.open ? 'connector.open' : 'connector.closed')}</span>
						{#if c.models}<br /><span class="muted">{t('connector.models', { x: named(c.models) })}</span>{/if}</span>
					<button onclick={() => act(() => api.unlinkConnector(c.id))}>{t('connector.unlink')}</button>
				</li>
			{/each}
		</ul>
	{/if}
	{#if !linked.list?.some((c) => c.open) && !pending}
		<h3>{t('connector.getTitle')}</h3>
		<p class="muted">{t('connector.getHint')}</p>
		<p><button class="primary" onclick={download}>{t('connector.get')}</button></p>
		<ol>
			<li>{t('connector.unzip')}</li>
			<li>{t('connector.windows')} {t('connector.unix')}</li>
		</ol>
		{#if !linked.list?.length}<p class="muted">{t('connector.first')}</p>{/if}
		<p class="muted">{t('connector.how')}</p>
		<pre>{command}</pre>
	{/if}
	<details>
		<summary>{t('connector.others')}</summary>
		<p>{t('connector.othersHint')}</p>
		<pre>python scripts/connector.py --models</pre>
		<p>{t('connector.keys')}</p>
	</details>
</section>

<style>
	section { display: grid; gap: 12px; margin: 0 0 32px; }
	h2, h3, p, pre { margin: 0; }
	h2 { scroll-margin-top: 96px; }
	p { max-width: 46rem; }
	.ask { display: grid; gap: 12px; }
	pre { padding: 10px 14px; border: 1px solid var(--rule); border-radius: 8px; white-space: pre-wrap; overflow-wrap: anywhere; }
	ol { margin: 0; padding-left: 1.3rem; display: grid; gap: 6px; max-width: 46rem; }
	summary { cursor: pointer; font-weight: 600; min-height: 44px; align-content: center; }
	details[open] { display: grid; gap: 12px; }
	details p, details pre { margin-top: 10px; }
	ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .6rem; }
	li.card { margin: 0; display: flex; flex-wrap: wrap; gap: .6rem; align-items: center; justify-content: space-between; }
	button { min-height: 44px; }
</style>
