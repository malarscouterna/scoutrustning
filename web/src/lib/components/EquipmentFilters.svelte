<script lang="ts">
	import type { Category, EquipmentPackage, Location } from '#lib/api/client.ts';
	import {
		EQUIPMENT_GROUPINGS,
		EQUIPMENT_STATUSES,
		parseEquipmentFilters,
		selectedPackages,
		sortOptionsForGrouping,
		type EquipmentFilterState,
		type EquipmentGrouping,
		type EquipmentSort,
		type EquipmentStatus,
		type EquipmentApprovalFilter
	} from '#lib/equipment.ts';
	import { updateEquipmentUrl } from '#lib/equipmentUrl.ts';
	import { msg } from '#lib/msg.ts';
	import MultiSelectCombobox from './MultiSelectCombobox.svelte';
	import { afterNavigate, beforeNavigate } from '$app/navigation';
	import { onDestroy, untrack } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		categories: Category[];
		locations: Location[];
		/** Packages the user may see; the filter is hidden when empty. */
		packages: EquipmentPackage[];
		filters: EquipmentFilterState;
		today: string;
		cartActive: boolean;
		grouping: EquipmentGrouping;
		sort: EquipmentSort;
		approval: EquipmentApprovalFilter;
		available: boolean;
		/** Manager-only: offers the show-archived toggle. */
		canShowArchived?: boolean;
		showArchived?: boolean;
		onGroupingChange: (value: EquipmentGrouping) => void;
		onSortChange: (value: EquipmentSort) => void;
		onApprovalChange: (value: EquipmentApprovalFilter) => void;
		onToggleAvailable: () => void;
		onFiltersCleared: () => void;
	}

	let {
		categories,
		locations,
		packages,
		filters,
		today,
		cartActive,
		grouping,
		sort,
		approval,
		available,
		canShowArchived = false,
		showArchived = false,
		onGroupingChange,
		onSortChange,
		onApprovalChange,
		onToggleAvailable,
		onFiltersCleared
	}: Props = $props();

	let date = $derived(filters.date ?? today);
	let dateIsToday = $derived(date === today);
	let availabilityLabel = $derived(
		cartActive
			? m.page_browse_filter_only_available_booking()
			: m.page_browse_filter_only_available()
	);

	let search = $state(untrack(() => filters.search));
	let pendingSearch: string | null = null;
	let searchTimer: ReturnType<typeof setTimeout> | undefined;

	onDestroy(() => {
		if (searchTimer) clearTimeout(searchTimer);
	});

	beforeNavigate((navigation) => {
		if (navigation.type === 'goto' && navigation.to?.url.pathname === '/browse') return;
		// Cancel a pending debounce so it cannot re-apply a search after the user
		// navigates away or presses Back/Forward.
		if (searchTimer) clearTimeout(searchTimer);
		searchTimer = undefined;
		pendingSearch = null;
	});

	afterNavigate((navigation) => {
		const to = navigation.to;
		if (!to) return;
		const fromUrl = (to.url.searchParams.get('search') ?? '').trim();
		if (navigation.type === 'popstate') {
			// Cancel any pending debounce and resync the input with the history target.
			if (searchTimer) clearTimeout(searchTimer);
			searchTimer = undefined;
			pendingSearch = null;
			search = fromUrl;
			return;
		}
		// Keep the typed draft until the URL reflects it; otherwise mirror the URL
		// so filter loads (including shallow-safe reloads) cannot leave stale text.
		if (pendingSearch !== null) {
			if (fromUrl === pendingSearch) pendingSearch = null;
			return;
		}
		if (search !== fromUrl) search = fromUrl;
	});

	function setDate(value: string) {
		// Availability is computed server-side for the requested date, so this
		// must trigger a data load rather than a shallow presentation update.
		updateEquipmentUrl((params) => {
			if (!value || value === today) params.delete('date');
			else params.set('date', value);
		});
	}

	function toggleArchived() {
		// Decide from the URL that the update will be applied to, not from the
		// last committed server data, so rapid toggles cannot both set the flag.
		void updateEquipmentUrl((params) => {
			if (params.get('archived') === 'true') params.delete('archived');
			else params.set('archived', 'true');
		});
	}

	async function applySearch(value: string) {
		try {
			await updateEquipmentUrl(
				(params) => {
					if (value) params.set('search', value);
					else params.delete('search');
				},
				{ replace: true }
			);
		} finally {
			if (pendingSearch === value) pendingSearch = null;
		}
	}

	function scheduleSearch(value: string) {
		search = value;
		pendingSearch = value;
		if (searchTimer) clearTimeout(searchTimer);
		searchTimer = setTimeout(() => {
			searchTimer = undefined;
			void applySearch(value);
		}, 300);
	}

	function flushSearch() {
		if (searchTimer) clearTimeout(searchTimer);
		searchTimer = undefined;
		pendingSearch = search;
		void applySearch(search);
	}

	function handleSearchKeydown(event: KeyboardEvent) {
		if (event.key !== 'Enter') return;
		event.preventDefault();
		flushSearch();
	}

	function clearFilters() {
		if (searchTimer) {
			clearTimeout(searchTimer);
			searchTimer = undefined;
		}
		search = '';
		pendingSearch = null;
		// approval/available are local-first state in the page; the URL deletion
		// below alone would not reset the rendered filters.
		onFiltersCleared();
		updateEquipmentUrl((params) => {
			params.delete('search');
			params.delete('status');
			params.delete('category');
			params.delete('location');
			params.delete('package');
			params.delete('archived');
			params.delete('approval');
			params.delete('available');
			params.delete('date');
		});
	}

	function toggleStatus(status: EquipmentStatus, input: HTMLInputElement) {
		let blocked = false;
		updateEquipmentUrl((params) => {
			const current = parseEquipmentFilters(params).statuses;
			const isSelected = current.includes(status);
			// Never allow the filter to become empty - that would silently mean
			// "all statuses" again.
			if (isSelected && current.length <= 1) {
				blocked = true;
				return;
			}

			const next = isSelected
				? current.filter((value) => value !== status)
				: [...current, status];

			if (next.length === EQUIPMENT_STATUSES.length) params.delete('status');
			else params.set('status', next.join(','));
		});
		if (blocked) input.checked = true;
	}

	function toggleCategory(id: string) {
		updateEquipmentUrl((params) => {
			const current = parseEquipmentFilters(params).categoryIds;
			const next = current.includes(id)
				? current.filter((value) => value !== id)
				: [...current, id];
			if (next.length === 0) params.delete('category');
			else params.set('category', next.join(','));
		});
	}

	function toggleLocation(id: string) {
		updateEquipmentUrl((params) => {
			const current = parseEquipmentFilters(params).locationIds;
			const next = current.includes(id)
				? current.filter((value) => value !== id)
				: [...current, id];
			if (next.length === 0) params.delete('location');
			else params.set('location', next.join(','));
		});
	}

	function setPackages(ids: string[]) {
		updateEquipmentUrl((params) => {
			if (ids.length === 0) params.delete('package');
			else params.set('package', ids.join(','));
		});
	}

	function clearCategories() {
		updateEquipmentUrl((params) => params.delete('category'));
	}

	function clearLocations() {
		updateEquipmentUrl((params) => params.delete('location'));
	}

	function joinLabels(keys: string[], prefix: string): string {
		return keys.map((key) => msg(`${prefix}_${key}`) ?? key).join(', ');
	}

	let categorySummary = $derived.by(() => {
		if (filters.categoryIds.length === 0) return m.availability_all_categories();
		const names = filters.categoryIds
			.map((id) => categories.find((category) => category.id === id)?.name)
			.filter((name): name is string => Boolean(name));
		return names.length > 0 ? names.join(', ') : m.availability_all_categories();
	});

	let locationSummary = $derived.by(() => {
		if (filters.locationIds.length === 0) return m.availability_all_locations();
		const names = filters.locationIds
			.map((id) => locations.find((location) => location.id === id)?.name)
			.filter((name): name is string => Boolean(name));
		return names.length > 0 ? names.join(', ') : m.availability_all_locations();
	});

	// Ids that are not in the visible list are ignored, so they never show here.
	let selectedPackageIds = $derived(
		selectedPackages(filters.packageIds, packages).map((pkg) => pkg.id)
	);

	let packageOptions = $derived(
		packages.map((pkg) => ({ id: pkg.id, label: pkg.name, tags: pkg.tags }))
	);

	let packageSummary = $derived.by(() => {
		const names = selectedPackages(filters.packageIds, packages).map((pkg) => pkg.name);
		return names.length > 0 ? names.join(', ') : m.page_browse_filter_all_packages();
	});

	let statusSummary = $derived(
		filters.statuses.length === EQUIPMENT_STATUSES.length
			? m.page_browse_filter_all()
			: joinLabels(filters.statuses, 'article_status')
	);

	let approvalSummary = $derived(
		approval === 'all'
			? m.page_browse_filter_all()
			: approval === 'preapproved'
				? m.page_browse_approval_preapproved()
				: m.page_browse_approval_requires()
	);

	const chipBase =
		'inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1 text-xs';
	const chipSelected = 'border-blue-300 bg-blue-50 text-blue-800';
	const chipIdle = 'border-neutral-300 text-neutral-600 hover:bg-neutral-50';
</script>

<div class="mb-3 print:hidden">
	<input
		type="search"
		class="w-full rounded border border-neutral-300 px-3 py-2 text-sm focus:border-blue-400 focus:outline-none"
		placeholder={m.availability_search_placeholder()}
		aria-label={m.page_browse_filter_search()}
		value={search}
		oninput={(event) => scheduleSearch(event.currentTarget.value)}
		onkeydown={handleSearchKeydown}
	/>
</div>

<details class="mb-4 rounded border border-neutral-200 bg-white text-sm print:hidden">
	<summary class="flex w-full cursor-pointer items-start gap-3 p-3">
		<span class="shrink-0 text-xs font-semibold uppercase tracking-wide text-neutral-500">
			{m.page_browse_filters_heading()}
		</span>
		<span class="min-w-0 flex-1 text-xs text-neutral-500">
			<span>{m.page_browse_filter_categories()}: {categorySummary}</span>
			<span class="mx-1">·</span>
			<span>{m.page_browse_filter_locations()}: {locationSummary}</span>
			{#if packages.length > 0}
				<span class="mx-1">·</span>
				<span>{m.page_browse_filter_packages()}: {packageSummary}</span>
			{/if}
			<span class="mx-1">·</span>
			<span>{m.page_browse_filter_status()}: {statusSummary}</span>
			<span class="mx-1">·</span>
			<span>{m.page_browse_filter_approval()}: {approvalSummary}</span>
			{#if available}
				<span class="mx-1">·</span>
				<span>{availabilityLabel}</span>
			{/if}
			{#if !cartActive && !dateIsToday}
				<span class="mx-1">·</span>
				<span>{m.page_browse_filter_availability_date({ date })}</span>
			{/if}
			{#if filters.search}
				<span class="mx-1">·</span>
				<span>{m.page_browse_filter_search_summary({ query: filters.search })}</span>
			{/if}
		</span>
		<span class="chevron mt-0.5 shrink-0 text-xs text-neutral-400 transition-transform" aria-hidden="true">▾</span>
	</summary>

	<div class="border-t border-neutral-100 p-3">
		<div class="mb-3 flex flex-wrap items-center gap-x-4 gap-y-2">
			<label class="flex items-center gap-2">
				<span class="text-xs font-medium text-neutral-500">
					{m.page_browse_filter_grouping()}
				</span>
				<select
					class="rounded border border-neutral-300 bg-white px-2 py-1 text-sm"
					value={grouping}
					onchange={(event) => onGroupingChange(event.currentTarget.value as EquipmentGrouping)}
				>
					{#each EQUIPMENT_GROUPINGS as value (value)}
						<option value={value}>
							{msg(`page_browse_group_${value}`) ?? value}
						</option>
					{/each}
				</select>
			</label>

			<label class="flex items-center gap-2">
				<span class="text-xs font-medium text-neutral-500">
					{m.page_browse_filter_sorting()}
				</span>
				<select
					class="rounded border border-neutral-300 bg-white px-2 py-1 text-sm"
					value={sort}
					onchange={(event) => onSortChange(event.currentTarget.value as EquipmentSort)}
				>
					{#each sortOptionsForGrouping(grouping) as value (value)}
						<option value={value}>
							{msg(`page_browse_sort_${value}`) ?? value}
						</option>
					{/each}
				</select>
			</label>
		</div>
		<div class="mb-3 flex justify-end">
			<button
				type="button"
				onclick={clearFilters}
				class="text-xs text-blue-700 hover:underline"
			>
				{m.page_browse_filter_clear()}
			</button>
		</div>

		<div class="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
			<fieldset class="min-w-0">
				<legend class="mb-2 text-xs font-medium text-neutral-500">
					{m.page_browse_filter_categories()}
				</legend>
				<div class="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto pr-1">
					<button
						type="button"
						onclick={clearCategories}
						aria-pressed={filters.categoryIds.length === 0}
						class="{chipBase} {filters.categoryIds.length === 0 ? chipSelected : chipIdle}"
					>
						{m.availability_all_categories()}
					</button>
					{#each categories as category (category.id)}
						<label
							class="{chipBase} {filters.categoryIds.includes(category.id)
								? chipSelected
								: chipIdle}"
						>
							<input
								type="checkbox"
								class="h-3 w-3 accent-blue-700"
								checked={filters.categoryIds.includes(category.id)}
								onchange={() => toggleCategory(category.id)}
							/>
							<span>{category.name}</span>
						</label>
					{/each}
				</div>
			</fieldset>

			<fieldset class="min-w-0">
				<legend class="mb-2 text-xs font-medium text-neutral-500">
					{m.page_browse_filter_locations()}
				</legend>
				<div class="flex max-h-40 flex-wrap gap-1.5 overflow-y-auto pr-1">
					<button
						type="button"
						onclick={clearLocations}
						aria-pressed={filters.locationIds.length === 0}
						class="{chipBase} {filters.locationIds.length === 0 ? chipSelected : chipIdle}"
					>
						{m.availability_all_locations()}
					</button>
					{#each locations as location (location.id)}
						<label
							class="{chipBase} {filters.locationIds.includes(location.id)
								? chipSelected
								: chipIdle}"
						>
							<input
								type="checkbox"
								class="h-3 w-3 accent-blue-700"
								checked={filters.locationIds.includes(location.id)}
								onchange={() => toggleLocation(location.id)}
							/>
							<span>{location.name}</span>
						</label>
					{/each}
				</div>
			</fieldset>

			{#if packages.length > 0}
				<fieldset class="min-w-0">
					<legend class="mb-2 text-xs font-medium text-neutral-500">
						{m.page_browse_filter_packages()}
					</legend>
					<MultiSelectCombobox
						options={packageOptions}
						selected={selectedPackageIds}
						onChange={setPackages}
						label={m.page_browse_filter_packages()}
						placeholder={m.page_browse_filter_all_packages()}
						searchPlaceholder={m.package_search_name_tag_placeholder()}
						noResults={m.package_no_matches()}
						clearLabel={m.page_browse_package_filter_clear()}
						doneLabel={m.page_browse_package_filter_done()}
						toggleLabel={m.page_browse_package_filter_toggle_aria()}
						removeLabel={(name) => m.page_browse_package_filter_remove_aria({ name })}
					/>
				</fieldset>
			{/if}

			<fieldset class="min-w-0">
				<legend class="mb-2 text-xs font-medium text-neutral-500">
					{m.page_browse_filter_status()}
				</legend>
				<div class="flex flex-wrap gap-1.5">
					{#each EQUIPMENT_STATUSES as status (status)}
						<label
							class="{chipBase} {filters.statuses.includes(status) ? chipSelected : chipIdle}"
						>
							<input
								type="checkbox"
								class="h-3 w-3 accent-blue-700"
								checked={filters.statuses.includes(status)}
								disabled={filters.statuses.length <= 1 && filters.statuses.includes(status)}
								title={m.page_browse_filter_status_required()}
								onchange={(event) => toggleStatus(status, event.currentTarget)}
							/>
							<span>{msg(`article_status_${status}`) ?? status}</span>
						</label>
					{/each}
				</div>
			</fieldset>

			<fieldset class="min-w-0">
				<legend class="mb-2 text-xs font-medium text-neutral-500">
					{m.page_browse_filter_approval()}
				</legend>
				<div class="flex flex-wrap gap-1.5">
					{#each ['all', 'preapproved', 'requires'] as value (value)}
						<button
							type="button"
							onclick={() => onApprovalChange(value as EquipmentApprovalFilter)}
							aria-pressed={approval === value}
							class="{chipBase} {approval === value ? chipSelected : chipIdle}"
						>
							{value === 'all'
								? m.page_browse_filter_all()
								: value === 'preapproved'
									? m.page_browse_approval_preapproved()
									: m.page_browse_approval_requires()}
						</button>
					{/each}
				</div>
			</fieldset>

			<fieldset class="min-w-0">
				<legend class="mb-2 text-xs font-medium text-neutral-500">
					{m.page_browse_filter_availability()}
				</legend>
				<div class="space-y-2">
					<label class="{chipBase} {available ? chipSelected : chipIdle}">
						<input
							type="checkbox"
							class="h-3 w-3 accent-blue-700"
							checked={available}
							onchange={onToggleAvailable}
						/>
						<span>{availabilityLabel}</span>
					</label>
					{#if cartActive}
						<p class="text-xs text-neutral-500">
							{m.page_browse_filter_date_cart_hint()}
						</p>
					{:else}
						<div class="flex flex-wrap items-center gap-x-3 gap-y-1">
							<label class="flex items-center gap-2 text-xs text-neutral-600">
								<span>{m.page_browse_filter_inventory_date()}</span>
								<input
									type="date"
									class="rounded border border-neutral-300 bg-white px-2 py-1 text-sm"
									value={date}
									onchange={(event) => setDate(event.currentTarget.value)}
								/>
							</label>
							{#if !dateIsToday}
								<button
									type="button"
									onclick={() => setDate(today)}
									class="text-xs text-blue-700 hover:underline"
								>
									{m.page_browse_filter_today()}
								</button>
							{/if}
						</div>
					{/if}
					{#if canShowArchived}
						<label class="{chipBase} {showArchived ? chipSelected : chipIdle}">
							<input
								type="checkbox"
								class="h-3 w-3 accent-blue-700"
								checked={showArchived}
								onchange={toggleArchived}
							/>
							<span>{m.page_browse_show_archived()}</span>
						</label>
					{/if}
				</div>
			</fieldset>
		</div>
	</div>
</details>

<style>
	summary {
		list-style: none;
	}

	summary::-webkit-details-marker {
		display: none;
	}

	details[open] .chevron {
		transform: rotate(180deg);
	}
</style>
