<script lang="ts">
	// Placeholder shaped like the content being loaded. Announced once as "Loading…" to
	// screen readers; the shapes themselves are hidden from them.
	import { t } from '$lib/i18n.svelte';

	let {
		variant = 'lines',
		count = 3,
		height = '12rem'
	}: {
		/** lines: a paragraph · cards: boxed items · posts: discussion messages · header: a page title · block: one area */
		variant?: 'lines' | 'cards' | 'posts' | 'header' | 'block';
		count?: number;
		height?: string;
	} = $props();

	// Varied, stable widths so it reads as text, not as a barcode.
	const widths = ['92%', '78%', '85%', '64%', '88%', '70%'];
	const w = (i: number) => widths[i % widths.length];
</script>

<div class={`skeleton ${variant}`} role="status" aria-live="polite" aria-busy="true">
	<span class="visually-hidden">{t('common.loading')}</span>
	<div aria-hidden="true">
		{#if variant === 'lines'}
			{#each Array(count) as _, i}<span class="sk line" style:width={i === count - 1 ? '55%' : w(i)}></span>{/each}
		{:else if variant === 'header'}
			<span class="sk eyebrow"></span>
			<span class="sk title"></span>
			<span class="sk title short"></span>
			<span class="sk meta"></span>
		{:else if variant === 'cards'}
			{#each Array(count) as _, i}
				<div class="card-sk">
					<span class="sk eyebrow"></span>
					<span class="sk line big" style:width={w(i + 1)}></span>
					<span class="sk line" style:width={w(i + 3)}></span>
				</div>
			{/each}
		{:else if variant === 'posts'}
			{#each Array(count) as _, i}
				<div class="post-sk">
					<span class="sk avatar"></span>
					<div class="post-lines">
						<span class="sk line small" style:width="8rem"></span>
						<span class="sk line" style:width={w(i)}></span>
						<span class="sk line" style:width={w(i + 2)}></span>
					</div>
				</div>
			{/each}
		{:else}
			<span class="sk block" style:height></span>
		{/if}
	</div>
</div>

<style>
	.skeleton > div { display: grid; gap: .6rem; }
	.line { height: .85rem; }
	.line.big { height: 1.15rem; }
	.line.small { height: .7rem; }
	.eyebrow { height: .65rem; width: 9rem; }
	.title { height: 2rem; width: 70%; }
	.title.short { width: 40%; }
	.meta { height: .9rem; width: 18rem; max-width: 80%; margin-top: .3rem; }
	.header > div { gap: .55rem; margin: .9rem 0 1.5rem; }
	.card-sk { display: grid; gap: .55rem; padding: 1rem 1.2rem; border: 1px solid var(--rule); border-radius: 10px; background: var(--surface); }
	.cards > div { gap: .9rem; }
	.post-sk { display: flex; gap: .8rem; padding: .9rem 0; border-bottom: 1px solid var(--rule); }
	.avatar { flex: none; width: 34px; height: 34px; border-radius: 50%; }
	.post-lines { flex: 1; display: grid; gap: .45rem; }
	.block { width: 100%; border-radius: 10px; }
</style>
