<script lang="ts">
	// The posts of a debate, the replies under the post they answer. A post is answered as a
	// whole or claim by claim, and its author checks there what was read in it.
	import { tick, untrack } from 'svelte';
	import { ago, t, tOr } from '$lib/i18n.svelte';
	import { hue } from '$lib/avatar';
	import { session } from '$lib/session.svelte';
	import type { ClaimRef, Feed, FeedItem } from '$lib/types';
	import BreakdownReview from './BreakdownReview.svelte';
	import ContributionEditor from './ContributionEditor.svelte';
	import ReportButton from './ReportButton.svelte';

	let { debateId, feed, answers, writing = $bindable(false), onchange, onolder }: {
		debateId: string; feed: Feed;
		/** The answers to the question of the debate: a post may be about one of them. */
		answers: ClaimRef[];
		/** Writing a post that answers nobody. */
		writing?: boolean;
		/** Reloads the debate. */
		onchange: () => Promise<unknown>;
		onolder: () => unknown;
	} = $props();

	let replying = $state<{ post: string; claim?: ClaimRef } | null>(null);
	let reviewing = $state<{ post: string; job?: string } | null>(null);
	let added = $state<{ post: string; point?: string } | null>(null);
	let flashed = $state('');

	const items = $derived(new Map(feed.items.map((i) => [i.contribution.id, i])));
	const parent = (i: FeedItem) => items.get(i.contribution.reply_to?.contribution_id ?? '');
	// What arrives while one reads does not move the discussions that were there.
	const opened = untrack(() => feed.items[0]?.contribution.created_at ?? '');
	const threads = $derived.by(() => {
		const under = new Map<FeedItem, FeedItem[]>();
		for (const i of feed.items) { // the latest first
			let root = i;
			for (let up = parent(i); up; up = parent(up)) root = up;
			const replies = under.get(root) ?? [];
			if (i !== root) replies.unshift(i);
			under.set(root, replies);
		}
		const last = (root: FeedItem) =>
			[root, ...under.get(root)!].map((i) => i.contribution.created_at).filter((at) => at <= opened || at === root.contribution.created_at).reduce((a, b) => (a > b ? a : b));
		return [...under].map(([root, replies]) => ({ root, replies, last: last(root) })).sort((a, b) => (a.last < b.last ? 1 : -1));
	});

	const mine = (i: FeedItem) => !!session.handle && i.contribution.author_handle === session.handle;

	async function show(id: string) {
		flashed = '';
		await tick();
		flashed = id;
		requestAnimationFrame(() => document.getElementById(`c-${id}`)?.scrollIntoView({ block: 'center', behavior: matchMedia('(prefers-reduced-motion: reduce)').matches ? 'auto' : 'smooth' }));
	}
	// #c-<id>: a link to one post; its author finds what awaits them there open.
	$effect(() => {
		const id = location.hash.match(/^#c-([0-9a-f-]{36})$/)?.[1];
		const item = id && items.get(id);
		if (!item || untrack(() => flashed)) return;
		if (mine(item) && item.pending) check(id);
		show(id);
	});

	function write(to: { post: string; claim?: ClaimRef } | null) {
		writing = !to;
		replying = to;
		reviewing = added = null;
	}
	function check(post: string, job?: string) {
		writing = false;
		replying = added = null;
		reviewing = { post, job };
	}
	async function posted(id: string, job?: string) {
		write(null);
		writing = false;
		if (job) check(id, job);
		await onchange();
		show(id);
	}
	async function published(post: string, point?: string) {
		reviewing = null;
		added = { post, point };
		await onchange();
	}

	/** Claims the post may be about. */
	function choices(i: FeedItem): ClaimRef[] {
		const to = i.contribution.reply_to;
		const all = [...(to?.claim ? [to.claim] : []), ...(parent(i)?.claims ?? []), ...answers];
		return all.filter((c, n) => all.findIndex((x) => x.id === c.id) === n);
	}
	const short = (s: string, n = 140) => (s.length > n ? s.slice(0, n - 1).trimEnd() + '…' : s);
</script>

{#snippet replyIcon()}<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M9 14 4 9l5-5M4 9h10a6 6 0 0 1 6 6v5" /></svg>{/snippet}

{#snippet post(item: FeedItem, root: FeedItem)}
	{@const c = item.contribution}
	{@const to = c.reply_to}
	<article class="post" id={`c-${c.id}`} class:flash={flashed === c.id}>
		<div class="avatar" aria-hidden="true" style:--hue={hue(c.author_handle ?? '?')}>{(c.author_handle ?? '?').slice(0, 1).toUpperCase()}</div>
		<div class="post-body">
			<p class="meta">{#if c.author_handle}<a class="author" href={`/users/${c.author_handle}`}><strong>{c.author_handle}</strong></a>{:else}<strong>{t('debate.participant')}</strong>{/if} <span class="muted">· {ago(c.created_at)}</span></p>
			{#if to?.claim}
				<a class="to" href={`/debates/${debateId}?tab=arguments&point=${to.claim.id}`}>{@render replyIcon()}<span>{t('reply.toClaim')} <q>{short(to.claim.text)}</q></span></a>
			{:else if to?.contribution_id && to.contribution_id !== root.contribution.id}
				<a class="to" href={`#c-${to.contribution_id}`} onclick={() => show(to.contribution_id!)}>{@render replyIcon()}<span>{t('reply.toPost', { who: to.author_handle ?? '' })} <q>{short(to.text ?? '')}</q></span></a>
			{/if}
			{#each item.answers ?? [] as a (a.question_id)}
				<a class="to" href={`/debates/${debateId}/graph?select=${a.question_id}`}>{@render replyIcon()}<span>{t('debate.answersQ', { q: a.prompt, c: short(a.conclusion, 90) })}</span></a>
			{/each}
			<p class="text">{c.text}</p>
			{#if item.claims?.length}
				<details>
					<summary>{t('debate.claims', { n: item.claims.length })}</summary>
					<ul>
						{#each item.claims as x (x.id)}
							<li>
								<a href={`/debates/${debateId}?tab=arguments&point=${x.id}`}>{x.text}</a>
								{#if session.handle}<button class="reply" aria-label={t('reply.toThis', { x: x.text })} onclick={() => write({ post: c.id, claim: x })}>{t('reply.button')}</button>{/if}
							</li>
						{/each}
					</ul>
				</details>
			{/if}
			<p class="meta">
				{#if session.handle && !c.redacted}<button class="reply" onclick={() => write({ post: c.id })}>{@render replyIcon()}{t('reply.button')}</button>{/if}
				{#if mine(item) && item.pending && reviewing?.post !== c.id}
					<button class="reply" onclick={() => check(c.id)}>{t('debate.checkBreakdown', { n: item.pending })}</button>
				{/if}
				{#each item.signals as s}<span class="chip">{tOr(`signal.${s}`, s.toLowerCase())}</span>{/each}
				{#if !mine(item)}<ReportButton targetType="contribution" targetId={c.id} />{/if}
			</p>
			{#if added?.post === c.id}
				<p class="added" role="status">
					{t(added.point ? 'bd.published' : 'bd.nonePublished')}
					{#if added.point}<a href={`/debates/${debateId}?tab=arguments&point=${added.point}`}>{t('bd.seeThere')}</a>{/if}
				</p>
			{/if}
		</div>
	</article>
	{#if reviewing?.post === c.id}
		{#key c.id}
			<BreakdownReview contributionId={c.id} jobId={reviewing.job} choices={choices(item)}
				onpublished={(point) => published(c.id, point)} onclose={() => { reviewing = null; onchange(); }} />
		{/key}
	{/if}
	{#if replying?.post === c.id}
		{#key replying}
			<ContributionEditor {debateId} onposted={posted} onclose={() => (replying = null)}
				to={replying.claim ? { contribution_id: c.id, statement_id: replying.claim.id, text: replying.claim.text }
					: { contribution_id: c.id, author: c.author_handle, text: c.text }} />
		{/key}
	{/if}
{/snippet}

<div class="discussion">
	{#if writing}
		<ContributionEditor {debateId} onposted={posted} onclose={() => (writing = false)} />
	{:else if session.handle}
		<button class="composer-prompt" onclick={() => write(null)}>{t('debate.sharePrompt')}</button>
	{/if}

	{#each threads as { root, replies } (root.contribution.id)}
		<div class="thread">
			{@render post(root, root)}
			{#if replies.length}
				<div class="replies" role="group" aria-label={t('reply.replies', { n: replies.length })}>
					{#each replies as r (r.contribution.id)}{@render post(r, root)}{/each}
				</div>
			{/if}
		</div>
	{:else}
		<p class="muted empty">{t('debate.noContribution')}</p>
	{/each}
	{#if feed.next_cursor}<button class="older" onclick={onolder}>{t('debate.older')}</button>{/if}
</div>

<style>
	.discussion { max-width: 48rem; display: grid; gap: 12px; }
	.discussion > *, .thread, .replies { min-width: 0; }
	.composer-prompt { text-align: left; min-height: 64px; padding: 0 22px; border: 2px solid var(--ink); border-radius: 14px; font-size: 1.06rem; color: var(--ink-3); cursor: text; }
	.older { justify-self: start; min-height: 44px; padding: 0 18px; font-size: 1rem; border-color: var(--field); background: transparent; }
	.thread, .replies { display: grid; gap: 6px; }
	.replies { margin-left: 30px; }

	.post { display: flex; gap: 16px; padding: 20px 22px; border-radius: 14px; background: var(--surface); scroll-margin: 120px 0; }
	.replies .post { gap: 14px; padding: 16px 20px; }
	.avatar {
		flex: none; width: 38px; height: 38px; border-radius: 50%; display: grid; place-items: center; font-weight: 700;
		background: hsl(var(--hue) 55% 88%); color: hsl(var(--hue) 50% 28%);
	}
	.replies .avatar { width: 30px; height: 30px; font-size: .9rem; }
	:global(:root[data-theme='dark']) .avatar { background: hsl(var(--hue) 35% 28%); color: hsl(var(--hue) 60% 85%); }
	.post-body { flex: 1; min-width: 0; }
	svg { width: 1rem; height: 1rem; flex: none; fill: none; stroke: currentColor; stroke-width: 2; stroke-linecap: round; stroke-linejoin: round; }
	.to { display: flex; gap: .5rem; align-items: flex-start; margin: .5rem 0 0; padding: .5rem .8rem; border-radius: 10px;
		background: var(--paper); font-size: .95rem; line-height: 1.4; color: var(--ink-2); text-decoration: none; overflow-wrap: anywhere; }
	.to:hover span { text-decoration: underline; text-underline-offset: 3px; }
	.to svg { margin-top: .15rem; }
	.post.flash { animation: flash 2.4s ease; }
	@keyframes flash { 0%, 40% { background: color-mix(in srgb, var(--accent) 18%, var(--surface)); } }
	.meta { margin: 0; font-size: .92rem; display: flex; gap: .2rem .9rem; flex-wrap: wrap; align-items: center; }
	.author { color: inherit; text-decoration: none; }
	.author:hover { text-decoration: underline; }
	.text { font-size: 1.12rem; line-height: 1.55; white-space: pre-wrap; margin: .35rem 0 .5rem; overflow-wrap: anywhere; }
	.replies .text { font-size: 1.06rem; }
	.chip { padding: .05rem .6rem; border-radius: 999px; background: var(--paper); color: var(--ink-2); }
	.reply { display: inline-flex; align-items: center; gap: .4rem; min-height: 32px; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; font-weight: 600; }
	.reply:hover { text-decoration: underline; text-underline-offset: 3px; }

	details { margin: 0 0 .4rem; }
	summary { width: fit-content; min-height: 28px; color: var(--ink-3); cursor: pointer; }
	ul { list-style: none; margin: 4px 0 8px; padding: 0; }
	li { display: flex; gap: 4px 20px; justify-content: space-between; align-items: baseline; padding: 6px 0; border-top: 1px solid var(--rule); line-height: 1.4; overflow-wrap: anywhere; }
	li a { min-width: 0; color: var(--ink); text-decoration: none; }
	li a:hover { text-decoration: underline; text-underline-offset: 3px; }
	li .reply { flex: none; }
	.added { margin: .6rem 0 0; padding: .6rem .9rem; border-radius: 10px; background: color-mix(in srgb, var(--ok) 12%, transparent); }
	.empty { padding: 2rem 0; }
	@media (max-width: 560px) {
		.post { gap: 12px; padding: 16px; }
		.replies { margin-left: 14px; }
		.replies .post { padding: 14px; }
	}
</style>
