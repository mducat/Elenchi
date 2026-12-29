<script lang="ts">
	// The posts of a debate, the replies under the post they answer. A post is answered as a
	// whole or claim by claim. Its author checks there what was read in it, edits it, and withdraws it.
	import { onMount, tick, untrack } from 'svelte';
	import { api, errorMessage } from '$lib/api';
	import { ago, t, tOr } from '$lib/i18n.svelte';
	import { hue } from '$lib/avatar';
	import { session } from '$lib/session.svelte';
	import { sideText } from '$lib/sides';
	import { onScreen, writer } from '$lib/writing.svelte';
	import type { ClaimRef, ContributionVersion, Feed, FeedItem } from '$lib/types';
	import BreakdownReview from './BreakdownReview.svelte';
	import ContributionEditor from './ContributionEditor.svelte';
	import MySide from './MySide.svelte';
	import ReportButton from './ReportButton.svelte';
	import WithdrawPanel from './WithdrawPanel.svelte';

	let { debateId, feed, answers, group, writing = $bindable(false), onchange, onolder }: {
		debateId: string; feed: Feed;
		/** The answers to the question of the debate: a post may be about one of them. */
		answers: ClaimRef[];
		/** The group that a private debate belongs to. */
		group?: string;
		/** Writing a post that answers nobody. */
		writing?: boolean;
		/** Reloads the debate. */
		onchange: () => Promise<unknown>;
		onolder: () => unknown;
	} = $props();

	/** Under a post: an answer to it or to one of its claims, the check of what was read (by `job`, while it runs), its new text, or its withdrawal. */
	type Task = { post: string; do: 'reply' | 'check' | 'edit' | 'withdraw'; claim?: ClaimRef; job?: string };
	let task = $state<Task | null>(null);
	let told = $state<{ post: string; text: string; point?: string; failed?: boolean } | null>(null);
	let past = $state<{ post: string; versions: ContributionVersion[] } | null>(null); // what a post said before
	let flashed = $state('');

	// Nobody starts a post in a concluded debate. One that was being written then stays, to be kept.
	onMount(() => {
		if (onScreen.closed || onScreen.defining) writing = false;
	});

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
		if (writer.handle && mine(item) && item.pending) start({ post: id, do: 'check' });
		show(id);
	});

	/** Nothing: a post that answers nobody. */
	function start(what: Task | null) {
		if (what && what.post === task?.post && what.do === task.do && what.claim?.id === task.claim?.id) return; // it may be half written
		writing = !what;
		task = what;
		told = null;
	}
	async function posted(post: string, job?: string) {
		const edited = task?.do === 'edit';
		await onchange();
		writing = false;
		task = job ? { post, do: 'check', job } : null;
		told = edited && !job ? { post, text: t('post.saved') } : null;
		past = null;
		show(post);
	}
	async function checked(post: string, text: string, point?: string) {
		task = null;
		told = { post, text, point };
		await onchange();
	}
	async function withdraw(post: string) {
		await api.withdraw('contributions', post);
		await onchange();
		task = past = null;
		told = { post, text: t('withdraw.done') };
	}
	async function putBack(post: string) {
		task = told = past = null;
		try {
			await api.putBack('contributions', post);
			await onchange();
		} catch (e) {
			told = { post, text: errorMessage(e), failed: true };
		}
	}
	async function readPast({ contribution: { id: post, withdrawn_at } }: FeedItem) {
		if (past?.post === post) return (past = null);
		try {
			const all = await api.contributionVersions(post);
			past = { post, versions: (withdrawn_at ? all : all.slice(0, -1)).reverse() };
		} catch (e) {
			told = { post, text: errorMessage(e), failed: true };
		}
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
			<p class="meta">{#if c.author_handle}<a class="author" href={`/users/${c.author_handle}`}><strong>{c.author_handle}</strong></a>{:else}<strong>{t('debate.participant')}</strong>{/if} <span class="muted">· {ago(c.created_at)}</span>
				{#if (c.edited_at || c.withdrawn_at) && !c.redacted}
					<button class="when" aria-expanded={past?.post === c.id} title={t('post.history')} onclick={() => readPast(item)}>{t(c.withdrawn_at ? 'post.withdrawn' : 'post.edited', { when: ago(c.withdrawn_at ?? c.edited_at!) })}</button>
				{/if}
			</p>
			{#if c.author_side || c.author_side_then}
				<p class="camp">
					<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M5 21V4M5 4h13l-3 4 3 4H5" /></svg>
					<span>
						{#if c.author_side}<span class="visually-hidden">{t('side.shown')}</span> {sideText(c.author_side)}{/if}
						{#if c.author_side_then}<span class="then">{t('side.then', { x: sideText(c.author_side_then) })}</span>{/if}
					</span>
				</p>
			{/if}
			{#if to?.claim}
				<a class="to" href={`/debates/${debateId}?tab=arguments&point=${to.claim.id}`}>{@render replyIcon()}<span>{t('reply.toClaim')} <q>{short(to.claim.text)}</q></span></a>
			{:else if to?.contribution_id && to.contribution_id !== root.contribution.id}
				<a class="to" href={`#c-${to.contribution_id}`} onclick={() => show(to.contribution_id!)}>{@render replyIcon()}<span>{t('reply.toPost', { who: to.author_handle ?? '' })} <q>{short(to.text ?? '')}</q></span></a>
			{/if}
			{#each item.answers ?? [] as a (a.question_id)}
				<a class="to" href={`/debates/${debateId}/graph?select=${a.question_id}`}>{@render replyIcon()}<span>{t('debate.answersQ', { q: a.prompt, c: short(a.conclusion, 90) })}</span></a>
			{/each}
			<p class="text" class:muted={c.withdrawn_at || c.redacted}>{c.text}</p>
			{#if past?.post === c.id}
				<ol class="past" aria-label={t('post.history')}>
					{#each past.versions as v (v.since)}<li><span class="muted">{ago(v.since)}</span><p>{v.text}</p></li>{/each}
				</ol>
			{/if}
			{#if item.claims?.length}
				<details>
					<summary>{t('debate.claims', { n: item.claims.length })}</summary>
					<ul>
						{#each item.claims as x (x.id)}
							<li>
								<a href={`/debates/${debateId}?tab=arguments&point=${x.id}`}>{x.text}</a>
								{#if writer.arguing}<button class="reply" aria-label={t('reply.toThis', { x: x.text })} onclick={() => start({ post: c.id, do: 'reply', claim: x })}>{t('reply.button')}</button>{/if}
							</li>
						{/each}
					</ul>
				</details>
			{/if}
			<p class="meta">
				{#if writer.arguing && !c.redacted && !c.withdrawn_at}<button class="reply" onclick={() => start({ post: c.id, do: 'reply' })}>{@render replyIcon()}{t('reply.button')}</button>{/if}
				{#if writer.handle && mine(item) && item.pending && (task?.post !== c.id || task.do !== 'check')}
					<button class="reply" onclick={() => start({ post: c.id, do: 'check' })}>{t('debate.checkBreakdown', { n: item.pending })}</button>
				{/if}
				{#each item.signals as s}<span class="chip">{tOr(`signal.${s}`, s.toLowerCase())}</span>{/each}
				{#if !mine(item)}<ReportButton targetType="contribution" targetId={c.id} />
				{:else if writer.handle && c.withdrawn_at}<button class="reply" onclick={() => putBack(c.id)}>{t('withdraw.undo')}</button>
				{:else if writer.arguing}
					<button class="reply" onclick={() => start({ post: c.id, do: 'edit' })}>{t('post.edit')}</button>
					<button class="reply" onclick={() => start({ post: c.id, do: 'withdraw' })}>{t('withdraw.button')}</button>
				{/if}
			</p>
			{#if told?.post === c.id}
				<p class="told" class:error={told.failed} role={told.failed ? 'alert' : 'status'}>
					{told.text}
					{#if told.point}<a href={`/debates/${debateId}?tab=arguments&point=${told.point}`}>{t('bd.seeThere')}</a>{/if}
				</p>
			{/if}
		</div>
	</article>
	{#if task?.post === c.id}
		{#key task}
			{#if task.do === 'check'}
				<BreakdownReview contributionId={c.id} edited={!!c.edited_at} jobId={task.job} choices={choices(item)}
					onpublished={(done, point) => checked(c.id, t(done), point)} onclose={() => { task = null; onchange(); }} />
			{:else if task.do === 'withdraw'}
				<WithdrawPanel choices={[{ label: t('post.withdraw'), effect: t('post.withdrawEffect'), act: () => withdraw(c.id) }]}
					back={t('post.withdrawBack')} onclose={() => (task = null)} />
			{:else}
				<ContributionEditor {debateId} edited={task.do === 'edit' ? c : undefined} onposted={posted} onclose={() => (task = null)}
					to={task.do === 'edit' ? undefined : task.claim ? { contribution_id: c.id, statement_id: task.claim.id, text: task.claim.text }
						: { contribution_id: c.id, author: c.author_handle, text: c.text }} />
			{/if}
		{/key}
	{/if}
{/snippet}

<div class="discussion">
	{#if session.handle}<MySide {debateId} {answers} {feed} {group} {onchange} />{/if}
	{#if writing}
		<ContributionEditor {debateId} onposted={posted} onclose={() => (writing = false)} />
	{:else if writer.handle}
		<button class="composer-prompt" onclick={() => start(null)}>{t('debate.sharePrompt')}</button>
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
	.camp { display: flex; gap: .4rem; margin: .15rem 0 0; font-size: .95rem; font-weight: 600; line-height: 1.4; color: var(--ink-2); overflow-wrap: anywhere; }
	.camp svg { margin-top: .15rem; }
	.then { display: block; font-weight: 400; color: var(--ink-3); }
	.author { color: inherit; text-decoration: none; }
	.author:hover { text-decoration: underline; }
	.text { font-size: 1.12rem; line-height: 1.55; white-space: pre-wrap; margin: .35rem 0 .5rem; overflow-wrap: anywhere; }
	.replies .text { font-size: 1.06rem; }
	.chip { padding: .05rem .6rem; border-radius: 999px; background: var(--paper); color: var(--ink-2); }
	.reply { display: inline-flex; align-items: center; gap: .4rem; min-height: 32px; padding: 0; border: none; background: none; color: var(--accent); font-size: 1rem; font-weight: 600; }
	.reply:hover { text-decoration: underline; text-underline-offset: 3px; }
	.when { min-height: 24px; padding: 0; border: none; background: none; color: var(--ink-3); font-size: inherit; text-decoration: underline dotted; text-underline-offset: 3px; }
	.past { list-style: none; margin: 0 0 .6rem; padding: 0 0 0 14px; border-left: 3px solid var(--rule); font-size: 1rem; }
	.past li { display: block; }
	.past li:first-child { padding-top: 0; border-top: none; }
	.past p { margin: 0; white-space: pre-wrap; }

	details { margin: 0 0 .4rem; }
	summary { width: fit-content; min-height: 28px; color: var(--ink-3); cursor: pointer; }
	ul { list-style: none; margin: 4px 0 8px; padding: 0; }
	li { display: flex; gap: 4px 20px; justify-content: space-between; align-items: baseline; padding: 6px 0; border-top: 1px solid var(--rule); line-height: 1.4; overflow-wrap: anywhere; }
	li a { min-width: 0; color: var(--ink); text-decoration: none; }
	li a:hover { text-decoration: underline; text-underline-offset: 3px; }
	li .reply { flex: none; }
	.told { margin: .6rem 0 0; }
	.told:not(.error) { padding: .6rem .9rem; border-radius: 10px; background: color-mix(in srgb, var(--ok) 12%, transparent); }
	.empty { padding: 2rem 0; }
	@media (max-width: 560px) {
		.post { gap: 12px; padding: 16px; }
		.replies { margin-left: 14px; }
		.replies .post { padding: 14px; }
	}
</style>
