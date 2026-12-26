<script lang="ts">
	import { onDestroy, onMount, tick } from 'svelte';
	import {
		createApiClient,
		type ApplyPackageResult,
		type EquipmentPackage
	} from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageBrowser from './PackageBrowser.svelte';
	import PackageDetail from './PackageDetail.svelte';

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

	let dialogEl = $state<HTMLDivElement | null>(null);
	let scrollEl = $state<HTMLDivElement | null>(null);
	let browserEl = $state<HTMLDivElement | null>(null);
	let backButtonEl = $state<HTMLButtonElement | null>(null);
	// Scroll position of the list, restored when returning from the detail step.
	let listScrollTop = 0;
	let restoreFocusEl: HTMLElement | null = null;

	onMount(async () => {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		try {
			packages = await api.listPackages();
		} catch (e) {
			error = translateError(e);
		} finally {
			loading = false;
		}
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
		if (!selected || applying) return;
		applying = true;
		error = '';
		const pkg = selected;
		let result: ApplyPackageResult;
		try {
			result = await api.applyPackage(bookingId, pkg.id, duringPickup);
		} catch (e) {
			error = translateError(e);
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
				<PackageDetail pkg={selected} />
			{/if}
		</div>

		{#if selected}
			<div class="flex gap-3 px-4 py-3 border-t">
				<button
					type="button"
					onclick={apply}
					disabled={applying}
					class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
				>{applying ? m.btn_loading() : m.package_picker_confirm()}</button>
				<button type="button" onclick={onClose} disabled={applying} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_cancel()}</button>
			</div>
		{/if}
	</div>
</div>
