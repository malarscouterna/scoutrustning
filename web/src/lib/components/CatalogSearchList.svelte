<script lang="ts" generics="T extends { commercial_name: string; category_name: string }">
	import type { Snippet } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		groups: T[];
		categories: { name: string }[];
		loading: boolean;
		error: string;
		placeholder: string;
		emptyHint: string;
		noResults: string;
		row: Snippet<[T]>;
	}

	let { groups, categories, loading, error, placeholder, emptyHint, noResults, row }: Props = $props();

	let searchQuery = $state('');
	let selectedCategoryName = $state<string | null>(null);

	let results = $derived.by(() => {
		const query = searchQuery.trim().toLowerCase();
		return groups.filter((g) => {
			const matchesSearch = !query || g.commercial_name.toLowerCase().includes(query);
			const matchesCategory = !selectedCategoryName || g.category_name === selectedCategoryName;
			return matchesSearch && matchesCategory;
		});
	});

	let showResults = $derived(searchQuery.trim().length > 0 || selectedCategoryName !== null);
</script>

<div class="px-4 pt-3 pb-2">
	<!-- svelte-ignore a11y_autofocus -->
	<input
		type="search"
		{placeholder}
		bind:value={searchQuery}
		class="w-full border rounded px-3 py-2 text-sm"
		autofocus
	/>
</div>

{#if categories.length > 0 && !searchQuery.trim()}
	<div class="px-4 pb-2 flex flex-wrap gap-1.5">
		{#each categories as cat}
			<button
				type="button"
				onclick={() => selectedCategoryName = selectedCategoryName === cat.name ? null : cat.name}
				class="text-xs px-3 py-1 rounded-full border transition-colors"
				class:bg-blue-700={selectedCategoryName === cat.name}
				class:text-white={selectedCategoryName === cat.name}
				class:border-blue-700={selectedCategoryName === cat.name}
			>{cat.name}</button>
		{/each}
	</div>
{/if}

{#if error}
	<div class="px-4 pb-2 text-red-600 text-sm">{error}</div>
{/if}

<div class="overflow-y-auto flex-1 px-4 pb-4 space-y-2">
	{#if loading}
		<p class="text-sm text-neutral-400 py-4 text-center">{m.btn_loading()}</p>
	{:else if !showResults}
		<p class="text-sm text-neutral-400 py-4 text-center">{emptyHint}</p>
	{:else if results.length === 0}
		<p class="text-sm text-neutral-400 py-4 text-center">{noResults}</p>
	{:else}
		{#each results as group}
			{@render row(group)}
		{/each}
	{/if}
</div>
