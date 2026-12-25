<script lang="ts">
	import { onMount, type Snippet } from 'svelte';
	import type { EquipmentPackage } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageCover from './PackageCover.svelte';

	interface Props {
		packages: EquipmentPackage[];
		/** Makes the cover and name of each package a button that selects it. */
		onSelect?: (pkg: EquipmentPackage) => void;
		/** Extra lines under the name (for example visibility). */
		extra?: Snippet<[EquipmentPackage]>;
		/** Actions shown under each package. */
		actions?: Snippet<[EquipmentPackage]>;
		/** Shown when there are no packages at all. */
		emptyText: string;
	}

	let { packages, onSelect, extra, actions, emptyText }: Props = $props();

	const VIEW_KEY = 'packages-view';
	const MAX_CARD_TAGS = 3;

	let query = $state('');
	let view = $state<'list' | 'grid'>('grid');
	// Lower-cased tags the result must all carry.
	let activeTags = $state<string[]>([]);

	onMount(() => {
		const stored = localStorage.getItem(VIEW_KEY);
		if (stored === 'list' || stored === 'grid') view = stored;
	});

	function setView(next: 'list' | 'grid') {
		view = next;
		localStorage.setItem(VIEW_KEY, next);
	}

	// One chip per tag, spelled as first seen (the server keeps one spelling per group).
	let tagOptions = $derived.by(() => {
		const seen = new Map<string, string>();
		for (const pkg of packages) {
			for (const tag of pkg.tags) {
				if (!seen.has(tag.toLowerCase())) seen.set(tag.toLowerCase(), tag);
			}
		}
		return [...seen.entries()]
			.map(([key, label]) => ({ key, label }))
			.sort((a, b) => a.label.localeCompare(b.label, 'sv'));
	});

	// Ignore selected tags that no longer exist, for example after a package was edited.
	let effectiveTags = $derived(activeTags.filter((t) => tagOptions.some((o) => o.key === t)));

	let results = $derived.by(() => {
		const q = query.trim().toLowerCase();
		return packages.filter((pkg) => {
			const tags = pkg.tags.map((t) => t.toLowerCase());
			if (!effectiveTags.every((t) => tags.includes(t))) return false;
			if (!q) return true;
			return (
				pkg.name.toLowerCase().includes(q) ||
				pkg.description.toLowerCase().includes(q) ||
				tags.some((t) => t.includes(q))
			);
		});
	});

	let filtering = $derived(query.trim() !== '' || effectiveTags.length > 0);

	function toggleTag(key: string) {
		activeTags = effectiveTags.includes(key)
			? effectiveTags.filter((t) => t !== key)
			: [...effectiveTags, key];
	}

	function clearFilters() {
		query = '';
		activeTags = [];
	}

	const chipBase = 'inline-flex items-center rounded-full border px-3 py-1 text-xs';
	const chipSelected = 'border-blue-300 bg-blue-50 text-blue-800';
	const chipIdle = 'border-neutral-300 text-neutral-600 hover:bg-neutral-50';
</script>

{#if packages.length === 0}
	<p class="text-sm text-neutral-500 py-2">{emptyText}</p>
{:else}
	<div class="space-y-3">
		<div class="flex items-center gap-2">
			<input
				type="search"
				bind:value={query}
				placeholder={m.package_search_placeholder()}
				aria-label={m.package_search_placeholder()}
				class="flex-1 min-w-0 border rounded px-3 py-2 text-sm"
			/>
			<div class="flex items-center gap-1 shrink-0" role="group" aria-label={m.page_browse_filter_view()}>
				<button type="button" aria-pressed={view === 'list'} onclick={() => setView('list')} class="{chipBase} {view === 'list' ? chipSelected : chipIdle}">{m.page_browse_view_list()}</button>
				<button type="button" aria-pressed={view === 'grid'} onclick={() => setView('grid')} class="{chipBase} {view === 'grid' ? chipSelected : chipIdle}">{m.page_browse_view_grid()}</button>
			</div>
		</div>

		{#if tagOptions.length > 0}
			<div class="flex flex-wrap items-center gap-1.5" role="group" aria-label={m.package_tags_filter_label()}>
				{#each tagOptions as tag (tag.key)}
					{@const on = effectiveTags.includes(tag.key)}
					<button type="button" aria-pressed={on} onclick={() => toggleTag(tag.key)} class="{chipBase} {on ? chipSelected : chipIdle}">{tag.label}</button>
				{/each}
				{#if filtering}
					<button type="button" onclick={clearFilters} class="text-xs text-blue-700 underline ml-1">{m.package_clear_filters()}</button>
				{/if}
			</div>
		{/if}

		{#if results.length === 0}
			<div class="py-4 text-center">
				<p class="text-sm text-neutral-500">{m.package_no_matches()}</p>
				<button type="button" onclick={clearFilters} class="text-sm text-blue-700 underline mt-1">{m.package_clear_filters()}</button>
			</div>
		{:else if view === 'grid'}
			<ul class="grid grid-cols-2 gap-2 sm:grid-cols-3 sm:gap-3 lg:grid-cols-4">
				{#each results as pkg (pkg.id)}
					<li class="border rounded overflow-hidden flex flex-col" class:bg-neutral-50={pkg.archived}>
						{#if onSelect}
							<button type="button" data-package-id={pkg.id} onclick={() => onSelect(pkg)} class="block text-left focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 focus-visible:outline-none">
								<span class="block aspect-square w-full overflow-hidden bg-neutral-100"><PackageCover image={pkg.image} /></span>
								{@render cardText(pkg, true)}
							</button>
						{:else}
							<div class="aspect-square w-full overflow-hidden bg-neutral-100"><PackageCover image={pkg.image} /></div>
							<div class="flex-1">{@render cardText(pkg, true)}</div>
						{/if}
						{#if extra}<div class="px-2 pb-1">{@render extra(pkg)}</div>{/if}
						{#if actions}<div class="px-2 pb-2 mt-auto">{@render actions(pkg)}</div>{/if}
					</li>
				{/each}
			</ul>
		{:else}
			<ul class="space-y-2">
				{#each results as pkg (pkg.id)}
					<li class="border rounded p-2" class:bg-neutral-50={pkg.archived}>
						<!-- Actions wrap below the text on narrow screens so the name keeps its width. -->
						<div class="flex flex-wrap items-start gap-x-3 gap-y-2">
							{#if pkg.image}
								<span class="block h-14 w-14 shrink-0 overflow-hidden rounded bg-neutral-100"><PackageCover image={pkg.image} /></span>
							{/if}
							<div class="min-w-0 flex-1 basis-40">
								{#if onSelect}
									<button type="button" data-package-id={pkg.id} onclick={() => onSelect(pkg)} class="block w-full text-left focus-visible:ring-2 focus-visible:ring-blue-500 focus-visible:outline-none rounded">
										{@render cardText(pkg, false)}
									</button>
								{:else}
									{@render cardText(pkg, false)}
								{/if}
								{#if extra}{@render extra(pkg)}{/if}
							</div>
							{#if actions}<div class="basis-full sm:basis-auto sm:shrink-0">{@render actions(pkg)}</div>{/if}
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
{/if}

{#snippet cardText(pkg: EquipmentPackage, card: boolean)}
	<span class="block {card ? 'p-2' : ''}">
		<span class="block font-medium text-sm break-words" class:text-neutral-500={pkg.archived}>
			{pkg.name}
			{#if pkg.archived}
				<span class="ml-1 text-xs font-normal border rounded px-1.5 py-0.5 text-neutral-500">{m.article_status_archived()}</span>
			{/if}
		</span>
		{#if !card && pkg.description}
			<span class="block text-xs text-neutral-500 mt-0.5 break-words">{pkg.description}</span>
		{/if}
		<span class="block text-xs text-neutral-500 mt-0.5">{pkg.items.length === 1
				? m.package_line_count_one({ count: String(pkg.items.length) })
				: m.package_line_count_many({ count: String(pkg.items.length) })}</span>
		{#if pkg.tags.length > 0}
			<span class="mt-1 flex flex-wrap gap-1">
				{#each card ? pkg.tags.slice(0, MAX_CARD_TAGS) : pkg.tags as tag}
					<span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">{tag}</span>
				{/each}
				{#if card && pkg.tags.length > MAX_CARD_TAGS}
					<span class="px-1 py-0.5 text-[11px] text-neutral-500">+{pkg.tags.length - MAX_CARD_TAGS}</span>
				{/if}
			</span>
		{/if}
	</span>
{/snippet}
