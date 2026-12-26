<script lang="ts">
	import { onDestroy, onMount } from 'svelte';
	import { createApiClient, type EquipmentPackage, type PackageVisibility } from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import { mergeTags } from '#lib/packageTags.ts';
	import type { User } from '#lib/user.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageMetaFields from './PackageMetaFields.svelte';
	import QuantityStepper from './QuantityStepper.svelte';

	interface Props {
		user: User;
		/** Product type name (`productName(article)`): the line is for the product, not one copy. */
		commercialName: string;
		locationId: string;
		locationName: string;
		/** Called after at least one package was changed. */
		onSaved: () => void;
		onClose: () => void;
	}

	let { user, commercialName, locationId, locationName, onSaved, onClose }: Props = $props();

	type RowStatus = { status: 'saving' | 'saved' | 'already' | 'failed'; error?: string };

	const api = createApiClient();
	// Thrown when a package was archived between listing and saving.
	const ARCHIVED = Symbol('archived');

	let packages = $state<EquipmentPackage[]>([]);
	let loading = $state(true);
	let loadError = $state('');
	let query = $state('');
	// Presence of an id means the package is ticked; the value is the quantity.
	let selected = $state<Record<string, number>>({});
	let rows = $state<Record<string, RowStatus>>({});
	let saving = $state(false);
	let summary = $state<{ saved: number; total: number } | null>(null);

	let dialogEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	let results = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return packages;
		return packages.filter(
			(pkg) => pkg.name.toLowerCase().includes(q) || pkg.tags.some((t) => t.toLowerCase().includes(q))
		);
	});
	let selectedCount = $derived(Object.keys(selected).length);

	// The "new kit" form, which replaces the list while open.
	let creating = $state(false);
	let newName = $state('');
	let newDescription = $state('');
	let newVisibility = $state<PackageVisibility>('book');
	let newTags = $state<string[]>([]);
	let newTagInput = $state('');
	let newQuantity = $state(1);
	let createError = $state('');
	let createdName = $state('');

	function startCreating() {
		newName = '';
		newDescription = '';
		newVisibility = 'book';
		newTags = [];
		newTagInput = '';
		newQuantity = 1;
		createError = '';
		createdName = '';
		summary = null;
		creating = true;
	}

	async function create(e: SubmitEvent) {
		e.preventDefault();
		if (saving) return;
		saving = true;
		createError = '';
		try {
			const created = await api.createPackage({
				name: newName.trim(),
				description: newDescription.trim(),
				visibility: newVisibility,
				tags: mergeTags(newTags, newTagInput),
				items: [{ commercial_name: commercialName, location_id: locationId, quantity: newQuantity }]
			});
			packages = [...packages, created];
			createdName = created.name;
			query = '';
			creating = false;
			onSaved();
		} catch (err) {
			createError = translateError(err);
		} finally {
			saving = false;
		}
	}

	function lineOf(pkg: EquipmentPackage) {
		return pkg.items.find((i) => i.commercial_name === commercialName && i.location_id === locationId);
	}

	function upsert(pkg: EquipmentPackage) {
		packages = packages.map((p) => (p.id === pkg.id ? pkg : p));
	}

	function unselect(id: string) {
		const { [id]: _removed, ...rest } = selected;
		selected = rest;
	}

	function toggle(id: string) {
		if (id in selected) unselect(id);
		else selected = { ...selected, [id]: 1 };
	}

	onMount(async () => {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		dialogEl?.focus();
		try {
			packages = await api.listPackages();
		} catch (e) {
			loadError = translateError(e);
		} finally {
			loading = false;
		}
	});

	onDestroy(() => {
		restoreFocusEl?.focus();
		restoreFocusEl = null;
	});

	async function save() {
		if (saving || selectedCount === 0) return;
		saving = true;
		summary = null;
		const ids = Object.keys(selected);
		let saved = 0;
		for (const id of ids) {
			rows = { ...rows, [id]: { status: 'saving' } };
			try {
				// Read the package right before writing: the PUT replaces all lines, so
				// a stale copy would overwrite someone else's change.
				const fresh = await api.getPackage(id);
				if (fresh.archived) throw ARCHIVED;
				if (lineOf(fresh)) {
					upsert(fresh);
					unselect(id);
					rows = { ...rows, [id]: { status: 'already' } };
					continue;
				}
				const updated = await api.updatePackage(id, {
					name: fresh.name,
					description: fresh.description,
					items: [
						...fresh.items.map((i) => ({
							commercial_name: i.commercial_name,
							location_id: i.location_id,
							quantity: i.quantity
						})),
						{ commercial_name: commercialName, location_id: locationId, quantity: selected[id] ?? 1 }
					]
				});
				upsert(updated);
				unselect(id);
				rows = { ...rows, [id]: { status: 'saved' } };
				saved++;
			} catch (e) {
				rows = {
					...rows,
					[id]: { status: 'failed', error: e === ARCHIVED ? m.error_package_archived() : translateError(e) }
				};
			}
		}
		summary = { saved, total: ids.length };
		saving = false;
		if (saved > 0) onSaved();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || saving) return;
		if (creating) creating = false;
		else onClose();
	}
</script>

<svelte:window onkeydown={onKeydown} />

<div class="fixed inset-0 z-50 flex items-end sm:items-start justify-center sm:pt-12 sm:px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={() => { if (!saving) onClose(); }} aria-label={m.btn_close()} tabindex="-1"></button>
	<div
		class="relative bg-white rounded-t-2xl sm:rounded-2xl w-full max-w-lg max-h-[85dvh] sm:max-h-[80vh] flex flex-col shadow-xl"
		role="dialog"
		aria-modal="true"
		aria-labelledby="add-to-package-title"
		tabindex="-1"
		bind:this={dialogEl}
	>
		<div class="flex items-center justify-between px-4 pt-4 pb-2 border-b">
			<h2 id="add-to-package-title" class="font-semibold text-base">{creating ? m.package_new_title() : m.package_add_btn()}</h2>
			<button type="button" onclick={onClose} disabled={saving} aria-label={m.btn_close()} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none disabled:opacity-50">×</button>
		</div>

		<div class="px-4 pt-3 space-y-2">
			<p class="text-xs text-neutral-600">{m.package_add_line_note({ name: commercialName, location: locationName })}</p>
			{#if createdName}
				<p class="text-sm rounded border p-2 bg-green-50 border-green-200 text-green-800" role="status">{m.package_saved_named({ name: createdName })}</p>
			{/if}
			{#if !creating && !loading && !loadError}
				<button type="button" onclick={startCreating} disabled={saving} class="text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5 disabled:opacity-50">+ {m.package_btn_new()}</button>
			{/if}
			{#if !creating && !loading && packages.length > 0}
				<input
					type="search"
					bind:value={query}
					placeholder={m.package_search_name_tag_placeholder()}
					aria-label={m.package_search_name_tag_placeholder()}
					class="w-full border rounded px-3 py-2 text-sm"
				/>
			{/if}
			{#if summary}
				<p class="text-sm rounded border p-2 {summary.saved === summary.total ? 'bg-green-50 border-green-200 text-green-800' : 'bg-orange-50 border-orange-200 text-orange-900'}" role="status">
					{m.package_add_summary({ saved: String(summary.saved), total: String(summary.total) })}
					{#if summary.saved < summary.total}{m.package_add_summary_retry()}{/if}
				</p>
			{/if}
		</div>

		<div class="overflow-y-auto flex-1 px-4 py-3">
			{#if creating}
				<form id="new-package-from-article" onsubmit={create} class="space-y-3">
					{#if createError}
						<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{createError}</div>
					{/if}
					<div class="flex flex-wrap items-center gap-3">
						<span class="text-sm font-medium">{m.package_line_quantity_label()}</span>
						<QuantityStepper value={newQuantity} onChange={(v) => (newQuantity = v)} />
					</div>
					<PackageMetaFields
						{user}
						{packages}
						bind:name={newName}
						bind:description={newDescription}
						bind:visibility={newVisibility}
						bind:tags={newTags}
						bind:tagInput={newTagInput}
					/>
				</form>
			{:else if loading}
				<p class="text-sm text-neutral-400 py-4 text-center">{m.btn_loading()}</p>
			{:else if loadError}
				<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{loadError}</div>
			{:else if packages.length === 0}
				<p class="text-sm text-neutral-500 py-2">{m.package_add_empty()}</p>
			{:else if results.length === 0}
				<p class="text-sm text-neutral-500 py-2 text-center">{m.package_no_matches()}</p>
			{:else}
				<ul class="space-y-2">
					{#each results as pkg (pkg.id)}
						{@const line = lineOf(pkg)}
						{@const row = rows[pkg.id]}
						<li class="border rounded p-3">
							<div class="flex flex-wrap items-center gap-3">
								{#if line}
									<div class="flex-1 min-w-0 basis-40">{@render title(pkg)}</div>
									<span class="text-xs text-neutral-500">{row?.status === 'saved' ? `${m.package_line_added()} - ` : ''}{m.package_add_contains({ quantity: String(line.quantity) })}</span>
								{:else}
									<label class="flex flex-1 min-w-0 basis-40 items-start gap-3 cursor-pointer">
										<input type="checkbox" class="mt-1" checked={pkg.id in selected} disabled={saving} onchange={() => toggle(pkg.id)} />
										<span class="min-w-0">{@render title(pkg)}</span>
									</label>
									{#if pkg.id in selected}
										<QuantityStepper value={selected[pkg.id]} onChange={(v) => { if (!saving) selected = { ...selected, [pkg.id]: v }; }} />
									{/if}
								{/if}
							</div>
							{#if row?.status === 'saving'}
								<p class="text-xs text-neutral-500 mt-1">{m.btn_saving()}</p>
							{:else if row?.status === 'failed'}
								<p class="text-xs text-red-600 mt-1" role="alert">{row.error}</p>
							{:else if row?.status === 'already'}
								<p class="text-xs text-neutral-500 mt-1">{m.package_add_already_there()}</p>
							{/if}
						</li>
					{/each}
				</ul>
			{/if}
		</div>

		<div class="flex flex-wrap gap-3 px-4 py-3 border-t">
			{#if creating}
				<button type="submit" form="new-package-from-article" disabled={saving} class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50">{saving ? m.btn_saving() : m.btn_save()}</button>
				<button type="button" onclick={() => (creating = false)} disabled={saving} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_back()}</button>
			{:else}
				<button
					type="button"
					onclick={save}
					disabled={saving || selectedCount === 0}
					class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
				>{saving ? m.btn_saving() : m.btn_save()}</button>
				<button type="button" onclick={onClose} disabled={saving} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_close()}</button>
			{/if}
		</div>
	</div>
</div>

{#snippet title(pkg: EquipmentPackage)}
	<span class="block font-medium text-sm break-words">{pkg.name}</span>
	{#if pkg.tags.length > 0}
		<span class="mt-1 flex flex-wrap gap-1">
			{#each pkg.tags as tag}
				<span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">{tag}</span>
			{/each}
		</span>
	{/if}
{/snippet}
