<script lang="ts">
	// What an objection does, in a word, and what comes of its target.
	import { t } from '$lib/i18n.svelte';
	import type { ObjectionType } from '$lib/types';

	/** `effect`: said after the word. `reply`: it aims at another objection. */
	let { type, effect = false, reply = false }: { type: ObjectionType; effect?: boolean; reply?: boolean } = $props();
	const comes = $derived(t(`otype.effect.${reply && type === 'LIMIT' ? 'REPLY' : type}`));
</script>

<span class="tag {type}" title={effect ? undefined : comes}>{t(`otype.${type}`)}</span>{#if effect}{' '}<span class="comes">{comes}</span>{/if}

<style>
	.tag { display: inline-block; padding: 0 8px; border: 1px solid currentColor; border-radius: 999px; font-size: .85rem; font-weight: 600; line-height: 1.5; white-space: nowrap; }
	.DOUBT { border-style: dashed; }
	.LIMIT { border-color: var(--field); }
	.comes { font-size: .95rem; }
</style>
