<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import {
		ApiError,
		createApiClient,
		type ApplyPackageResult,
		type EquipmentPackage,
		type PackageItem
	} from '#lib/api/client.ts';
	import { productName } from '#lib/articles.ts';
	import { groupKey, inBookingCounts } from '#lib/catalog.ts';
	import { translateError } from '#lib/errors.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageBrowser from './PackageBrowser.svelte';
	import PackageDetail from './PackageDetail.svelte';
	import QuantityStepper from './QuantityStepper.svelte';

	interface Props {
		bookingId: string;
		/** Set when filling from the pickup list, so the booking is not reopened. */
		duringPickup?: boolean;
		onApplied: (result: ApplyPackageResult, pkg: EquipmentPackage) => Promise<void>;
		onClose: () => void;
	}

	let { bookingId, duringPickup = false, onApplied, onClose }: Props = $props();

	const api = createApiClient();

	let packages = $state<EquipmentPackage[]>([]);
	let loading = $state(true);
	let error = $state('');
	let selectedId = $state<string | null>(null);
	let applying = $state(false);

	let selected = $derived(packages.find((p) => p.id === selectedId) ?? null);

	// What can still be added for the booking's saved dates.
	let available = $state<Awaited<ReturnType<typeof api.listAvailableArticles>>>([]);
	let inBooking = $state(new Map<string, number>());
	let pickedUp = $state(false);
	// The caller's changes to the open package, per line id.
	let ticked = $state<Record<string, boolean>>({});
	let quantities = $state<Record<string, number>>({});

	// One entry per line of the open package. The server enforces the same rules.
	let choices = $derived((selected?.items ?? []).map(toChoice));
	let chosen = $derived(choices.filter((c) => c.checked));
	let allCovered = $derived(choices.length > 0 && choices.every((c) => c.covered));

	function toChoice(item: PackageItem) {
		const inLine = available.filter(
			(a) => a.location_id === item.location_id && productName(a) === item.commercial_name
		);
		// A picked-up booking takes nothing that needs approval.
		const free = pickedUp ? inLine.filter((a) => a.approval_level === 'none').length : inLine.length;
		const max = Math.min(free, 999);
		const booked = inBooking.get(groupKey(item)) ?? 0;
		const shortfall = Math.max(item.quantity - booked, 0);
		const covered = shortfall === 0;
		// A covered line can still be ticked, to add more than the kit holds.
		const wanted = shortfall || 1;
		return {
			item,
			free,
			max,
			booked,
			covered,
			short: free < shortfall,
			needsApproval: !covered && free < shortfall && free < inLine.length,
			checked: max > 0 && (ticked[item.id] ?? !covered),
			quantity: Math.max(1, Math.min(quantities[item.id] ?? wanted, max))
		};
	}

	let dialogEl = $state<HTMLDivElement | null>(null);
	let scrollEl = $state<HTMLDivElement | null>(null);
	let browserEl = $state<HTMLDivElement | null>(null);
	let backButtonEl = $state<HTMLButtonElement | null>(null);
	// Scroll position of the list, restored when returning from the detail step.
	let listScrollTop = 0;
	let restoreFocusEl: HTMLElement | null = null;

	async function load() {
		try {
			const [list, detail] = await Promise.all([api.listPackages(), api.getBooking(bookingId)]);
			const { start_date, end_date, status } = detail.booking;
			available = await api.listAvailableArticles(start_date, end_date, { exclude_booking_id: bookingId });
			pickedUp = status === 'picked_up';
			inBooking = inBookingCounts(detail.items);
			packages = list;
		} catch (e) {
			error = translateError(e);
		} finally {
			loading = false;
		}
	}

	onMount(() => {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		load();
	});

	$effect(() => {
		dialogEl?.focus();
	});

	onDestroy(() => {
		restoreFocusEl?.focus();
		restoreFocusEl = null;
	});

	async function selectPackage(pkg: EquipmentPackage) {
		listScrollTop = scrollEl?.scrollTop ?? 0;
		selectedId = pkg.id;
		ticked = {};
		quantities = {};
		error = '';
		await tick();
		// The detail step starts at the top, with focus on its first control.
		if (scrollEl) scrollEl.scrollTop = 0;
		backButtonEl?.focus();
	}

	async function backToList() {
		const id = selectedId;
		selectedId = null;
		await tick();
		// The browser stayed mounted, so search and tag filters are intact. Put
		// focus back on the package that was open without letting it scroll.
		if (scrollEl) scrollEl.scrollTop = listScrollTop;
		const card = browserEl?.querySelector<HTMLElement>(`[data-package-id="${id}"]`);
		(card ?? dialogEl)?.focus({ preventScroll: true });
	}

	async function apply() {
		if (!selected || applying || chosen.length === 0) return;
		applying = true;
		error = '';
		const pkg = selected;
		let result: ApplyPackageResult;
		try {
			result = await api.applyPackage(
				bookingId,
				pkg.id,
				chosen.map((c) => ({
					commercial_name: c.item.commercial_name,
					location_id: c.item.location_id,
					quantity: c.quantity
				})),
				duringPickup
			);
		} catch (e) {
			const message = translateError(e);
			// The package changed meanwhile: show it as it is now.
			if (e instanceof ApiError && e.message === 'package_line_gone') await load();
			error = message;
			if (scrollEl) scrollEl.scrollTop = 0;
			applying = false;
			return;
		}
		// The package is applied from here on; the parent closes this dialog, so
		// `applying` stays set to prevent a second submission meanwhile.
		await onApplied(result, pkg);
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && !applying) onClose();
	}
</script>

<svelte:window onkeydown={onKeydown} />

<div class="fixed inset-0 z-50 flex items-end sm:items-start justify-center sm:pt-12 sm:px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={() => { if (!applying) onClose(); }} aria-label={m.btn_close()} tabindex="-1"></button>
	<div
		class="relative bg-white rounded-t-2xl sm:rounded-2xl w-full max-w-lg max-h-[85dvh] sm:max-h-[80vh] flex flex-col shadow-xl"
		role="dialog"
		aria-modal="true"
		aria-labelledby="package-picker-title"
		tabindex="-1"
		bind:this={dialogEl}
	>
		<div class="flex items-center justify-between px-4 pt-4 pb-2 border-b">
			<h2 id="package-picker-title" class="font-semibold text-base">{m.package_picker_title()}</h2>
			<button type="button" onclick={onClose} disabled={applying} aria-label={m.btn_close()} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none">×</button>
		</div>

		<div class="overflow-y-auto flex-1 px-4 py-3 space-y-3" bind:this={scrollEl}>
			{#if error}
				<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{error}</div>
			{/if}

			{#if loading}
				<p class="text-sm text-neutral-400 py-4 text-center">{m.btn_loading()}</p>
			{:else}
				<!-- Step 1: browse. Kept mounted while the detail step shows, so search and tag filters survive going back. -->
				<div bind:this={browserEl} class="space-y-3" hidden={selected !== null}>
					<PackageBrowser
						{packages}
						onSelect={selectPackage}
						emptyText={error ? '' : m.package_picker_empty()}
					/>
					{#if packages.length === 0 && !error}
						<p class="text-xs text-neutral-500 text-center">{m.package_picker_empty_hint()}</p>
					{/if}
				</div>
			{/if}

			{#if !loading && selected}
				<!-- Step 2: what the package contains, before anything is added -->
				<button type="button" bind:this={backButtonEl} onclick={backToList} disabled={applying} class="text-sm text-blue-700 underline disabled:opacity-50">{m.btn_back()}</button>
				<PackageDetail pkg={selected}>
					{#snippet lines()}
						<ul class="space-y-2">
							{#each choices as c (c.item.id)}
								<li class="flex items-center gap-2 border rounded p-2">
									<label class="flex flex-1 min-w-0 items-start gap-2">
										<input
											type="checkbox"
											checked={c.checked}
											disabled={applying || c.max === 0}
											onchange={(e) => (ticked[c.item.id] = e.currentTarget.checked)}
											class="mt-0.5 h-4 w-4 shrink-0"
										/>
										<span class="block min-w-0 text-sm break-words" class:text-neutral-400={c.max === 0}>
											<span class="block font-medium">{c.item.commercial_name}</span>
											<span class="block text-xs text-neutral-500">{c.item.location_name}</span>
											{#if c.item.stale}
												<span class="block text-xs text-orange-600">{m.package_picker_line_stale()}</span>
											{:else}
												<span class="block text-xs {c.short ? 'text-orange-600' : 'text-neutral-500'}">{m.package_picker_line_counts({ planned: String(c.item.quantity), free: String(c.free) })}</span>
												{#if c.needsApproval}
													<span class="block text-xs text-orange-600">{m.package_reason_requires_approval()}</span>
												{/if}
											{/if}
											{#if c.covered}
												<span class="block text-xs font-medium text-green-700">{m.package_picker_line_covered({ count: String(c.booked) })}</span>
											{:else if c.booked > 0}
												<span class="block text-xs font-medium text-blue-700">{m.booking_already_count({ count: String(c.booked) })}</span>
											{/if}
										</span>
									</label>
									{#if c.checked}
										<QuantityStepper value={c.quantity} max={c.max} disabled={applying} onChange={(v) => (quantities[c.item.id] = v)} />
									{/if}
								</li>
							{/each}
						</ul>
					{/snippet}
				</PackageDetail>
			{/if}
		</div>

		{#if selected}
			<div class="flex flex-wrap items-center gap-3 px-4 py-3 border-t">
				{#if chosen.length === 0 && selected.items.length > 0}
					<p class="basis-full text-xs text-neutral-500" role="status">{allCovered ? m.package_picker_all_covered() : m.package_picker_none_selected()}</p>
				{/if}
				<button
					type="button"
					onclick={apply}
					disabled={applying || chosen.length === 0}
					class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
				>{applying ? m.btn_loading() : m.package_picker_confirm()}</button>
				<button type="button" onclick={onClose} disabled={applying} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_cancel()}</button>
			</div>
		{/if}
	</div>
</div>
