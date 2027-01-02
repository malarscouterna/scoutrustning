<script lang="ts">
	import { invalidate } from '$app/navigation';
	import {
		createApiClient,
		type BrokenArticleLink,
		type Category,
		type Location
	} from '#lib/api/client.ts';
	import CrudList from '#lib/components/CrudList.svelte';
	import CsvImport from '#lib/components/settings/CsvImport.svelte';
	import type { PageData } from './$types';
	import * as m from '#lib/paraglide/messages.js';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	// Local copies of the server data, replaced by the changes made here.
	let locations = $derived<Location[]>(data.locations);
	let categories = $derived<Category[]>(data.categories);
	let brokenLinks = $derived<BrokenArticleLink[]>(data.brokenLinks);

	// Broken article links
	let checkingLinks = $state(false);
	let linkCheckMessage = $state('');
	let linkCheckError = $state('');
	let hasActiveFailures = $derived(brokenLinks.some((l) => !l.acknowledged));

	async function checkArticleLinks() {
		checkingLinks = true;
		linkCheckMessage = '';
		linkCheckError = '';
		try {
			const result = await api.checkArticleLinks();
			brokenLinks = await api.listBrokenArticleLinks();
			await invalidate('app:broken-links');
			linkCheckMessage = result.truncated
				? m.page_profile_links_checked_partial({ checked: String(result.checked), total: String(result.total), broken: String(result.broken) })
				: m.page_profile_links_checked({ checked: String(result.checked), broken: String(result.broken) });
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
		checkingLinks = false;
	}

	async function markLinkWorking(id: string) {
		try {
			await api.acknowledgeBrokenArticleLink(id);
			brokenLinks = brokenLinks.map((l) => l.id === id ? { ...l, acknowledged: true } : l);
			await invalidate('app:broken-links');
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
	}

	async function undoLinkWorking(id: string) {
		try {
			await api.unacknowledgeBrokenArticleLink(id);
			brokenLinks = brokenLinks.map((l) => l.id === id ? { ...l, acknowledged: false } : l);
			await invalidate('app:broken-links');
		} catch {
			linkCheckError = m.page_profile_links_check_failed();
		}
	}
</script>

<!-- Broken article links: shown at the top only when there are active failures -->
{#if hasActiveFailures}
	{@render brokenLinksSection()}
{/if}

<!-- Locations -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-2">{m.page_profile_locations_heading()}</h3>
	<CrudList
		bind:items={locations}
		label={m.page_profile_location_label()}
		placeholder={m.page_profile_location_placeholder()}
		onCreate={(name) => api.createLocation({ name, sort_order: locations.length + 1 })}
		onUpdate={(id, name) => api.updateLocation(id, { name })}
		onDelete={(id) => api.deleteLocation(id)}
	/>
</section>

<!-- Categories -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-2">{m.page_profile_categories_heading()}</h3>
	<CrudList
		bind:items={categories}
		label={m.page_profile_category_label()}
		placeholder={m.page_profile_category_placeholder()}
		onCreate={(name) => api.createCategory({ name, sort_order: categories.length + 1 })}
		onUpdate={(id, name) => api.updateCategory(id, { name })}
		onDelete={(id) => api.deleteCategory(id)}
	/>
</section>

<CsvImport />

<!-- Broken article links: keep visible at the bottom when there are no active failures -->
{#if !hasActiveFailures}
	{@render brokenLinksSection()}
{/if}

{#snippet brokenLinksSection()}
	<section class="mb-6 border rounded-lg p-4">
		<div class="flex items-center justify-between mb-1">
			<h3 class="font-medium">{m.page_profile_links_section()}</h3>
			<button type="button" onclick={checkArticleLinks} disabled={checkingLinks} class="text-sm bg-blue-700 text-white px-3 py-1 rounded disabled:opacity-50">
				{checkingLinks ? m.page_profile_links_checking() : m.page_profile_links_check_now()}
			</button>
		</div>
		<p class="text-xs text-neutral-500 mb-3">{m.page_profile_links_help()}</p>
		{#if linkCheckMessage}
			<p class="text-sm text-green-600 mb-2">{linkCheckMessage}</p>
		{/if}
		{#if linkCheckError}
			<p class="text-sm text-red-600 mb-2">{linkCheckError}</p>
		{/if}
		{#if brokenLinks.length === 0}
			<p class="text-sm text-neutral-500">{m.page_profile_links_empty()}</p>
		{:else}
			<ul class="space-y-2">
				{#each brokenLinks as link (link.id)}
					<li class="border border-neutral-200 rounded-lg p-3 space-y-1.5 text-sm {link.acknowledged ? 'text-neutral-400' : ''}">
						<div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
							{#if link.article_id}
								<a href={`/articles/${link.article_id}/edit`} class="font-medium text-blue-700 hover:underline break-words">{link.article_name}</a>
							{:else}
								<a href={`/browse?search=${encodeURIComponent(link.article_name)}`} class="font-medium text-blue-700 hover:underline break-words">{link.article_name}</a>
							{/if}
						</div>

						<div class="min-w-0">
							<a href={link.url} target="_blank" rel="noopener noreferrer" class="text-blue-700 hover:underline break-all">{link.label}</a>
							<p class="text-xs text-neutral-400 break-all">{link.url}</p>
						</div>

						<div class="flex flex-wrap items-baseline gap-x-2 gap-y-1">
							<span class="text-xs font-medium text-neutral-500">{m.page_profile_links_col_error()}:</span>
							<span class="text-neutral-600 break-words">
								{link.last_error}
								{#if link.last_http_status !== null}
									<span class="text-neutral-400"> ({link.last_http_status})</span>
								{/if}
							</span>
						</div>

						<div class="flex flex-wrap items-center justify-between gap-2">
							<span class="text-xs text-neutral-500">
								{m.page_profile_links_col_checked()}: {link.last_checked_at ? new Date(link.last_checked_at).toLocaleString() : m.page_profile_links_never()}
							</span>
							{#if link.acknowledged}
								<span class="flex items-center gap-2 shrink-0">
									<span class="text-xs text-neutral-400">{m.page_profile_links_acknowledged()}</span>
									<button type="button" onclick={() => undoLinkWorking(link.id)} class="text-xs text-blue-700 hover:underline">{m.page_profile_links_undo()}</button>
								</span>
							{:else}
								<button type="button" onclick={() => markLinkWorking(link.id)} class="text-xs text-blue-700 hover:underline shrink-0">{m.page_profile_links_mark_working()}</button>
							{/if}
						</div>
					</li>
				{/each}
			</ul>
		{/if}
	</section>
{/snippet}
