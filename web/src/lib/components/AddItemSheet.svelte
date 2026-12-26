
<script lang="ts">
	import { createApiClient, type AvailabilityGroup, type Category } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { groupKey } from '#lib/catalog.ts';
	import CatalogSearchList from './CatalogSearchList.svelte';
	import QuantityStepper from './QuantityStepper.svelte';

	interface Props {
		bookingId: string;
		startDate: string;
		endDate: string;
		onAdded: () => Promise<void>;
		onClose: () => void;
	}

	let { bookingId, startDate, endDate, onAdded, onClose }: Props = $props();

	const api = createApiClient();

	let allGroups = $state<AvailabilityGroup[]>([]);
	let categories = $state<Category[]>([]);
	let loading = $state(false);
	let error = $state('');
	let quantities = $state<Record<string, number>>({});
	let adding = $state(false);

	function isDisabled(g: AvailabilityGroup): boolean {
		return g.approval_level !== 'none' || (g.available_count + g.reported_usable_count) === 0;
	}

	function disabledReason(g: AvailabilityGroup): string {
		if (g.approval_level !== 'none') return 'approval';
		if ((g.available_count + g.reported_usable_count) === 0) return 'unavailable';
		return '';
	}

	async function loadAll() {
		loading = true;
		error = '';
		try {
			allGroups = await api.checkAvailability(startDate, endDate);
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

	async function addItem(group: AvailabilityGroup) {
		if (isDisabled(group)) return;
		const key = groupKey(group);
		const qty = quantities[key] ?? 1;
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
			groups={allGroups}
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

{#snippet row(group: AvailabilityGroup)}
	{@const key = groupKey(group)}
	{@const qty = quantities[key] ?? 1}
	{@const disabled = isDisabled(group)}
	{@const reason = disabledReason(group)}
	<div class="border rounded p-3 flex items-center gap-3" class:opacity-50={disabled}>
		<div class="flex-1 min-w-0">
			<div class="font-medium text-sm">{group.commercial_name}</div>
			<div class="text-xs text-neutral-500">{group.location_name}</div>
			{#if reason}
				<div class="text-xs text-orange-600 mt-0.5">
					{reason === 'approval' ? m.report_issue_requires_approval() : m.report_issue_unavailable()}
					{#if reason === 'approval'}
						— <a href="/browse" class="underline">{m.add_item_create_booking_link()}</a>
					{:else}
						— <a href="/browse" class="underline">{m.add_item_change_date_link()}</a>
					{/if}
				</div>
			{/if}
		</div>
		{#if !disabled}
			<QuantityStepper value={qty} onChange={(v) => quantities[key] = v} />
			<button
				onclick={() => addItem(group)}
				disabled={adding}
				class="text-xs bg-blue-700 text-white px-3 py-1.5 rounded disabled:opacity-50"
			>{m.btn_add()}</button>
		{/if}
	</div>
{/snippet}
