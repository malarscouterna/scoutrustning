<script lang="ts">
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		value: number;
		onChange: (value: number) => void;
	}

	let { value, onChange }: Props = $props();
</script>

<div class="flex items-center gap-1">
	<button
		type="button"
		onclick={() => onChange(Math.max(1, value - 1))}
		class="w-7 h-7 border rounded text-sm flex items-center justify-center"
		aria-label={m.add_item_decrease_aria()}
	>−</button>
	<span class="w-8 text-center text-sm">{value}</span>
	<button
		type="button"
		onclick={() => onChange(value + 1)}
		class="w-7 h-7 border rounded text-sm flex items-center justify-center"
		aria-label={m.add_item_increase_aria()}
	>+</button>
</div>
