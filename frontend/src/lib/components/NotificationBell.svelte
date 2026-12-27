<script lang="ts">
	// Header bell: what concerns you (objections, answers, reviews, moderation) and the
	// proposals awaiting your review. Polled every 30 s and when the tab regains focus.
	import { api } from '$lib/api';
	import { session } from '$lib/session.svelte';
	import { i18n, t, ago } from '$lib/i18n.svelte';
	import type { Notification, NotificationList } from '$lib/types';
	import Skeleton from './Skeleton.svelte';

	let data = $state<NotificationList | null>(null);
	let open = $state(false);
	let root = $state<HTMLElement | null>(null);

	async function refresh() {
		if (!session.handle) return;
		try {
			data = await api.notifications();
		} catch {
			/* signed out or offline: keep the last state */
		}
	}
	$effect(() => {
		void session.handle;
		void i18n.locale; // excerpts of critical questions are localized
		refresh();
		const timer = setInterval(refresh, 30_000);
		const onFocus = () => refresh();
		window.addEventListener('focus', onFocus);
		return () => {
			clearInterval(timer);
			window.removeEventListener('focus', onFocus);
		};
	});
	$effect(() => {
		if (!open) return;
		const outside = (e: PointerEvent) => {
			if (root && !root.contains(e.target as Node)) open = false;
		};
		const esc = (e: KeyboardEvent) => e.key === 'Escape' && (open = false);
		document.addEventListener('pointerdown', outside, true);
		document.addEventListener('keydown', esc);
		return () => {
			document.removeEventListener('pointerdown', outside, true);
			document.removeEventListener('keydown', esc);
		};
	});

	const awaiting = $derived((data?.awaiting_review ?? []).reduce((n, d) => n + d.count, 0));
	const badge = $derived((data?.unread ?? 0) + (awaiting ? 1 : 0) > 0 ? (data?.unread ?? 0) || '•' : '');

	function href(n: Notification): string {
		switch (n.type) {
			case 'MODERATION':
				return `/moderation/actions/${n.subject_id}`;
			case 'BREAKDOWN_READY':
			case 'REPLY':
				return `/debates/${n.debate_id}?tab=discussion#c-${n.subject_id}`;
			case 'QUESTION_ANSWERED':
			case 'ANSWER_ASSESSED':
			case 'RESEARCH_ENDED':
				return `/debates/${n.debate_id}?tab=questions`;
			case 'FACT_CHANGED':
			case 'FACT_DUE':
				return `/debates/${n.debate_id}/facts`;
			case 'PREDICTION_DUE':
				return `/debates/${n.debate_id}/predictions`;
			case 'DEBATE_CONCLUDED':
				return `/debates/${n.debate_id}/synthesis`;
			case 'PROPOSAL_REJECTED': // where its author can answer
				if (n.subject_type !== 'statement') return `/debates/${n.debate_id}?tab=arguments&aside=${n.subject_id}`;
				// falls through: two claims were found different
			case 'CLAIM_REPEATS':
				return `/debates/${n.debate_id}?tab=arguments&point=${n.statement_id}`;
			default:
				return n.statement_id ? `/statements/${n.statement_id}` : `/debates/${n.debate_id}`;
		}
	}
	async function follow(n: Notification) {
		open = false;
		if (!n.read) {
			n.read = true;
			if (data) data.unread = Math.max(0, data.unread - 1);
			api.markNotificationsRead([n.id]).catch(() => {});
		}
	}
	async function markAll() {
		await api.markNotificationsRead();
		refresh();
	}
</script>

{#if session.handle}
	<div class="bell" bind:this={root}>
		<button class="icon" data-no-busy aria-expanded={open} aria-label={t('notif.bell', { n: data?.unread ?? 0 })}
			onclick={() => { open = !open; if (open) refresh(); }}>
			<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M6 16V11a6 6 0 1 1 12 0v5l1.5 2h-15L6 16zM10 20a2 2 0 0 0 4 0" /></svg>
			{#if badge}<span class="badge-dot">{badge}</span>{/if}
		</button>
		{#if open}
			<div class="panel" role="dialog" aria-label={t('notif.title')}>
				<div class="head">
					<strong>{t('notif.title')}</strong>
					{#if data?.unread}<button class="linkish" onclick={markAll}>{t('notif.markAll')}</button>{/if}
				</div>
				{#if !data}
					<div class="sk-pad"><Skeleton variant="posts" count={3} /></div>
				{/if}
				{#if data?.awaiting_review.length}
					<div class="awaiting">
						<p class="label">{t('notif.awaiting')}</p>
						{#each data.awaiting_review as d (d.debate_id)}
							<a href={`/debates/${d.debate_id}?tab=review`} onclick={() => (open = false)}>
								<span class="title">{d.title}</span> <span class="count">{t('notif.awaitingN', { n: d.count })}</span>
							</a>
						{/each}
					</div>
				{/if}
				<ul hidden={!data}>
					{#each data?.items ?? [] as n (n.id)}
						<li class:unread={!n.read}>
							<a href={href(n)} onclick={() => follow(n)}>
								<span class={`kind k-${n.type}`} aria-hidden="true"></span>
								<span class="body">
									<span class="what">{t(`notif.${n.type}`, { actor: n.actor_handle ?? t('notif.someone') })}</span>
									{#if n.text}<span class="excerpt">{t('notif.quote', { x: n.text })}</span>{/if}
									{#if n.reason}<span class="excerpt">{t('notif.reason', { x: n.reason })}</span>{/if}
									<span class="when">{ago(n.created_at)}</span>
								</span>
							</a>
						</li>
					{:else}
						<li class="none">{t('notif.none')}</li>
					{/each}
				</ul>
			</div>
		{/if}
	</div>
{/if}

<style>
	.bell { position: relative; }
	.icon { position: relative; width: 36px; height: 36px; padding: 0; display: grid; place-items: center; border: none; background: transparent; border-radius: 8px; color: var(--ink-2); }
	.icon:hover { background: color-mix(in srgb, var(--accent) 10%, transparent); color: var(--accent); }
	svg { width: 20px; height: 20px; fill: none; stroke: currentColor; stroke-width: 1.8; stroke-linecap: round; stroke-linejoin: round; }
	.badge-dot { position: absolute; top: 3px; right: 2px; min-width: 17px; height: 17px; padding: 0 4px; border-radius: 999px; background: var(--attack); color: #fff; font-size: .68rem; font-weight: 700; line-height: 17px; text-align: center; }
	.panel {
		position: absolute; right: 0; top: calc(100% + 6px); z-index: 40; width: min(24rem, calc(100vw - 24px)); max-height: 70vh; overflow-y: auto;
		background: var(--surface); border: 1px solid var(--rule); border-radius: 12px; box-shadow: 0 4px 24px rgb(0 0 0 / .14);
	}
	.head { display: flex; justify-content: space-between; align-items: center; padding: .7rem .9rem; border-bottom: 1px solid var(--rule); }
	.linkish { border: none; background: none; padding: 0; color: var(--accent); font-size: .82rem; cursor: pointer; }
	.awaiting { padding: .6rem .9rem; border-bottom: 1px solid var(--rule); background: color-mix(in srgb, var(--warn) 7%, transparent); }
	.label { margin: 0 0 .3rem; font-size: .72rem; font-weight: 700; letter-spacing: .06em; text-transform: uppercase; color: var(--warn); }
	.awaiting a { display: flex; justify-content: space-between; gap: .5rem; font-size: .88rem; text-decoration: none; color: var(--ink); padding: .15rem 0; }
	.awaiting .count { color: var(--warn); white-space: nowrap; font-size: .8rem; }
	ul { list-style: none; margin: 0; padding: 0; }
	li a { display: flex; gap: .6rem; padding: .65rem .9rem; text-decoration: none; color: var(--ink); border-bottom: 1px solid var(--rule); }
	li a:hover { background: color-mix(in srgb, var(--accent) 6%, transparent); }
	li.unread a { background: color-mix(in srgb, var(--accent) 5%, transparent); }
	li.unread .what { font-weight: 600; }
	.kind { flex: none; width: 8px; height: 8px; margin-top: .45rem; border-radius: 50%; background: var(--accent); }
	.kind.k-OBJECTION, .kind.k-PROPOSAL_REJECTED, .kind.k-MODERATION { background: var(--attack); }
	.kind.k-YOUR_TURN, .kind.k-FACT_CHANGED, .kind.k-FACT_DUE, .kind.k-PREDICTION_DUE, .kind.k-CLAIM_REPEATS, .kind.k-QUESTION_ANSWERED, .kind.k-ANSWER_ASSESSED { background: var(--warn); }
	.kind.k-PROPOSAL_VALIDATED { background: var(--ok); }
	.body { display: grid; gap: .1rem; font-size: .88rem; min-width: 0; }
	.excerpt { color: var(--ink-2); overflow: hidden; text-overflow: ellipsis; display: -webkit-box; -webkit-line-clamp: 2; line-clamp: 2; -webkit-box-orient: vertical; }
	.when { font-size: .75rem; color: var(--ink-3); }
	.sk-pad { padding: 0 .9rem; }
	.none { padding: 1rem .9rem; color: var(--ink-3); font-size: .9rem; }
</style>
