<script lang="ts">
	import type { PageData } from './$types';
	import { createApiClient, type AvailabilityGroup, type ArchiveConflict, type BookingItem } from '#lib/api/client.ts';
	import ArchiveConflicts from '#lib/components/ArchiveConflicts.svelte';
	import type { TeamMembership } from '#lib/user.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { canBook, isManager as isManagerUser } from '#lib/user.ts';
	import { articleRemovalPriority, productName } from '#lib/articles.ts';
	import { groupKey, inBookingCounts } from '#lib/catalog.ts';
	import { page } from '$app/state';
	import { browser } from '$app/env';
	import { afterNavigate, beforeNavigate, refreshAll } from '$app/navigation';
	import { onMount, tick, untrack } from 'svelte';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import {
		EQUIPMENT_STATUSES,
		approvalMatches,
		buildGroups,
		effectiveAccess,
		filterArticlesByPackages,
		parseEquipmentFilters,
		parseEquipmentGrouping,
		parseEquipmentSort,
		parseEquipmentView,
		resolveSortForGrouping,
		resolvedApprovalFilter,
		sectionGroups,
		selectedPackages,
		sortGroups,
		type EquipmentApprovalFilter,
		type EquipmentGroup,
		type EquipmentGrouping,
		type EquipmentSort,
		type EquipmentView
	} from '#lib/equipment.ts';
	import { currentEquipmentUrl, resetEquipmentUrlQueue, updateEquipmentUrl } from '#lib/equipmentUrl.ts';
	import { downloadTextFile, sanitizeFileName, toCsv } from '#lib/download.ts';
	import EquipmentFilters from '#lib/components/EquipmentFilters.svelte';
	import EquipmentGroupCard from '#lib/components/EquipmentGroup.svelte';
	import EquipmentGroupDetails from '#lib/components/EquipmentGroupDetails.svelte';
	import EquipmentPrintList from '#lib/components/EquipmentPrintList.svelte';
	import EquipmentViewToggle from '#lib/components/EquipmentViewToggle.svelte';
	import ReportIssueSheet from '#lib/components/ReportIssueSheet.svelte';

	let { data }: { data: PageData } = $props();

	let isManager = $derived(isManagerUser(page.data.user));
	let showBook = $derived(canBook(page.data.user));

	// Access level for approval badges and the default approval filter: use the
	// active cart's team level when known, otherwise fall back to the user's
	// max_access. Personal bookings (no team) use the personal level; teams the
	// user is not a member of are treated as the book level.
	let cartTeamAccess = $derived.by((): string | null => {
		if (!cart.active || !cartBookingDates) return null;
		// Personal bookings have no team and cannot be pre-approved.
		if (!cartBookingDates.teamName) return 'personal';
		const team = page.data.user?.teams.find(
			(membership: TeamMembership) => membership.team_name === cartBookingDates!.teamName
		);
		return team?.access_level ?? 'book';
	});
	let access = $derived(effectiveAccess(cartTeamAccess, page.data.user?.max_access));
	let personal = $derived(access === 'personal');

	let equipmentUrl = $derived(currentEquipmentUrl());
	let urlFilters = $derived(parseEquipmentFilters(equipmentUrl.searchParams));

	type PresentationState = {
		view: EquipmentView;
		grouping: EquipmentGrouping;
		sort: EquipmentSort;
		approval: EquipmentApprovalFilter | null;
		available: boolean;
	};

	function readPresentationFromUrl(): PresentationState {
		const params = currentEquipmentUrl().searchParams;
		const parsed = parseEquipmentFilters(params);
		const grouping = parseEquipmentGrouping(params.get('group'));
		return {
			view: parseEquipmentView(params.get('view')),
			grouping,
			sort: resolveSortForGrouping(parseEquipmentSort(params.get('sort')), grouping),
			approval: parsed.approval,
			available: parsed.available
		};
	}

	// Presentation state is local-first: clicks update the UI synchronously and
	// the URL mirrors them in the background. It resyncs from the URL on popstate
	// and on client-side navigations that land with different presentation params.
	const initialPresentation = untrack(readPresentationFromUrl);
	let view = $state(initialPresentation.view);
	let grouping = $state(initialPresentation.grouping);
	let sort = $state(initialPresentation.sort);
	let approvalPreference = $state(initialPresentation.approval);
	let approvalFilter = $derived(resolvedApprovalFilter(approvalPreference, cart.active, personal));
	let availableFilter = $state(initialPresentation.available);

	// Count in-flight presentation mirrors so afterNavigate can tell our own
	// background updates apart from navigations landing from elsewhere.
	let presentationMirrors = 0;
	function mirrorPresentation(promise: Promise<void>): void {
		presentationMirrors += 1;
		void promise.finally(() => {
			presentationMirrors -= 1;
		});
	}

	function setView(value: EquipmentView) {
		view = value;
		const normalizedSort = resolveSortForGrouping(sort, grouping);
		const modeDefault = resolvedApprovalFilter(null, cart.active, personal);
		mirrorPresentation(
			updateEquipmentUrl(
				(params) => {
					if (value === 'list') params.delete('view');
					else params.set('view', value);
					if (grouping === 'category') params.delete('group');
					else params.set('group', grouping);
					if (normalizedSort === 'name') params.delete('sort');
					else params.set('sort', normalizedSort);
					if (availableFilter) params.set('available', 'true');
					else params.delete('available');
					if (approvalFilter === modeDefault) params.delete('approval');
					else params.set('approval', approvalFilter);
				},
				{ shallow: true, replace: true }
			)
		);
	}

	function setGrouping(value: EquipmentGrouping) {
		// Sorting by the grouping dimension is redundant; drop an invalid sort to
		// the default and mirror both parameters together.
		const nextSort = resolveSortForGrouping(sort, value);
		grouping = value;
		sort = nextSort;
		mirrorPresentation(
			updateEquipmentUrl(
				(params) => {
					if (value === 'category') params.delete('group');
					else params.set('group', value);
					if (nextSort === 'name') params.delete('sort');
					else params.set('sort', nextSort);
				},
				{ shallow: true, replace: true }
			)
		);
	}

	function setSort(value: EquipmentSort) {
		const nextSort = resolveSortForGrouping(value, grouping);
		sort = nextSort;
		mirrorPresentation(
			updateEquipmentUrl(
				(params) => {
					if (nextSort === 'name') params.delete('sort');
					else params.set('sort', nextSort);
				},
				{ shallow: true, replace: true }
			)
		);
	}

	function setApproval(value: EquipmentApprovalFilter) {
		const modeDefault = resolvedApprovalFilter(null, cart.active, personal);
		approvalPreference = value === modeDefault ? null : value;
		mirrorPresentation(
			updateEquipmentUrl(
				(params) => {
					if (approvalPreference === null) params.delete('approval');
					else params.set('approval', value);
				},
				{ shallow: true, replace: true }
			)
		);
	}

	function toggleAvailable() {
		availableFilter = !availableFilter;
		mirrorPresentation(
			updateEquipmentUrl(
				(params) => {
					if (availableFilter) params.set('available', 'true');
					else params.delete('available');
				},
				{ shallow: true, replace: true }
			)
		);
	}

	function resetPresentationFilters() {
		// Keep view/grouping/sort; only the approval and availability filters are
		// reset by the filter panel's Clear action.
		approvalPreference = null;
		availableFilter = false;
	}

	function presentationMatches(state: PresentationState): boolean {
		return (
			view === state.view &&
			grouping === state.grouping &&
			sort === state.sort &&
			approvalPreference === state.approval &&
			availableFilter === state.available
		);
	}

	function syncPresentationFromUrl(state: PresentationState = readPresentationFromUrl()): void {
		view = state.view;
		grouping = state.grouping;
		sort = state.sort;
		approvalPreference = state.approval;
		availableFilter = state.available;
	}

	afterNavigate((navigation) => {
		if (navigation.type === 'popstate') {
			syncPresentationFromUrl();
			return;
		}
		// Our own mirrors land with a matching URL, and a newer mirror may still be
		// in flight; skip those so an older queued URL cannot flicker the UI back.
		if (presentationMirrors > 0) return;
		const fromUrl = readPresentationFromUrl();
		if (!presentationMatches(fromUrl)) syncPresentationFromUrl(fromUrl);
	});

	let availabilityDate = $derived(data.availabilityDate);

	// Manage mode is the 'manage' view (URL ?view=manage), list-based, managers only.
	let activeView = $derived<EquipmentView>(view === 'manage' && !isManager ? 'list' : view);
	let managerMode = $derived(activeView === 'manage');
	let selectedArticles = $state<Set<string>>(new Set());
	/** Grid details are rendered inline as a full-width grid item. */
	let expandedGridKey = $state<string | null>(null);
	let bulkStatus = $state('');
	let bulkLocationId = $state('');
	let bulkApproval = $state('');
	let bulkComment = $state('');
	let bulkLoading = $state(false);
	let bulkMessage = $state('');
	let bulkConflicts = $state<ArchiveConflict[]>([]);

	let selectedCount = $derived(selectedArticles.size);

	// Packages the user may see; null when the list could not be loaded.
	let packages = $derived(data.packages ?? []);
	// Only ids that match a visible package take part in filtering.
	let activePackages = $derived(selectedPackages(data.filters.packageIds, packages));
	/** The URL asks for a package filter that cannot be applied. */
	let packageFilterIgnored = $derived(
		data.filters.packageIds.length > 0 && activePackages.length === 0
	);
	let articles = $derived(filterArticlesByPackages(data.articles, activePackages));

	let groups = $derived(buildGroups(articles, availabilityDate));

	let hasQuantityGroupSelected = $derived(
		groups.some(
			(group) =>
				!group.individuallyTracked &&
				group.articles.length > 0 &&
				group.articles.every((article) => selectedArticles.has(article.id))
		)
	);

	let filteredGroups = $derived.by(() => {
		let visible = groups.filter((group) =>
			approvalMatches(group.approvalLevel, approvalFilter, access)
		);
		if (availableFilter) {
			// In booking mode the cart dates decide availability. Until that data
			// has loaded, fall back to the inventory count instead of treating the
			// empty map as "nothing available" and hiding the whole list.
			visible = visible.filter((group) =>
				cart.active && cartAvailabilityReady
					? (availabilityMap.get(group.key) ?? 0) > 0 ||
						(cartCountMap.get(bookedKey(group)) ?? 0) > 0
					: group.availableCount > 0
			);
		}
		return sortGroups(visible, sort, access);
	});

	let sections = $derived(sectionGroups(filteredGroups, grouping));
	let visibleArticleCount = $derived(
		filteredGroups.reduce((sum, group) => sum + group.articles.length, 0)
	);

	// Close the grid panel when its group is filtered out or the view changes.
	$effect(() => {
		if (expandedGridKey === null) return;
		if (
			view !== 'grid' ||
			!filteredGroups.some((group) => group.key === expandedGridKey)
		) {
			expandedGridKey = null;
		}
	});

	async function toggleGridExpanded(key: string, detailsId: string) {
		const opening = expandedGridKey !== key;
		expandedGridKey = opening ? key : null;
		await tick();
		if (opening) document.getElementById(`${detailsId}-close`)?.focus();
		else document.getElementById(`${detailsId}-toggle`)?.focus();
	}

	async function closeGridPanel(detailsId: string) {
		expandedGridKey = null;
		await tick();
		document.getElementById(`${detailsId}-toggle`)?.focus();
	}

	let exportFileBase = $derived.by(() => {
		const selectedCategories = data.filters.categoryIds
			.map((id) => data.categories.find((category) => category.id === id)?.name)
			.filter((name): name is string => Boolean(name));
		const selectedLocations = data.filters.locationIds
			.map((id) => data.locations.find((location) => location.id === id)?.name)
			.filter((name): name is string => Boolean(name));
		const scope = [
			...selectedCategories,
			...selectedLocations,
			...activePackages.map((pkg) => pkg.name)
		];
		const datePart =
			cart.active && cartBookingDates
				? `${cartBookingDates.start} - ${cartBookingDates.end}`
				: availabilityDate;
		return sanitizeFileName(
			[page.data.user?.group_name, m.page_browse_heading(), scope.join(', '), datePart]
				.filter((part): part is string => Boolean(part))
				.join(' - ')
		);
	});

	$effect(() => {
		if (!browser) return;
		const previous = document.title;
		document.title = exportFileBase;
		return () => {
			document.title = previous;
		};
	});

	let filterSummary = $derived.by(() => {
		const categoryText =
			data.filters.categoryIds.length > 0
				? data.filters.categoryIds
						.map((id) => data.categories.find((category) => category.id === id)?.name)
						.filter((name): name is string => Boolean(name))
						.join(', ')
				: m.availability_all_categories();
		const locationText =
			data.filters.locationIds.length > 0
				? data.filters.locationIds
						.map((id) => data.locations.find((location) => location.id === id)?.name)
						.filter((name): name is string => Boolean(name))
						.join(', ')
				: m.availability_all_locations();
		const packageText =
			activePackages.length > 0
				? activePackages.map((pkg) => pkg.name).join(', ')
				: m.page_browse_filter_all_packages();
		const statusText =
			data.filters.statuses.length === EQUIPMENT_STATUSES.length
				? m.page_browse_filter_all()
				: data.filters.statuses
						.map((status) => msg(`article_status_${status}`) ?? status)
						.join(', ');
		const approvalText =
			approvalFilter === 'all'
				? m.page_browse_filter_all()
				: approvalFilter === 'preapproved'
					? m.page_browse_approval_preapproved()
					: m.page_browse_approval_requires();

		const parts = [
			`${m.page_browse_filter_categories()}: ${categoryText}`,
			`${m.page_browse_filter_locations()}: ${locationText}`
		];
		if (packages.length > 0) parts.push(`${m.page_browse_filter_packages()}: ${packageText}`);
		parts.push(
			`${m.page_browse_filter_status()}: ${statusText}`,
			`${m.page_browse_filter_approval()}: ${approvalText}`
		);
		if (availableFilter) {
			parts.push(
				cart.active
					? m.page_browse_filter_only_available_booking()
					: m.page_browse_filter_only_available()
			);
		}
		if (data.filters.search) {
			parts.push(m.page_browse_filter_search_summary({ query: data.filters.search }));
		}
		return parts.join(' · ');
	});

	function formatCsvDate(value: string | null): string {
		return value ? value.slice(0, 10) : '';
	}

	function exportCsv() {
		const rows = [
			[
				m.page_browse_csv_name(),
				m.page_browse_csv_common_name(),
				m.page_browse_csv_category(),
				m.page_browse_csv_location(),
				m.page_browse_csv_place(),
				m.page_browse_csv_status(),
				m.page_browse_csv_approval(),
				m.page_browse_csv_expected(),
				m.page_browse_csv_booking_team(),
				m.page_browse_csv_booking_end(),
				m.page_browse_csv_description()
			],
			...filteredGroups.flatMap((group) =>
				group.articles.map((article) => [
					article.commercial_name,
					article.common_name,
					article.category_name,
					article.location_name,
					article.place,
					msg(`article_status_${article.status}`) ?? article.status,
					msg(`article_approval_${article.approval_level}`) ?? article.approval_level,
					formatCsvDate(article.expected_available_date),
					article.current_booking_team_name ?? '',
					formatCsvDate(article.current_booking_end_date),
					article.description
				])
			)
		];
		downloadTextFile(`${exportFileBase}.csv`, toCsv(rows), 'text/csv;charset=utf-8');
	}

	onMount(() => {
		resetEquipmentUrlQueue();
	});

	beforeNavigate((navigation) => {
		if (navigation.type === 'goto' && navigation.to?.url.pathname === '/browse') return;
		resetEquipmentUrlQueue();
	});

	// Cart mode
	let cartBookingDates = $state<{ start: string; end: string; teamName: string | null } | null>(null);
	let availabilityMap = $state<Map<string, number>>(new Map());
	let cartCountMap = $state<Map<string, number>>(new Map());
	let cartArticleIds = $state<Set<string>>(new Set());

	function heldArticleIds(items: BookingItem[]): Set<string> {
		return new Set(items.filter((i) => i.pickup_status !== 'not_picked_up').map((i) => i.article_id));
	}

	/** The key cartCountMap uses; availability and equipment groups go by name. */
	const bookedKey = (group: EquipmentGroup) =>
		groupKey({ commercial_name: group.commercialName, location_id: group.locationId });
	/** The availability map above belongs to the active cart's dates. */
	let cartAvailabilityReady = $state(false);
	let addingToCart = $state<string | null>(null);
	let removingFromCart = $state<string | null>(null);
	let reportingArticle = $state<{
		id: string;
		name: string;
		isQuantityTracked?: boolean;
		groupTotal?: number;
	} | null>(null);
	let reportedMessage = $state('');

	const api = createApiClient();

	async function refreshCartMode(start: string, end: string) {
		const bookingId = cart.id;
		if (!bookingId) return;
		const [available, { items }] = await Promise.all([
			api.checkAvailability(start, end),
			api.getBooking(bookingId)
		]);
		// The cart may have been cleared or replaced while the requests were in
		// flight; never write the old cart's counts into the new view.
		if (cart.id !== bookingId) return;
		const availability = new Map<string, number>();
		for (const group of available) {
			availability.set(`${group.commercial_name}||${group.location_name}`, group.available_count);
		}
		availabilityMap = availability;
		cartAvailabilityReady = true;

		cartCountMap = inBookingCounts(items);
		cartArticleIds = heldArticleIds(items);
	}

	$effect(() => {
		if (!cart.active || !cart.id) {
			cartBookingDates = null;
			availabilityMap = new Map();
			cartCountMap = new Map();
			cartArticleIds = new Set();
			cartAvailabilityReady = false;
			return;
		}
		const id = cart.id;
		let cancelled = false;
		// Drop the previous cart's data so a cart switch cannot briefly show the
		// old dates, counts or availability.
		cartBookingDates = null;
		availabilityMap = new Map();
		cartCountMap = new Map();
		cartArticleIds = new Set();
		cartAvailabilityReady = false;
		api
			.getBooking(id)
			.then(({ booking, items }) => {
				if (cancelled) return;
				cartBookingDates = {
					start: booking.start_date,
					end: booking.end_date,
					teamName: booking.team_name
				};
				cartCountMap = inBookingCounts(items);
				cartArticleIds = heldArticleIds(items);
				return api.checkAvailability(booking.start_date, booking.end_date);
			})
			.then((available: AvailabilityGroup[] | undefined) => {
				if (cancelled || !available) return;
				const availability = new Map<string, number>();
				for (const group of available) {
					availability.set(
						`${group.commercial_name}||${group.location_name}`,
						group.available_count
					);
				}
				availabilityMap = availability;
				cartAvailabilityReady = true;
			})
			.catch(() => {
				if (cancelled) return;
				cartBookingDates = null;
				availabilityMap = new Map();
				cartCountMap = new Map();
				cartArticleIds = new Set();
				cartAvailabilityReady = false;
			});

		return () => {
			cancelled = true;
		};
	});

	async function addToCart(commercialName: string, locationName: string, groupKey: string) {
		if (!cart.id || !cartBookingDates) return;
		addingToCart = groupKey;
		try {
			await api.addBookingItems(cart.id, commercialName, 1, locationName);
			await refreshCartMode(cartBookingDates.start, cartBookingDates.end);
			cart.refresh();
		} catch {
			// FloatingCart shows the error state.
		}
		addingToCart = null;
	}

	async function removeFromCart(commercialName: string, locationName: string, groupKey: string) {
		if (!cart.id || !cartBookingDates) return;
		removingFromCart = groupKey;
		try {
			const { items } = await api.getBooking(cart.id);
			const itemsInGroup = items.filter(
				(item) =>
					productName(item) === commercialName && item.location_name === locationName
			);

			if (itemsInGroup.length > 0) {
				// Remove low-priority items first so the best units stay in the cart.
				itemsInGroup.sort(
					(a, b) =>
						articleRemovalPriority(a.article_status) -
						articleRemovalPriority(b.article_status)
				);
				await api.removeBookingItem(cart.id, itemsInGroup[0].id);
				await refreshCartMode(cartBookingDates.start, cartBookingDates.end);
				cart.refresh();
			}
		} catch {
			// Error handled by the API client.
		}
		removingFromCart = null;
	}

	function toggleSelectArticle(id: string) {
		const next = new Set(selectedArticles);
		if (next.has(id)) next.delete(id);
		else next.add(id);
		selectedArticles = next;
	}

	function toggleSelectGroup(group: EquipmentGroup) {
		const ids = group.articles.map((article) => article.id);
		const allSelected = ids.every((id) => selectedArticles.has(id));
		const next = new Set(selectedArticles);
		for (const id of ids) {
			if (allSelected) next.delete(id);
			else next.add(id);
		}
		// Quantity-tracked groups cannot be archived in bulk; drop a value the
		// now-hidden archive option may have left behind.
		if (!allSelected && !group.individuallyTracked && bulkStatus === 'archived') {
			bulkStatus = '';
		}
		selectedArticles = next;
	}

	function isGroupSelected(group: EquipmentGroup): boolean {
		return (
			group.articles.length > 0 &&
			group.articles.every((article) => selectedArticles.has(article.id))
		);
	}

	async function executeBulkAction() {
		if (selectedCount === 0) return;
		const action = bulkStatus || bulkLocationId || bulkApproval;
		if (!action) return;
		// The archive option is hidden for quantity-tracked groups; guard against a
		// previously selected value surviving a selection change.
		if (bulkStatus === 'archived' && hasQuantityGroupSelected) return;
		bulkLoading = true;
		bulkMessage = '';
		bulkConflicts = [];
		try {
			const payload: {
				article_ids: string[];
				status?: string;
				location_id?: string;
				approval_level?: string;
				comment?: string;
			} = {
				article_ids: [...selectedArticles]
			};
			if (bulkStatus) payload.status = bulkStatus;
			if (bulkLocationId) payload.location_id = bulkLocationId;
			if (bulkApproval) payload.approval_level = bulkApproval;
			if (bulkComment.trim()) payload.comment = bulkComment.trim();
			const result = await api.bulkUpdateArticles(payload);
			if (result.conflicts.length > 0) {
				bulkConflicts = result.conflicts;
				bulkMessage = `${result.conflicts.length} ${m.page_browse_bulk_conflicts()}`;
			} else {
				bulkMessage = m.page_browse_bulk_updated({ count: String(result.updated) });
				selectedArticles = new Set();
				bulkStatus = '';
				bulkLocationId = '';
				bulkApproval = '';
				bulkComment = '';
				// Re-run the server load without dropping the URL-backed view state
				// so the success message stays visible.
				try {
					await refreshAll();
				} catch {
					// Keep the success message; the next navigation will reload data.
				}
			}
		} catch (error) {
			bulkMessage = translateError(error);
		} finally {
			bulkLoading = false;
		}
	}

	function handleReported() {
		reportingArticle = null;
		reportedMessage = m.page_browse_issue_reported();
		setTimeout(() => (reportedMessage = ''), 4000);
	}
</script>

{#if cart.active && cartBookingDates}
	<div class="sticky top-14 z-10 flex items-center gap-2 px-4 py-2 bg-blue-50 border-b border-blue-200 text-sm print:hidden">
		<a href="/book?id={cart.id}" class="flex-1 text-blue-800 font-medium hover:underline">
			{m.page_browse_booking_banner({
				start: cartBookingDates.start,
				end: cartBookingDates.end
			})}
			{#if cartBookingDates.teamName}· {cartBookingDates.teamName}{/if}
		</a>
		<button
			type="button"
			onclick={() => cart.clear()}
			class="text-blue-600 hover:text-blue-800 text-lg leading-none"
			aria-label={m.page_browse_disable_booking_aria()}
		>
			×
		</button>
	</div>
{/if}

<div class="max-w-4xl mx-auto p-4 print:hidden">
	<div class="flex items-center justify-between mb-4">
		<h1 class="text-heading-sm font-bold">
			{m.page_browse_heading()}
			<span class="text-sm font-normal text-neutral-500">({filteredGroups.length})</span>
		</h1>
		{#if !cart.active && showBook}
			<scout-button type="link" href="/book" variant="primary">{m.page_browse_btn_book()}</scout-button>
		{/if}
	</div>

	<EquipmentFilters
		categories={data.categories}
		locations={data.locations}
		{packages}
		filters={data.filters}
		today={data.today}
		cartActive={cart.active}
		{grouping}
		{sort}
		approval={approvalFilter}
		available={availableFilter}
		canShowArchived={isManager}
		showArchived={urlFilters.showArchived}
		onGroupingChange={setGrouping}
		onSortChange={setSort}
		onApprovalChange={setApproval}
		onToggleAvailable={toggleAvailable}
		onFiltersCleared={resetPresentationFilters}
	/>

	<div class="mb-3 flex flex-wrap items-center justify-between gap-2">
		<p class="text-sm text-neutral-600">
			{visibleArticleCount}
			{m.page_browse_articles_in()}
			{filteredGroups.length}
			{m.page_browse_groups()}
		</p>
		<EquipmentViewToggle
			view={activeView}
			allowManage={isManager}
			{grouping}
			{sort}
			approval={approvalFilter}
			available={availableFilter}
			cartActive={cart.active}
			{personal}
			onViewChange={setView}
		/>
	</div>

	{#if managerMode}
		<div class="flex flex-wrap items-center gap-3 mb-4">
			<a
				href="/articles/new"
				class="text-sm bg-blue-600 text-white px-3 py-1.5 rounded hover:bg-blue-700"
			>
				{m.page_browse_btn_create()}
			</a>
		</div>
		{#if selectedCount > 0}
			{@const activeAction = bulkStatus ? 'status' : bulkLocationId ? 'location' : bulkApproval ? 'approval' : null}
			<div class="flex flex-wrap items-center gap-2 mb-4 p-3 bg-blue-50 border border-blue-200 rounded text-sm">
				<span class="font-medium">{selectedCount} {m.page_browse_selected()}</span>
				{#if !activeAction || activeAction === 'status'}
					<select bind:value={bulkStatus} class="border rounded px-2 py-1 text-xs">
						<option value="">{m.page_browse_change_status()}</option>
						<option value="ok">OK</option>
						<option value="under_repair">{m.article_status_under_repair()}</option>
						<option value="lost">{m.article_status_lost()}</option>
						{#if !hasQuantityGroupSelected}
							<option value="archived">{m.page_browse_action_archive()}</option>
						{/if}
					</select>
				{/if}
				{#if !activeAction || activeAction === 'location'}
					<select bind:value={bulkLocationId} class="border rounded px-2 py-1 text-xs">
						<option value="">{m.page_browse_action_move()}</option>
						{#each data.locations as location (location.id)}
							<option value={location.id}>{location.name}</option>
						{/each}
					</select>
				{/if}
				{#if !activeAction || activeAction === 'approval'}
					<select bind:value={bulkApproval} class="border rounded px-2 py-1 text-xs">
						<option value="">{m.page_browse_action_approval()}</option>
						<option value="none">{m.article_approval_none()}</option>
						<option value="low">{m.article_approval_low()}</option>
						<option value="high">{m.article_approval_high()}</option>
					</select>
				{/if}
				{#if activeAction}
					<input
						type="text"
						bind:value={bulkComment}
						placeholder={m.page_browse_comment_placeholder()}
						class="border rounded px-2 py-1 text-xs flex-1 min-w-32"
					/>
				{/if}
				{#if activeAction}
					<button
						type="button"
						onclick={executeBulkAction}
						disabled={bulkLoading}
						class="text-xs bg-blue-600 text-white px-3 py-1 rounded hover:bg-blue-700 disabled:opacity-50"
					>
						{bulkLoading ? '...' : m.page_browse_btn_execute()}
					</button>
					<button
						type="button"
						onclick={() => {
							bulkStatus = '';
							bulkLocationId = '';
							bulkApproval = '';
							bulkComment = '';
						}}
						class="text-xs text-neutral-500 underline"
					>
						{m.page_browse_btn_undo_selection()}
					</button>
				{/if}
				<button
					type="button"
					onclick={() => {
						selectedArticles = new Set();
						bulkStatus = '';
						bulkLocationId = '';
						bulkApproval = '';
						bulkComment = '';
					}}
					class="text-xs text-neutral-500 underline"
				>
					{m.page_browse_btn_deselect()}
				</button>
				{#if hasQuantityGroupSelected && !activeAction}
					<span class="text-xs text-neutral-500">{m.page_browse_archive_hint()}</span>
				{/if}
			</div>
		{/if}
	{/if}

	{#if bulkMessage}
		<div class="bg-amber-50 border border-amber-200 rounded p-3 mb-4 text-amber-800 text-sm">
			{bulkMessage}
			{#if bulkConflicts.length > 0}
				<ArchiveConflicts conflicts={bulkConflicts} />
			{/if}
		</div>
	{/if}

	{#if reportedMessage}
		<div class="bg-green-50 border border-green-200 rounded p-3 mb-4 text-green-800 text-sm">
			{reportedMessage}
		</div>
	{/if}

	{#if packageFilterIgnored}
		<p class="mb-3 rounded border border-amber-200 bg-amber-50 p-3 text-sm text-amber-800" role="status">
			{data.packages === null
				? m.page_browse_package_filter_unavailable()
				: m.page_browse_package_filter_unknown()}
		</p>
	{/if}

	{#if filteredGroups.length === 0}
		<p class="rounded border border-dashed border-neutral-300 p-6 text-center text-sm text-neutral-500">
			{m.page_browse_empty_filters()}
		</p>
	{:else}
		<div class="space-y-5">
			{#each sections as section (section.key)}
				{#if section.label}
					<h2 class="mb-2 text-sm font-medium text-neutral-500">{section.label}</h2>
				{/if}
				{#if activeView === 'grid'}
					<div class="grid grid-flow-row-dense grid-cols-2 gap-2 sm:grid-cols-3 sm:gap-3 lg:grid-cols-4">
						{#each section.groups as group (group.key)}
							{@const detailsId = `equipment-details-${group.representativeId}`}
							<EquipmentGroupCard
								{group}
								view={activeView}
								{grouping}
								cartActive={cart.active}
								cartAvailable={availabilityMap.get(group.key) ?? 0}
								inCart={cartCountMap.get(bookedKey(group)) ?? 0}
								{cartArticleIds}
								adding={addingToCart === group.key}
								removing={removingFromCart === group.key}
								{managerMode}
								{isManager}
								{access}
								{selectedArticles}
								isGroupSelected={isGroupSelected(group)}
								gridExpanded={expandedGridKey === group.key}
								{detailsId}
								onToggleExpanded={() => toggleGridExpanded(group.key, detailsId)}
								onToggleSelectGroup={() => toggleSelectGroup(group)}
								onToggleSelectArticle={toggleSelectArticle}
								onAddToCart={() => addToCart(group.commercialName, group.locationName, group.key)}
								onRemoveFromCart={() => removeFromCart(group.commercialName, group.locationName, group.key)}
								onReport={(article) => (reportingArticle = article)}
							/>
							{#if expandedGridKey === group.key}
								<div id={detailsId} class="col-span-full overflow-hidden rounded border bg-white">
									<div class="flex items-start justify-between gap-3 border-b px-4 py-2">
										<h3 class="min-w-0 truncate text-sm font-semibold">
											{group.commercialName}
										</h3>
										<button
											id={`${detailsId}-close`}
											type="button"
											onclick={() => closeGridPanel(detailsId)}
											class="flex h-8 w-8 shrink-0 items-center justify-center rounded text-lg leading-none text-neutral-500 hover:bg-neutral-100 hover:text-neutral-700"
											aria-label={m.btn_close()}
										>
											×
										</button>
									</div>
									<div class="bg-neutral-50 px-4 py-2">
										<EquipmentGroupDetails
											{group}
											showImage={true}
											skipFirstImage={true}
											showMetadata={true}
											cartActive={cart.active}
											cartAvailable={availabilityMap.get(group.key) ?? 0}
											inCart={cartCountMap.get(bookedKey(group)) ?? 0}
											{cartArticleIds}
											{access}
											{managerMode}
											{isManager}
											{selectedArticles}
											onToggleSelectArticle={toggleSelectArticle}
											onReport={(article) => (reportingArticle = article)}
										/>
									</div>
								</div>
							{/if}
						{/each}
					</div>
				{:else}
					<div class="space-y-1">
						{#each section.groups as group (group.key)}
							<EquipmentGroupCard
								{group}
								view={activeView}
								{grouping}
								cartActive={cart.active}
								cartAvailable={availabilityMap.get(group.key) ?? 0}
								inCart={cartCountMap.get(bookedKey(group)) ?? 0}
								{cartArticleIds}
								adding={addingToCart === group.key}
								removing={removingFromCart === group.key}
								{managerMode}
								{isManager}
								{access}
								{selectedArticles}
								isGroupSelected={isGroupSelected(group)}
								onToggleSelectGroup={() => toggleSelectGroup(group)}
								onToggleSelectArticle={toggleSelectArticle}
								onAddToCart={() => addToCart(group.commercialName, group.locationName, group.key)}
								onRemoveFromCart={() => removeFromCart(group.commercialName, group.locationName, group.key)}
								onReport={(article) => (reportingArticle = article)}
							/>
						{/each}
					</div>
				{/if}
			{/each}
		</div>
	{/if}

	<div class="mt-6 flex flex-wrap gap-2 border-t border-neutral-200 pt-4 print:hidden">
		<button
			type="button"
			onclick={() => window.print()}
			class="rounded border border-neutral-300 px-3 py-2 text-sm text-neutral-600 hover:bg-neutral-50"
		>
			{m.page_browse_btn_print()}
		</button>
		<button
			type="button"
			onclick={exportCsv}
			class="rounded border border-neutral-300 px-3 py-2 text-sm text-neutral-600 hover:bg-neutral-50"
		>
			{m.page_browse_btn_export_csv()}
		</button>
	</div>
</div>

<EquipmentPrintList
	{sections}
	groupName={page.data.user?.group_name ?? ''}
	availabilityDate={availabilityDate}
	cartActive={cart.active}
	cartStart={cartBookingDates?.start ?? null}
	cartEnd={cartBookingDates?.end ?? null}
	cartAvailability={availabilityMap}
	{filterSummary}
	{access}
/>

{#if reportingArticle}
	<ReportIssueSheet
		articleId={reportingArticle.id}
		articleName={reportingArticle.name}
		open={true}
		isQuantityTracked={reportingArticle.isQuantityTracked ?? false}
		groupTotal={reportingArticle.groupTotal ?? 0}
		onReported={handleReported}
		onClose={() => (reportingArticle = null)}
	/>
{/if}
