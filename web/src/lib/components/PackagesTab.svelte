<script lang="ts">
	import { onMount } from 'svelte';
	import {
		createApiClient,
		type EquipmentPackage,
		type PackageCatalogEntry,
		type PackageImage,
		type PackageVisibility
	} from '#lib/api/client.ts';
	import { groupKey } from '#lib/catalog.ts';
	import { msg } from '#lib/msg.ts';
	import { translateError } from '#lib/errors.ts';
	import { accessAtLeast, type User } from '#lib/user.ts';
	import * as m from '#lib/paraglide/messages.js';
	import CatalogSearchList from './CatalogSearchList.svelte';
	import QuantityStepper from './QuantityStepper.svelte';
	import PackageBrowser from './PackageBrowser.svelte';
	import PackageCover from './PackageCover.svelte';
	import PackageHistory from './PackageHistory.svelte';
	import PackageViewDialog from './PackageViewDialog.svelte';
	import ImageUploadDialog from './ImageUploadDialog.svelte';
	import SharedImageBrowser from './SharedImageBrowser.svelte';

	interface Props {
		user: User;
	}

	let { user }: Props = $props();

	const api = createApiClient();

	interface DraftLine {
		commercial_name: string;
		location_id: string;
		location_name: string;
		quantity: number;
		available_articles: number;
		stale: boolean;
	}

	const levels: PackageVisibility[] = ['view', 'book', 'trusted', 'manager'];
	// A package may not be made visible above the editor's own access level.
	let visibilityOptions = $derived(levels.filter((l) => accessAtLeast(user.max_access, l)));

	let packages = $state<EquipmentPackage[]>([]);
	let loading = $state(true);
	let listError = $state('');
	let showArchived = $state(false);
	let flashMessage = $state('');
	let busyId = $state<string | null>(null);

	let visiblePackages = $derived(packages.filter((p) => showArchived || !p.archived));

	// Read-only view of one package (archived ones included).
	let viewingId = $state<string | null>(null);
	let viewing = $derived(packages.find((p) => p.id === viewingId) ?? null);

	// Editor state. `editing` is null in list mode, 'new' for a fresh package,
	// or the id of the package being edited.
	let editing = $state<string | 'new' | null>(null);
	let draftName = $state('');
	let draftDescription = $state('');
	let draftVisibility = $state<PackageVisibility>('book');
	let draftLines = $state<DraftLine[]>([]);
	let draftTags = $state<string[]>([]);
	let tagInput = $state('');
	let draftImage = $state<PackageImage | null>(null);
	// Id of the package being edited once it exists on the server (the cover needs it).
	let savedId = $derived(editing !== null && editing !== 'new' ? editing : null);
	let justCreated = $state(false);
	let imageBusy = $state(false);
	let imageError = $state('');
	let showUpload = $state(false);
	let showSharedBrowser = $state(false);
	let editorError = $state('');
	let saving = $state(false);

	// Line picker dialog.
	let pickerOpen = $state(false);
	let catalog = $state<PackageCatalogEntry[]>([]);
	let catalogLoading = $state(false);
	let catalogError = $state('');
	let catalogLoaded = false;
	let pickerQuantities = $state<Record<string, number>>({});
	let pickerEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	let catalogCategories = $derived(
		[...new Set(catalog.map((c) => c.category_name).filter((n) => n))]
			.sort((a, b) => a.localeCompare(b))
			.map((name) => ({ name }))
	);
	const MAX_TAGS = 10;
	// Tags already used in the group, offered as suggestions (the server reuses their spelling).
	let tagSuggestions = $derived.by(() => {
		const taken = new Set(draftTags.map((t) => t.toLowerCase()));
		const seen = new Map<string, string>();
		for (const pkg of packages) {
			for (const tag of pkg.tags) {
				if (!taken.has(tag.toLowerCase()) && !seen.has(tag.toLowerCase())) seen.set(tag.toLowerCase(), tag);
			}
		}
		return [...seen.values()].sort((a, b) => a.localeCompare(b, 'sv'));
	});
	let draftKeys = $derived(new Set(draftLines.map((l) => groupKey(l))));

	async function load() {
		loading = true;
		listError = '';
		try {
			packages = await api.listPackages(true);
		} catch (e) {
			listError = translateError(e);
		} finally {
			loading = false;
		}
	}

	onMount(load);

	function flash(text: string) {
		flashMessage = text;
		setTimeout(() => (flashMessage = ''), 4000);
	}

	function upsert(pkg: EquipmentPackage) {
		packages = packages.some((p) => p.id === pkg.id)
			? packages.map((p) => (p.id === pkg.id ? pkg : p))
			: [...packages, pkg];
	}

	function openEditor(pkg: EquipmentPackage | null) {
		viewingId = null;
		editing = pkg ? pkg.id : 'new';
		draftName = pkg?.name ?? '';
		draftDescription = pkg?.description ?? '';
		draftVisibility = pkg?.visibility ?? 'book';
		draftTags = [...(pkg?.tags ?? [])];
		tagInput = '';
		draftImage = pkg?.image ?? null;
		justCreated = false;
		imageError = '';
		draftLines = (pkg?.items ?? []).map((i) => ({
			commercial_name: i.commercial_name,
			location_id: i.location_id,
			location_name: i.location_name,
			quantity: i.quantity,
			available_articles: i.available_articles,
			stale: i.stale
		}));
		editorError = '';
	}

	function closeEditor() {
		editing = null;
		pickerOpen = false;
		showUpload = false;
		showSharedBrowser = false;
	}

	function addTags(raw: string) {
		for (const part of raw.split(',')) {
			const tag = part.trim();
			if (!tag || draftTags.length >= MAX_TAGS) continue;
			if (draftTags.some((t) => t.toLowerCase() === tag.toLowerCase())) continue;
			draftTags = [...draftTags, tag];
		}
		tagInput = '';
	}

	function onTagKeydown(e: KeyboardEvent) {
		// Enter and comma add a tag; Enter must never submit the package form.
		if (e.key === 'Enter' || e.key === ',') {
			e.preventDefault();
			addTags(tagInput);
		}
	}

	function removeTag(tag: string) {
		draftTags = draftTags.filter((t) => t !== tag);
	}

	// The cover is saved by its own requests (it needs an existing package), so a
	// failed image never affects the package itself.
	// The response is always stored on its own package; the editor only follows
	// it while that package is still the one being edited.
	function applyImageResult(pkg: EquipmentPackage) {
		upsert(pkg);
		if (pkg.id === savedId) {
			draftImage = pkg.image;
			imageError = '';
		}
		showUpload = false;
		showSharedBrowser = false;
	}

	async function removeImage() {
		// Capture the id: the editor may show another package when the answer arrives.
		const id = savedId;
		if (!id || imageBusy) return;
		imageBusy = true;
		imageError = '';
		try {
			await api.deletePackageImage(id);
			const current = packages.find((p) => p.id === id);
			if (current) upsert({ ...current, image: null });
			if (savedId === id) draftImage = null;
		} catch (err) {
			if (savedId === id) imageError = m.package_cover_remove_failed({ error: translateError(err) });
		} finally {
			imageBusy = false;
		}
	}

	function setQuantity(line: DraftLine, quantity: number) {
		draftLines = draftLines.map((l) => (l === line ? { ...l, quantity } : l));
	}

	function removeLine(line: DraftLine) {
		draftLines = draftLines.filter((l) => l !== line);
	}

	// A tag typed but not yet confirmed with Enter still counts when saving.
	function pendingTags(): string[] {
		const tags = [...draftTags];
		for (const part of tagInput.split(',')) {
			const tag = part.trim();
			if (tag && tags.length < MAX_TAGS && !tags.some((t) => t.toLowerCase() === tag.toLowerCase())) tags.push(tag);
		}
		return tags;
	}

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (saving || editing === null) return;
		saving = true;
		editorError = '';
		const body = {
			name: draftName.trim(),
			description: draftDescription.trim(),
			visibility: draftVisibility,
			tags: pendingTags(),
			items: draftLines.map((l) => ({
				commercial_name: l.commercial_name,
				location_id: l.location_id,
				quantity: l.quantity
			}))
		};
		try {
			const saved =
				editing === 'new' ? await api.createPackage(body) : await api.updatePackage(editing, body);
			upsert(saved);
			if (editing === 'new') {
				// Stay in the editor on the now existing package so a cover can be added.
				editing = saved.id;
				justCreated = true;
				draftTags = [...saved.tags];
				tagInput = '';
				draftImage = saved.image;
			} else {
				closeEditor();
				flash(m.common_saved());
			}
		} catch (err) {
			editorError = translateError(err);
		} finally {
			saving = false;
		}
	}

	async function setArchived(pkg: EquipmentPackage, archived: boolean) {
		if (busyId) return;
		busyId = pkg.id;
		listError = '';
		try {
			upsert(
				await api.updatePackage(pkg.id, { name: pkg.name, description: pkg.description, archived })
			);
		} catch (err) {
			listError = translateError(err);
		} finally {
			busyId = null;
		}
	}

	async function remove(pkg: EquipmentPackage) {
		if (busyId) return;
		if (!confirm(m.package_delete_confirm({ name: pkg.name }))) return;
		busyId = pkg.id;
		listError = '';
		try {
			await api.deletePackage(pkg.id);
			packages = packages.filter((p) => p.id !== pkg.id);
		} catch (err) {
			listError = translateError(err);
		} finally {
			busyId = null;
		}
	}

	async function openPicker() {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		pickerOpen = true;
		if (catalogLoaded) return;
		catalogLoading = true;
		catalogError = '';
		try {
			catalog = await api.getPackageCatalog();
			catalogLoaded = true;
		} catch (err) {
			catalogError = translateError(err);
		} finally {
			catalogLoading = false;
		}
	}

	function closePicker() {
		pickerOpen = false;
		restoreFocusEl?.focus();
		restoreFocusEl = null;
	}

	function addLine(entry: PackageCatalogEntry) {
		const key = groupKey(entry);
		draftLines = [
			...draftLines,
			{
				commercial_name: entry.commercial_name,
				location_id: entry.location_id,
				location_name: entry.location_name,
				quantity: pickerQuantities[key] ?? 1,
				available_articles: entry.article_count,
				stale: false
			}
		];
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && pickerOpen) closePicker();
	}

	$effect(() => {
		if (pickerOpen) pickerEl?.focus();
	});
</script>

<svelte:window onkeydown={onKeydown} />

<section class="space-y-4">
	{#if editing === null}
		<div class="flex flex-wrap items-start justify-between gap-3">
			<div class="min-w-0 flex-1 basis-64">
				<h2 class="font-medium">{m.package_heading()}</h2>
				<p class="text-xs text-neutral-500 mt-1">{m.package_intro()}</p>
			</div>
			<button
				type="button"
				onclick={() => openEditor(null)}
				class="bg-blue-700 text-white rounded px-4 py-2 text-sm"
			>{m.package_btn_new()}</button>
		</div>

		{#if flashMessage}
			<div class="bg-green-50 border border-green-200 rounded p-2 text-green-800 text-sm" role="status">{flashMessage}</div>
		{/if}
		{#if listError}
			<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{listError}</div>
		{/if}

		<label class="flex items-center gap-2 text-sm">
			<input type="checkbox" bind:checked={showArchived} />
			{m.package_show_archived()}
		</label>

		{#if loading}
			<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
		{:else}
			<PackageBrowser packages={visiblePackages} emptyText={m.package_empty()} onSelect={(pkg) => (viewingId = pkg.id)} {extra} {actions} />
		{/if}
	{:else}
		<form onsubmit={save} class="space-y-4">
			<h2 class="font-medium">{editing === 'new' ? m.package_new_title() : m.package_edit_title()}</h2>

			{#if editorError}
				<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{editorError}</div>
			{/if}

			<div>
				<label for="package-name" class="block text-sm font-medium mb-1">{m.package_name_label()}</label>
				<input id="package-name" type="text" bind:value={draftName} maxlength="200" required class="w-full border rounded px-3 py-2 text-sm" />
			</div>

			<div>
				<label for="package-description" class="block text-sm font-medium mb-1">{m.package_description_label()}</label>
				<textarea id="package-description" bind:value={draftDescription} maxlength="2000" rows="3" class="w-full border rounded px-3 py-2 text-sm"></textarea>
			</div>

			<div>
				<label for="package-visibility" class="block text-sm font-medium mb-1">{m.package_visibility_label()}</label>
				<select id="package-visibility" bind:value={draftVisibility} class="border rounded px-2 py-1.5 text-sm">
					{#each visibilityOptions as level}
						<option value={level}>{msg(`team_access_${level}`) ?? level}</option>
					{/each}
				</select>
				<p class="text-xs text-neutral-500 mt-1">{m.package_visibility_help()}</p>
			</div>

			<div>
				<label for="package-tags" class="block text-sm font-medium mb-1">{m.package_tags_label()}</label>
				{#if draftTags.length > 0}
					<ul class="flex flex-wrap gap-1.5 mb-2">
						{#each draftTags as tag (tag)}
							<li class="inline-flex items-center gap-1 rounded-full bg-neutral-100 pl-3 pr-1 py-0.5 text-xs text-neutral-700">
								{tag}
								<button type="button" onclick={() => removeTag(tag)} aria-label={m.package_tag_remove_aria({ tag })} class="rounded-full w-5 h-5 leading-none text-neutral-500 hover:bg-neutral-200">×</button>
							</li>
						{/each}
					</ul>
				{/if}
				<input
					id="package-tags"
					type="text"
					list="package-tag-suggestions"
					bind:value={tagInput}
					onkeydown={onTagKeydown}
					maxlength="40"
					disabled={draftTags.length >= MAX_TAGS}
					class="w-full border rounded px-3 py-2 text-sm disabled:opacity-50"
				/>
				<datalist id="package-tag-suggestions">
					{#each tagSuggestions as tag}<option value={tag}></option>{/each}
				</datalist>
				<p class="text-xs text-neutral-500 mt-1">{m.package_tags_hint()}</p>
			</div>

			<div>
				<h3 class="text-sm font-medium mb-1">{m.package_cover_heading()}</h3>
				{#if savedId}
					{#if justCreated}
						<p class="text-xs text-green-800 mb-2" role="status">{m.package_created_add_cover()}</p>
					{/if}
					{#if draftImage}
						<div class="flex justify-start bg-neutral-100 rounded p-1 mb-2 w-fit max-w-full">
							<PackageCover image={draftImage} alt={draftImage.title || draftName} mode="detail" />
						</div>
					{/if}
					<div class="flex flex-wrap gap-2">
						<button type="button" onclick={() => (showUpload = true)} disabled={imageBusy} class="text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5 disabled:opacity-50">{m.image_upload_btn_upload()}</button>
						<button type="button" onclick={() => (showSharedBrowser = true)} disabled={imageBusy} class="text-sm text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-3 py-1.5 disabled:opacity-50">{m.image_upload_btn_browse()}</button>
						{#if draftImage}
							<button type="button" onclick={removeImage} disabled={imageBusy} class="text-sm text-red-600 border border-red-200 rounded px-3 py-1.5 disabled:opacity-50">{m.package_cover_remove()}</button>
						{/if}
					</div>
					{#if imageError}
						<p class="text-xs text-red-600 mt-2" role="alert">{imageError}</p>
					{/if}
				{:else}
					<p class="text-xs text-neutral-500">{m.package_cover_save_first()}</p>
				{/if}
			</div>

			<div>
				<div class="flex items-center justify-between gap-2 mb-1">
					<h3 class="text-sm font-medium">{m.package_lines_heading()}</h3>
					<button type="button" onclick={openPicker} class="text-sm text-blue-700 underline">{m.page_booking_btn_add_items()}</button>
				</div>
				<p class="text-xs text-neutral-500 mb-2">{m.package_quantity_hint()}</p>
				{#if draftLines.length === 0}
					<p class="text-sm text-neutral-500">{m.package_lines_empty()}</p>
				{:else}
					<ul class="space-y-2">
						{#each draftLines as line (groupKey(line))}
							<li class="border rounded p-3 flex flex-wrap items-center gap-3" class:bg-neutral-50={line.stale}>
								<div class="flex-1 min-w-0 basis-40" class:opacity-60={line.stale}>
									<div class="font-medium text-sm break-words">{line.commercial_name}</div>
									<div class="text-xs text-neutral-500">{line.location_name}</div>
								</div>
								<QuantityStepper value={line.quantity} onChange={(v) => setQuantity(line, v)} />
								<button
									type="button"
									onclick={() => removeLine(line)}
									aria-label={m.package_line_remove_aria({ name: line.commercial_name, location: line.location_name })}
									class="text-sm text-red-600 underline"
								>{m.btn_delete()}</button>
								{#if line.stale}
									<p class="basis-full text-xs text-orange-600">{m.package_line_stale()}</p>
								{:else if line.quantity > line.available_articles}
									<p class="basis-full text-xs text-orange-600">{line.available_articles === 1
										? m.package_line_exceeds_one({ count: String(line.available_articles) })
										: m.package_line_exceeds_many({ count: String(line.available_articles) })}</p>
								{/if}
							</li>
						{/each}
					</ul>
				{/if}
			</div>

			{#if savedId}
				{#key savedId}
					<PackageHistory packageId={savedId} />
				{/key}
			{/if}

			<div class="flex flex-wrap gap-3">
				<button type="submit" disabled={saving} class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50">{m.btn_save()}</button>
				<button type="button" onclick={closeEditor} disabled={saving} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{justCreated ? m.btn_close() : m.btn_cancel()}</button>
			</div>
		</form>
	{/if}
</section>

{#if viewing && editing === null}
	<PackageViewDialog pkg={viewing} showVisibility onClose={() => (viewingId = null)}>
		{#snippet actions()}
			<button type="button" onclick={() => viewing && openEditor(viewing)} class="bg-blue-700 text-white rounded px-4 py-2 text-sm">{m.btn_edit()}</button>
		{/snippet}
	</PackageViewDialog>
{/if}

{#if pickerOpen}
	<div class="fixed inset-0 z-50 flex items-start justify-center pt-12 px-4 print:hidden">
		<button type="button" class="absolute inset-0 bg-black/40" onclick={closePicker} aria-label={m.btn_close()} tabindex="-1"></button>
		<div
			class="relative bg-white rounded-2xl w-full max-w-lg max-h-[80vh] flex flex-col shadow-xl"
			role="dialog"
			aria-modal="true"
			aria-labelledby="package-picker-heading"
			tabindex="-1"
			bind:this={pickerEl}
		>
			<div class="flex items-center justify-between px-4 pt-4 pb-2 border-b">
				<h2 id="package-picker-heading" class="font-semibold text-base">{m.add_item_title()}</h2>
				<button type="button" onclick={closePicker} aria-label={m.btn_close()} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none">×</button>
			</div>

			<CatalogSearchList
				groups={catalog}
				categories={catalogCategories}
				loading={catalogLoading}
				error={catalogError}
				placeholder={m.add_item_search_placeholder()}
				emptyHint={m.add_item_empty_hint()}
				noResults={m.add_item_no_results()}
				{row}
			/>
		</div>
	</div>
{/if}

{#snippet row(entry: PackageCatalogEntry)}
	{@const key = groupKey(entry)}
	<div class="border rounded p-3 flex items-center gap-3">
		<div class="flex-1 min-w-0">
			<div class="font-medium text-sm">{entry.commercial_name}</div>
			<div class="text-xs text-neutral-500">{entry.location_name} · {entry.article_count === 1
				? m.package_article_count_one({ count: String(entry.article_count) })
				: m.package_article_count_many({ count: String(entry.article_count) })}</div>
		</div>
		{#if draftKeys.has(key)}
			<span class="text-xs text-neutral-500">{m.package_line_added()}</span>
		{:else}
			<QuantityStepper value={pickerQuantities[key] ?? 1} onChange={(v) => (pickerQuantities[key] = v)} />
			<button
				type="button"
				onclick={() => addLine(entry)}
				class="text-xs bg-blue-700 text-white px-3 py-1.5 rounded"
			>{m.btn_add()}</button>
		{/if}
	</div>
{/snippet}

{#if showUpload && savedId}
	{@const coverPackageId = savedId}
	<ImageUploadDialog
		defaultTitle={draftName}
		upload={(blob, meta) => api.uploadPackageImage(coverPackageId, blob, meta)}
		userName={user.name}
		userGroup={user.group_name}
		onComplete={applyImageResult}
		onCancel={() => (showUpload = false)}
	/>
{/if}

{#if showSharedBrowser && savedId}
	{@const coverPackageId = savedId}
	<SharedImageBrowser
		matchName={draftName}
		defaultTitle={draftName}
		add={(sourceId, title, description) => api.addPackageImageFromShared(coverPackageId, sourceId, title, description)}
		existingFileIds={draftImage ? [draftImage.file_id] : []}
		onComplete={applyImageResult}
		onCancel={() => (showSharedBrowser = false)}
	/>
{/if}

{#snippet extra(pkg: EquipmentPackage)}
	{@const staleCount = pkg.items.filter((i) => i.stale).length}
	<span class="block text-xs text-neutral-500">{m.package_visible_to({ level: msg(`team_access_${pkg.visibility}`) ?? pkg.visibility })}</span>
	{#if staleCount > 0}
		<span class="block text-xs text-orange-600">{staleCount === 1
				? m.package_stale_count_one({ count: String(staleCount) })
				: m.package_stale_count_many({ count: String(staleCount) })}</span>
	{/if}
{/snippet}

{#snippet actions(pkg: EquipmentPackage)}
	<div class="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm">
		<button type="button" onclick={() => openEditor(pkg)} disabled={busyId !== null} class="text-blue-700 underline disabled:opacity-50">{m.btn_edit()}</button>
		{#if pkg.archived}
			<button type="button" onclick={() => setArchived(pkg, false)} disabled={busyId !== null} class="text-blue-700 underline disabled:opacity-50">{m.package_btn_restore()}</button>
			<button type="button" onclick={() => remove(pkg)} disabled={busyId !== null} class="text-red-600 underline disabled:opacity-50">{m.btn_delete()}</button>
		{:else}
			<button type="button" onclick={() => setArchived(pkg, true)} disabled={busyId !== null} class="text-blue-700 underline disabled:opacity-50">{m.page_issue_btn_archive()}</button>
		{/if}
	</div>
{/snippet}
