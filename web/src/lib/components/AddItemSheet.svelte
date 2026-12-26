
<script lang="ts">
	import { createApiClient, type BookingItem, type Category } from '#lib/api/client.ts';
	import { productName } from '#lib/articles.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { groupKey, inBookingCounts } from '#lib/catalog.ts';
	import CatalogSearchList from './CatalogSearchList.svelte';
	import QuantityStepper from './QuantityStepper.svelte';

	interface Props {
		bookingId: string;
		startDate: string;
		endDate: string;
		/** The booking's current items. */
		items: BookingItem[];
		onAdded: () => Promise<void>;
		onClose: () => void;
	}

	let { bookingId, startDate, endDate, items, onAdded, onClose }: Props = $props();

	const api = createApiClient();

	/** A product group as this booking sees it. */
	interface Group {
		commercial_name: string;
		location_id: string;
		location_name: string;
		category_name: string;
		approval_level: string;
	}

	let allGroups = $state<Group[]>([]);
	// Articles that can still be added to this booking, per group.
	let freeCounts = $state(new Map<string, number>());
	let categories = $state<Category[]>([]);
	let loading = $state(false);
	let error = $state('');
	let quantities = $state<Record<string, number>>({});
	let adding = $state(false);

	let booked = $derived(inBookingCounts(items));

	// A group whose every free article is in this booking is missing from the
	// availability list, so it is added back from the booking's items.
	let groups = $derived.by(() => {
		const byKey = new Map(allGroups.map((g) => [groupKey(g), g]));
		for (const item of items) {
			if (item.pickup_status === 'not_picked_up') continue;
			const group: Group = { ...item, commercial_name: productName(item) };
			if (!byKey.has(groupKey(group))) byKey.set(groupKey(group), group);
		}
		return [...byKey.values()].sort((a, b) => a.commercial_name.localeCompare(b.commercial_name, 'sv'));
	});

	function freeCount(g: Group): number {
		return freeCounts.get(groupKey(g)) ?? 0;
	}

	function isDisabled(g: Group): boolean {
		return g.approval_level !== 'none' || freeCount(g) === 0;
	}

	async function loadAll() {
		loading = true;
		error = '';
		try {
			const [availability, free] = await Promise.all([
				api.checkAvailability(startDate, endDate),
				api.listAvailableArticles(startDate, endDate, { exclude_booking_id: bookingId })
			]);
			const counts = new Map<string, number>();
			for (const article of free) {
				const key = groupKey({ commercial_name: productName(article), location_id: article.location_id });
				counts.set(key, (counts.get(key) ?? 0) + 1);
			}
			freeCounts = counts;
			allGroups = availability;
		} catch (e) {
			error = translateError(e);
		} finally {
			loading = false;
		}
	}

	async function loadCategories() {
		try {
			categories = await api.listCategories();
		} catch {
			categories = [];
		}
	}

	loadAll();
	loadCategories();

	async function addItem(group: Group) {
		if (isDisabled(group)) return;
		const key = groupKey(group);
		const qty = Math.min(quantities[key] ?? 1, freeCount(group));
		if (qty < 1) return;
		adding = true;
		error = '';
		try {
			await api.addBookingItems(bookingId, group.commercial_name, qty, group.location_name, true);
			await onAdded();
		} catch (e) {
			error = translateError(e);
			adding = false;
		}
	}
</script>

<div class="fixed inset-0 z-50 flex items-start justify-center pt-12 px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={onClose} aria-label={m.btn_close()}></button>
	<div class="relative bg-white rounded-2xl w-full max-w-lg max-h-[80vh] flex flex-col shadow-xl">
		<div class="flex items-center justify-between px-4 pt-4 pb-2 border-b">
			<h2 class="font-semibold text-base">{m.add_item_title()}</h2>
			<button onclick={onClose} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none">×</button>
		</div>

		<CatalogSearchList
			{groups}
			{categories}
			{loading}
			{error}
			placeholder={m.add_item_search_placeholder()}
			emptyHint={m.add_item_empty_hint()}
			noResults={m.add_item_no_results()}
			{row}
		/>
	</div>
</div>

{#snippet row(group: Group)}
	{@const key = groupKey(group)}
	{@const free = freeCount(group)}
	{@const inThis = booked.get(key) ?? 0}
	{@const disabled = isDisabled(group)}
	<div class="border rounded p-3 flex items-center gap-3">
		<div class="flex-1 min-w-0">
			<div class:opacity-50={disabled}>
				<div class="font-medium text-sm">{group.commercial_name}</div>
				<div class="text-xs text-neutral-500">{group.location_name}</div>
			</div>
			{#if inThis > 0}
				<div class="text-xs font-medium text-blue-700 mt-0.5">{m.booking_already_count({ count: String(inThis) })}</div>
			{/if}
			{#if group.approval_level !== 'none'}
				<div class="text-xs text-orange-600 mt-0.5">
					{m.report_issue_requires_approval()}
					— <a href="/browse" class="underline">{m.add_item_create_booking_link()}</a>
				</div>
			{:else if free === 0 && inThis > 0}
				<div class="text-xs text-neutral-500 mt-0.5">{m.booking_no_more_free()}</div>
			{:else if free === 0}
				<div class="text-xs text-orange-600 mt-0.5">
					{m.report_issue_unavailable()}
					— <a href="/browse" class="underline">{m.add_item_change_date_link()}</a>
				</div>
			{/if}
		</div>
		{#if !disabled}
			<QuantityStepper value={Math.min(quantities[key] ?? 1, free)} max={free} onChange={(v) => quantities[key] = v} />
			<button
				onclick={() => addItem(group)}
				disabled={adding}
				class="text-xs bg-blue-700 text-white px-3 py-1.5 rounded disabled:opacity-50"
			>{m.btn_add()}</button>
		{/if}
	</div>
{/snippet}
