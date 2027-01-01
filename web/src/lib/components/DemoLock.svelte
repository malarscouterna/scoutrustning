<script lang="ts">
	import type { Snippet } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	// Shows settings as read-only in demo mode, where everyone shares the same
	// group. The API refuses the same changes.
	let { demo, children }: { demo?: boolean; children: Snippet } = $props();
</script>

{#if demo}
	<p class="text-sm text-amber-700 mb-3">{m.error_not_allowed_in_demo()}</p>
{/if}
<fieldset disabled={demo} class="border-0 p-0 m-0 min-w-0" class:opacity-50={demo}>
	{@render children()}
</fieldset>
