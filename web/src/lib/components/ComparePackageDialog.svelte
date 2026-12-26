<script lang="ts">
	import { onMount } from 'svelte';
	import {
		createApiClient,
		type ApplyPackageResult,
		type EquipmentPackage,
		type PackageComparison,
		type PackageComparisonLine
	} from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageBrowser from './PackageBrowser.svelte';
	import SheetDialog from './SheetDialog.svelte';

	interface Props {
		bookingId: string;
		/** The caller may add to this booking. */
		canAdd: boolean;
		/** Adding sends the booking back to draft. */
		reopens: boolean;
		/** Called after articles were added. */
		onAdded: () => Promise<void>;
		onClose: () => void;
	}

	let { bookingId, canAdd, reopens, onAdded, onClose }: Props = $props();

	const api = createApiClient();

	let packages = $state<EquipmentPackage[]>([]);
	let loading = $state(true);
	let error = $state('');
	let selected = $state<EquipmentPackage | null>(null);
	let comparison = $state<PackageComparison | null>(null);
	let outcome = $state<ApplyPackageResult | null>(null);
	let adding = $state(false);

	const shortfall = (line: PackageComparisonLine) =>
		line.stale ? 0 : Math.max(line.in_package - line.booked, 0);
	let anyShort = $derived(
		comparison !== null && [...comparison.missing, ...comparison.differing].some((l) => shortfall(l) > 0)
	);
	let identical = $derived(
		comparison !== null &&
			comparison.missing.length + comparison.extra.length + comparison.differing.length === 0
	);

	onMount(async () => {
		try {
			packages = await api.listPackages();
		} catch (e) {
			error = translateError(e);
		} finally {
			loading = false;
		}
	});

	async function loadComparison(pkg: EquipmentPackage) {
		try {
			const result = await api.comparePackage(bookingId, pkg.id);
			if (selected?.id === pkg.id) comparison = result;
		} catch (e) {
			error = translateError(e);
		}
	}

	async function select(pkg: EquipmentPackage) {
		selected = pkg;
		comparison = null;
		outcome = null;
		error = '';
		await loadComparison(pkg);
	}

	function back() {
		selected = null;
		comparison = null;
		outcome = null;
		error = '';
	}

	// Without a line, everything missing is added.
	async function addMissing(line?: PackageComparisonLine) {
		const pkg = selected;
		if (!pkg || adding) return;
		adding = true;
		error = '';
		outcome = null;
		try {
			outcome = await api.addMissingFromPackage(bookingId, pkg.id, line);
			await onAdded();
			await loadComparison(pkg);
		} catch (e) {
			error = translateError(e);
		} finally {
			adding = false;
		}
	}
</script>

<SheetDialog title={m.package_compare_btn()} busy={adding} {onClose}>
	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{error}</div>
	{/if}

	{#if loading}
		<p class="text-sm text-neutral-400 py-4 text-center">{m.btn_loading()}</p>
	{:else}
		<!-- Kept mounted so search and tag filters survive going back. -->
		<div class="space-y-3" hidden={selected !== null}>
			<PackageBrowser {packages} onSelect={select} emptyText={error ? '' : m.package_picker_empty()} />
		</div>
	{/if}

	{#if selected}
		<button type="button" onclick={back} disabled={adding} class="text-sm text-blue-700 underline disabled:opacity-50">{m.btn_back()}</button>
		<h3 class="font-medium break-words">{selected.name}</h3>

		{#if outcome}
			<div class="rounded border p-2 text-sm bg-neutral-50" role="status">
				<p>
					{outcome.added === 0
						? m.package_result_none({ name: selected.name })
						: outcome.added === 1
							? m.package_result_all_one({ count: String(outcome.added), name: selected.name })
							: m.package_result_all_many({ count: String(outcome.added), name: selected.name })}
				</p>
				{#each outcome.items.filter((i) => i.reason) as line}
					<p class="text-xs text-orange-700">
						{line.commercial_name} - {line.location_name}: {m.package_result_line({ added: String(line.added), requested: String(line.requested) })}.
						{msg(`package_reason_${line.reason}`)}
					</p>
				{/each}
			</div>
		{/if}

		{#if !comparison}
			{#if !error}<p class="text-sm text-neutral-400">{m.btn_loading()}</p>{/if}
		{:else}
			{#if identical}
				<p class="text-sm text-green-800">{m.package_compare_identical()}</p>
			{/if}
			{@render section(m.package_compare_missing(), comparison.missing)}
			{@render section(m.package_compare_differing(), comparison.differing)}
			{@render section(m.package_compare_extra(), comparison.extra)}
			{#if comparison.matching > 0}
				<p class="text-xs text-neutral-500">{m.package_compare_matching({ count: String(comparison.matching) })}</p>
			{/if}
			{#if canAdd && reopens && anyShort}
				<p class="text-xs text-orange-700">{m.package_compare_reopen_note()}</p>
			{/if}
		{/if}
	{/if}

	{#snippet footer()}
		{#if canAdd && selected && anyShort}
			<button type="button" onclick={() => addMissing()} disabled={adding} class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50">{adding ? m.btn_loading() : m.package_compare_add_all()}</button>
		{/if}
		<button type="button" onclick={onClose} disabled={adding} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_close()}</button>
	{/snippet}
</SheetDialog>

{#snippet section(heading: string, lines: PackageComparisonLine[])}
	{#if lines.length > 0}
		<div>
			<h4 class="text-sm font-medium mb-1">{heading}</h4>
			<ul class="space-y-2">
				{#each lines as line (`${line.commercial_name}|${line.location_id}`)}
					<li class="border rounded p-2 flex flex-wrap items-center gap-2">
						<div class="flex-1 min-w-0 basis-40">
							<div class="text-sm font-medium break-words">{line.commercial_name}</div>
							<div class="text-xs text-neutral-500">{line.location_name} · {m.package_compare_counts({ booked: String(line.booked), planned: String(line.in_package) })}</div>
							{#if line.stale}
								<div class="text-xs text-orange-600">{m.package_picker_line_stale()}</div>
							{/if}
						</div>
						{#if canAdd && shortfall(line) > 0}
							<button type="button" onclick={() => addMissing(line)} disabled={adding} class="text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5 disabled:opacity-50">{m.package_compare_add({ count: String(shortfall(line)) })}</button>
						{/if}
					</li>
				{/each}
			</ul>
		</div>
	{/if}
{/snippet}
