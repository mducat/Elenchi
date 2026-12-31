<script lang="ts">
	// "More" menu of a debate: its synthesis, what others accept, its rules, setting it aside for moderators, export the argument graph (AIF / JSON-LD) and import
	// a published fact-check (schema.org ClaimReview) as a source.
	import { api, errorMessage } from '$lib/api';
	import { download, slug } from '$lib/download';
	import { t, quoted } from '$lib/i18n.svelte';
	import type { ClaimReviewImportResult, Debate, DebateAction } from '$lib/types';
	import DebateAside from './DebateAside.svelte';
	import { writer } from '$lib/writing.svelte';

	let { debate, onchange }: { debate: Debate; onchange?: () => void } = $props();
	const debateId = $derived(debate.id);
	let aside = $state<DebateAction | null>(null);

	let open = $state(false);
	let importing = $state(false);
	let doc = $state('');
	let error = $state('');
	let result = $state<ClaimReviewImportResult | null>(null);
	let root = $state<HTMLElement | null>(null);

	$effect(() => {
		if (!open) return;
		const outside = (e: PointerEvent) => root && !root.contains(e.target as Node) && (open = false);
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		document.addEventListener('pointerdown', outside, true);
		document.addEventListener('keydown', esc);
		return () => {
			document.removeEventListener('pointerdown', outside, true);
			document.removeEventListener('keydown', esc);
		};
	});

	async function save(format: 'aif' | 'jsonld') {
		error = '';
		try {
			const data = await api.exportDebate(debateId, format);
			download(JSON.stringify(data, null, 2), format === 'jsonld' ? 'application/ld+json' : 'application/json', `${slug(debate.title)}.${format === 'jsonld' ? 'jsonld' : 'aif.json'}`);
			open = false;
		} catch (e) {
			error = errorMessage(e);
		}
	}

	async function submit(e: SubmitEvent) {
		e.preventDefault();
		error = '';
		result = null;
		let parsed: unknown;
		try {
			parsed = JSON.parse(doc);
		} catch {
			error = t('tools.badJson');
			return;
		}
		try {
			result = await api.importClaimReview(debateId, parsed);
			doc = '';
			onchange?.();
		} catch (err) {
			error = errorMessage(err);
		}
	}
</script>

<div class="tools" bind:this={root}>
	<button class="btn more" aria-haspopup="menu" aria-expanded={open} onclick={() => (open = !open)} title={t('tools.more')}>
		<span aria-hidden="true">⋯</span><span class="visually-hidden">{t('tools.more')}</span>
	</button>
	{#if open}
		<div class="menu" role="menu">
			<a role="menuitem" href={`/debates/${debateId}/synthesis`}>
				<strong>{t('synthesis.title')}</strong><span>{t('synthesis.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/own-view`}>
				<strong>{t('own.title')}</strong><span>{t('own.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/support`}>
				<strong>{t('support.title')}</strong><span>{t('support.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/facts`}>
				<strong>{t('watch.title')}</strong><span>{t('watch.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/calculation`}>
				<strong>{t('calc.title')}</strong><span>{t('calc.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/predictions`}>
				<strong>{t('pred.title')}</strong><span>{t('pred.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/positions`}>
				<strong>{t('shown.title')}</strong><span>{t('shown.short')}</span>
			</a>
			<a role="menuitem" href={`/debates/${debateId}/settings`}>
				<strong>{t('rules.title')}</strong><span>{t('rules.short')}</span>
			</a>
			<p class="label">{t('tools.export')}</p>
			<button role="menuitem" onclick={() => save('aif')}>
				<strong>AIF</strong><span>{t('tools.aif')}</span>
			</button>
			<button role="menuitem" onclick={() => save('jsonld')}>
				<strong>JSON-LD</strong><span>{t('tools.jsonld')}</span>
			</button>
			{#if writer.handle}
				<p class="label">{t('tools.import')}</p>
				<button role="menuitem" onclick={() => { importing = true; open = false; result = null; error = ''; }}>
					<strong>ClaimReview</strong><span>{t('tools.claimReview')}</span>
				</button>
			{/if}
			{#if debate.can_set_aside}
				<p class="label">{t('mod.title')}</p>
				{#each debate.archived_at ? ['UNARCHIVE', 'DELETE'] as const : ['ARCHIVE', 'DELETE'] as const as a (a)}
					<button role="menuitem" onclick={() => { aside = a; open = false; }}>
						<strong>{t(`aside.${a}`)}</strong><span>{t(`aside.${a}.short`)}</span>
					</button>
				{/each}
			{/if}
		</div>
	{/if}
</div>

{#if aside}<DebateAside {debate} action={aside} onclose={() => (aside = null)} {onchange} />{/if}

{#if error && !importing}<p class="error small" role="alert">{error}</p>{/if}

{#if importing}
	<div class="scrim" role="presentation" onclick={() => (importing = false)}></div>
	<div class="dialog card" role="dialog" aria-modal="true" aria-labelledby="cr-h">
	<form class="stack" onsubmit={submit}>
		<h2 id="cr-h">{t('tools.importTitle')}</h2>
		<p class="small muted">{t('tools.importIntro')}</p>
		<textarea bind:value={doc} rows="10" required placeholder={'{ "@type": "ClaimReview", "claimReviewed": "…", "reviewRating": { "alternateName": "False" }, "url": "https://…" }'}></textarea>
		{#if error}<p class="error small" role="alert">{error}</p>{/if}
		{#if result}
			<p class="notice small" role="status">
				{result.created ? t('tools.importedNew') : t('tools.importedExisting')}
				— {t(`tools.role.${result.role}`)} ({quoted(result.rating)}).
				<a href={`/statements/${result.statement_id}`}>{t('tools.openClaim')}</a>
			</p>
		{/if}
		<div class="row end">
			<button type="button" onclick={() => (importing = false)}>{t('common.close')}</button>
			<button class="primary" type="submit">{t('tools.importBtn')}</button>
		</div>
	</form>
	</div>
{/if}

<style>
	.tools { position: relative; }
	.more { min-width: 2.6rem; font-size: 1.1rem; line-height: 1; }
	.menu {
		position: absolute; right: 0; top: calc(100% + 6px); z-index: 30; width: 18rem; padding: .4rem;
		background: var(--surface); border: 1px solid var(--rule); border-radius: 10px; box-shadow: 0 4px 24px rgb(0 0 0 / .12);
	}
	.label { margin: .4rem .5rem .2rem; font-size: .7rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--ink-3); }
	.menu button, .menu a { display: grid; gap: .1rem; width: 100%; text-align: left; border: none; background: none; padding: .45rem .55rem; border-radius: 7px; }
	.menu a { color: inherit; font-size: .9rem; text-decoration: none; }
	.menu button:hover, .menu a:hover { background: color-mix(in srgb, var(--accent) 8%, transparent); }
	.menu span { font-size: .8rem; color: var(--ink-3); }
	.scrim { position: fixed; inset: 0; background: rgb(0 0 0 / .3); z-index: 50; }
	.dialog { position: fixed; z-index: 51; left: 50%; top: 10vh; transform: translateX(-50%); width: min(40rem, calc(100vw - 32px)); }
	.dialog textarea { font-family: var(--mono); font-size: .8rem; }
	.end { justify-content: flex-end; }
</style>
