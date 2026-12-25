<script lang="ts" generics="T extends string | number">
	// One rule, and the ways it can go.
	let { legend, hint = '', options, value = $bindable() }: {
		legend: string; hint?: string; options: { value: T; label: string }[]; value: T;
	} = $props();
	const id = $props.id();
</script>

<fieldset aria-describedby={hint ? `${id}-hint` : undefined}>
	<legend>{legend}</legend>
	{#if hint}<p id={`${id}-hint`}>{hint}</p>{/if}
	{#each options as o (o.value)}
		<label><input type="radio" name={id} value={o.value} bind:group={value} /><span>{o.label}</span></label>
	{/each}
</fieldset>
