<script lang="ts">
	// The ideas that several debates talk about, as a map, then the expressions that could get a page.
	import { api, errorMessage } from '$lib/api';
	import { layout, titled } from '$lib/ideas';
	import { t } from '$lib/i18n.svelte';
	import { session } from '$lib/session.svelte';
	import Skeleton from '$lib/components/Skeleton.svelte';
	import type { IdeaMap, IdeaRef } from '$lib/types';

	const OFTEN = 3; // claims about both, from which a line joins two ideas
	const SHOWN = 8;

	let map = $state.raw<IdeaMap | null>(null);
	/** Those of the first reading: one that is dealt with stays in place, so that it can be undone. */
	let rows = $state.raw<IdeaMap['expressions']>([]);
	let done = $state<Record<string, { says: string; page?: string; undo: () => Promise<unknown> }>>({});
	let failed = $state<Record<string, string>>({});
	let choosing = $state('');
	let target = $state('');
	let error = $state('');
	let all = $state(false);
	let picked = $state('');
	let width = $state(0);

	async function read() {
		map = await api.ideas();
	}
	$effect(() => {
		void session.handle; // who reads changes what there is
		done = {};
		read().then(() => (rows = map!.expressions)).catch((e) => (error = errorMessage(e)));
	});

	const often = $derived((map?.links ?? []).filter((l) => l.claims >= OFTEN));
	const drawn = $derived(map?.ideas.length && width ? layout(map.ideas, often, width) : null);
	const selected = $derived(map?.ideas.find((i) => i.id === picked) ?? map?.ideas[0]);
	const together = $derived.by(() => {
		const names = new Map(map?.ideas.map((i) => [i.id, i.name]));
		return often.filter((l) => l.a === selected?.id || l.b === selected?.id).sort((x, y) => y.claims - x.claims)
			.map((l) => names.get(l.a === selected?.id ? l.b : l.a)!);
	});

	async function settle(name: string, act: () => Promise<{ says: string; page?: string; undo: () => Promise<unknown> }>) {
		failed[name] = '';
		try {
			done[name] = await act();
			choosing = '';
			await read();
		} catch (e) {
			failed[name] = errorMessage(e);
		}
	}
	const open = (name: string) => settle(name, async () => {
		const { id } = await api.openIdea(name);
		picked = id;
		return { says: t('ideas.opened'), page: id, undo: () => api.closeIdea(id) };
	});
	const attach = (name: string, idea: IdeaRef) => settle(name, async () => {
		const { id } = await api.nameIdea(idea.id, name);
		return { says: t('ideas.attached', { x: titled(idea.name) }), undo: () => api.removeIdeaName(idea.id, id) };
	});
	const dismiss = (name: string) => settle(name, async () => {
		const { id } = await api.dismissExpression(name);
		return { says: t('ideas.dismissed'), undo: () => api.proposeExpressionAgain(id) };
	});
	async function undo(name: string) {
		failed[name] = '';
		try {
			await done[name].undo();
			delete done[name];
			await read();
		} catch (e) {
			failed[name] = errorMessage(e);
		}
	}
	function choose(name: string) {
		choosing = choosing === name ? '' : name;
		target = map?.ideas[0]?.id ?? '';
	}
</script>

<svelte:head><title>{t('ideas.title')} · Elenchi</title></svelte:head>

<header>
	<h1>{t('ideas.title')}</h1>
	<p>{t('ideas.intro')}</p>
</header>

{#if error}<p class="error" role="alert">{error}</p>
{:else if !map}<Skeleton variant="block" height="24rem" />
{:else}
	{#if map.ideas.length}
		<section class="map">
			<div class="canvas" bind:clientWidth={width} style:height="{drawn?.height ?? 300}px" role="group" aria-label={t('ideas.map')}>
				{#if drawn}
					<svg aria-hidden="true" width="100%" height="100%">
						{#each [...often].sort((a, b) => Number([a.a, a.b].includes(selected!.id)) - Number([b.a, b.b].includes(selected!.id))) as l (l.a + l.b)}
							{@const [a, b] = [drawn.places.get(l.a), drawn.places.get(l.b)]}
							{#if a && b}<line x1={a.x} y1={a.y} x2={b.x} y2={b.y} class:on={l.a === selected?.id || l.b === selected?.id} stroke-width={Math.min(6, l.claims / 2)} />{/if}
						{/each}
					</svg>
					{#each map.ideas as i (i.id)}
						{@const at = drawn.places.get(i.id)}
						{#if at}
							<button class="node" class:on={i.id === selected?.id} aria-pressed={i.id === selected?.id} style:left="{at.x}px" style:top="{at.y}px" onclick={() => (picked = i.id)}>
								<strong>{titled(i.name)}</strong><span>{i.claims}<span class="visually-hidden"> {t('ideas.claims', { n: i.claims }).replace(/^\d+ /, '')}</span></span>
							</button>
						{/if}
					{/each}
				{/if}
			</div>
			{#if selected}
				<div class="picked" aria-live="polite">
					<p><strong>{titled(selected.name)}</strong>{t('ideas.colon')}{t('ideas.claims', { n: selected.claims })} {t('ideas.inDebates', { n: selected.debates })}.
						{together.length ? t('ideas.often', { x: together.join(', ') }) : t('ideas.alone')}</p>
					<a class="btn primary" href="/ideas/{selected.id}">{t('ideas.open')}</a>
				</div>
			{/if}
		</section>
	{:else}<p class="card">{t(rows.length ? 'ideas.none' : 'ideas.nothing')}</p>{/if}

	{#if rows.length}
		<section aria-labelledby="recurring">
			<h2 id="recurring">{t('ideas.recurring')}</h2>
			<p class="muted">{t('ideas.recurringHint')}</p>
			<ul>
				{#each all ? rows : rows.slice(0, SHOWN) as r (r.name)}
					{@const d = done[r.name]}
					<li>
						<p><strong>{titled(r.name)}</strong><br /><span class="muted">{t('ideas.claims', { n: r.claims })}, {t('ideas.debates', { n: r.debates })}</span></p>
						{#if d}
							<div class="acts" role="status"><span>{d.says}</span>
								{#if d.page}<a href="/ideas/{d.page}">{t('ideas.open')}</a>{/if}
								<button onclick={() => undo(r.name)}>{t('ideas.cancel')}</button></div>
						{:else if session.handle}
							{@const like = r.like && map.ideas.find((i) => i.id === r.like!.id)}
							<div class="acts" role="group" aria-label={titled(r.name)}>
								<button onclick={() => open(r.name)}>{t('ideas.make')}</button>
								{#if like}<button class="primary" onclick={() => attach(r.name, like)}>{t('ideas.sameAs', { x: titled(like.name) })}</button>
								{:else if map.ideas.length}<button aria-expanded={choosing === r.name} onclick={() => choose(r.name)}>{t('ideas.same')}</button>{/if}
								<button onclick={() => dismiss(r.name)}>{t('ideas.dismiss')}</button>
							</div>
						{/if}
						{#if choosing === r.name && !d}
							<form onsubmit={(e) => { e.preventDefault(); attach(r.name, map!.ideas.find((i) => i.id === target)!); }}>
								<label>{t('ideas.attachTo')}<select bind:value={target}>{#each map.ideas as i (i.id)}<option value={i.id}>{titled(i.name)}</option>{/each}</select></label>
								<button class="primary">{t('ideas.attach')}</button>
							</form>
						{/if}
						{#if failed[r.name]}<p class="error" role="alert">{failed[r.name]}</p>{/if}
					</li>
				{/each}
			</ul>
			{#if !all && rows.length > SHOWN}<button onclick={() => (all = true)}>{t('ideas.more', { n: rows.length - SHOWN })}</button>{/if}
		</section>
	{/if}
{/if}

<style>
	header { max-width: 47rem; margin: 12px 0 20px; }
	h1 { font-size: clamp(1.9rem, 3.6vw, 2.6rem); letter-spacing: -.03em; }
	header p { margin: 0; font-size: 1.125rem; text-wrap: pretty; }
	section { margin-bottom: 20px; padding: clamp(18px, 2.6vw, 32px); border-radius: 14px; background: var(--surface); }
	h2 { font-size: 1.5rem; }
	section > .muted { max-width: 45rem; }

	.map { padding: clamp(12px, 2vw, 24px); }
	.canvas { position: relative; }
	svg { position: absolute; inset: 0; }
	line { stroke: var(--rule); }
	line.on { stroke: var(--ink); }
	.node {
		position: absolute; transform: translate(-50%, -50%); width: max-content; max-width: min(210px, 39%); min-height: 44px; padding: 6px 14px;
		border: 1px solid var(--field); border-radius: 22px; background: var(--surface); font-size: .95rem; line-height: 1.2; text-align: center; hyphens: auto;
	}
	.node:not(:disabled):active { transform: translate(-50%, -50%) scale(.97); }
	.node:hover { border-color: var(--ink); }
	.node.on { background: var(--ink); color: var(--paper); border-color: var(--ink); }
	.node > span { display: block; font-size: .875rem; }
	.picked { display: flex; flex-wrap: wrap; gap: 10px 24px; align-items: center; margin-top: 12px; padding: 16px 8px 4px; border-top: 1px solid var(--rule); }
	.picked p { flex: 1 1 320px; margin: 0; }
	.btn, .acts button, form button, section > button { min-height: 44px; padding: 0 14px; font-size: 1rem; }
	.btn { display: inline-flex; align-items: center; }

	ul { margin: 0; padding: 0; list-style: none; }
	li { display: flex; flex-wrap: wrap; gap: 10px 24px; align-items: center; padding: 14px 0; border-top: 1px solid var(--rule); }
	li > p:first-child { flex: 1 1 280px; margin: 0; }
	li strong { font-size: 1.06rem; }
	.acts { display: flex; flex-wrap: wrap; gap: 8px 12px; align-items: center; }
	form { flex: 1 0 100%; display: flex; flex-wrap: wrap; gap: 8px; align-items: end; }
	label { flex: 0 1 20rem; margin: 0; }
	select { min-height: 44px; }
	.error { flex: 1 0 100%; margin: 0; }

	@media (max-width: 600px) { .node { padding: 6px 7px; font-size: .82rem; } .node > span { font-size: .8rem; } }
</style>
