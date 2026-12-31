<script lang="ts">
	// The keys with which the language models of the reader reach the debates. The secret of a key is
	// shown once, in a text that can be given to the model as it is.
	import { page } from '$app/state';
	import { api, errorMessage } from '$lib/api';
	import { ago, t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import type { LlmKey } from '$lib/types';
	import Connector from '$lib/components/Connector.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';

	let keys = $state<LlmKey[] | null>(null);
	let made = $state<{ key: LlmKey; secret: string } | null>(null);
	let model = $state('');
	let error = $state('');
	let copied = $state(false);
	const url = `${location.origin}/api/v1/llm`;
	const prompt = $derived(made ? t('llm.prompt', { url, key: made.secret }) : '');

	async function act(work: () => Promise<unknown>) {
		error = '';
		try {
			await work();
			keys = await api.llmKeys();
		} catch (e) {
			error = errorMessage(e);
		}
	}
	$effect(() => {
		void session.handle; // somebody else's keys, and never the secret of the one before
		keys = made = null;
		if (session.handle) act(async () => {});
	});
	const create = () => act(async () => {
		made = await api.createLlmKey(model.trim());
		model = '';
		copied = false;
	});
	const revoke = (k: LlmKey) => act(async () => {
		await api.revokeLlmKey(k.id);
		if (made?.key.id === k.id) made = null;
	});
	async function copy() {
		try {
			await navigator.clipboard.writeText(prompt);
			copied = true;
		} catch (e) {
			error = errorMessage(e);
		}
	}
</script>

<svelte:head><title>{t('llm.keys')} · Elenchi</title></svelte:head>

<h1>{t('llm.keys')}</h1>
{#if !page.url.hash.startsWith('#connector=')} <!-- else what the connector asks comes first -->
	<p class="intro">{t('llm.ways')}</p>
	<ul class="ways">
		<li><a class="card" href="#connector-h"><strong>{t('llm.wayAgents')}</strong><span>{t('llm.wayAgentsHint')}</span></a></li>
		<li><a class="card" href="#keys-h"><strong>{t('llm.wayKey')}</strong><span>{t('llm.wayKeyHint')}</span></a></li>
	</ul>
{/if}
<Connector />
<h2 id="keys-h">{t('llm.keysTitle')}</h2>
<p class="intro">{t('llm.keysHow')}</p>
<p class="intro">{t('llm.keysIntro')}</p>
{#if error}<p class="error" role="alert">{error}</p>{/if}

{#if !session.handle}
	<p class="card">{t('llm.signIn')}</p>
{:else}
	<form class="card stack" onsubmit={(e) => { e.preventDefault(); create(); }}>
		<label for="model">{t('llm.model')}</label>
		<div class="row">
			<input id="model" bind:value={model} maxlength="60" required aria-describedby="model-hint" />
			<button class="primary" type="submit" disabled={!model.trim()}>{t('llm.create')}</button>
		</div>
		<p id="model-hint" class="small muted">{t('llm.modelHint')}</p>
	</form>

	{#if made}
		<section class="card" aria-labelledby="made-h">
			<h3 id="made-h">{t('llm.created', { model: made.key.model })}</h3>
			<p><strong>{t('llm.once')}</strong> {t('llm.reach', { url })}</p>
			<label class="small">{t('llm.paste')}
				<textarea readonly rows="4" value={prompt}></textarea>
			</label>
			<div class="row"><button onclick={copy}>{t(copied ? 'llm.copied' : 'llm.copy')}</button></div>
		</section>
	{/if}

	<h3>{t('llm.active')}</h3>
	{#if keys}
		<ul>
			{#each keys as k (k.id)}
				<li class="card">
					<span><strong>{k.model}</strong> <span class="small muted">{k.last_used_at ? t('llm.used', { when: ago(k.last_used_at) }) : t('llm.unused')}</span></span>
					<button onclick={() => revoke(k)}>{t('llm.revoke')}</button>
				</li>
			{:else}
				<li class="muted">{t('llm.none')}</li>
			{/each}
		</ul>
	{:else if !error}
		<Skeleton variant="lines" count={2} />
	{/if}
{/if}

<style>
	.intro { max-width: 46rem; color: var(--ink-3); }
	form p, section p, section h3 { margin: 0; }
	input { flex: 1; min-width: 12rem; }
	section { margin-top: 1rem; display: grid; gap: .8rem; }
	textarea { overflow-wrap: anywhere; }
	ul { list-style: none; margin: 0; padding: 0; display: grid; gap: .6rem; }
	.ways { grid-template-columns: repeat(auto-fit, minmax(min(100%, 18rem), 1fr)); margin-bottom: 2rem; }
	.ways a { display: grid; gap: .3rem; align-content: start; height: 100%; margin: 0; color: inherit; text-decoration: none; }
	.ways a:hover strong { text-decoration: underline; }
	.ways span { color: var(--ink-3); }
	#keys-h { scroll-margin-top: 80px; margin-top: 2.5rem; padding-top: 1.5rem; border-top: 1px solid var(--rule); }
	li.card { margin: 0; display: flex; flex-wrap: wrap; gap: .6rem; align-items: center; justify-content: space-between; }
</style>
