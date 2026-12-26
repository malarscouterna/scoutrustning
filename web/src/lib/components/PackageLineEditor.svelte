<script lang="ts">
	import { createApiClient, type EquipmentPackage } from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import * as m from '#lib/paraglide/messages.js';
	import QuantityStepper from './QuantityStepper.svelte';

	interface Props {
		packageId: string;
		commercialName: string;
		locationId: string;
		locationName: string;
		quantity: number;
		packageName: string;
		/** Called after the line was changed or removed. */
		onSaved: (pkg: EquipmentPackage, removed: boolean) => void;
	}

	let { packageId, packageName, commercialName, locationId, locationName, quantity, onSaved }: Props = $props();

	const api = createApiClient();

	// Follows the stored quantity until the user changes it.
	let draft = $derived(quantity);
	let saving = $state(false);
	let error = $state('');

	const isLine = (i: { commercial_name: string; location_id: string }) =>
		i.commercial_name === commercialName && i.location_id === locationId;

	// A quantity of null removes the line.
	async function save(newQuantity: number | null) {
		if (saving) return;
		saving = true;
		error = '';
		try {
			// Read the package right before writing: the PUT replaces all lines, so
			// a stale copy would overwrite someone else's change.
			const fresh = await api.getPackage(packageId);
			if (fresh.archived) {
				error = m.error_package_archived();
			} else if (!fresh.items.some(isLine)) {
				error = m.package_line_gone();
			} else {
				const items = fresh.items
					.filter((i) => newQuantity !== null || !isLine(i))
					.map((i) => ({
						commercial_name: i.commercial_name,
						location_id: i.location_id,
						quantity: isLine(i) && newQuantity !== null ? newQuantity : i.quantity
					}));
				const updated = await api.updatePackage(packageId, {
					name: fresh.name,
					description: fresh.description,
					items
				});
				onSaved(updated, newQuantity === null);
			}
		} catch (e) {
			error = translateError(e);
		} finally {
			saving = false;
		}
	}

	function remove() {
		const params = { name: commercialName, location: locationName, kit: packageName };
		if (confirm(m.package_line_remove_confirm(params))) void save(null);
	}
</script>

<div class="basis-full space-y-2">
	<div class="flex flex-wrap items-center gap-3">
		<span class="text-sm text-neutral-700">{m.package_line_quantity_label()}</span>
		<QuantityStepper value={draft} onChange={(v) => (draft = v)} />
		<button type="button" onclick={() => save(draft)} disabled={saving || draft === quantity} class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50">{saving ? m.btn_saving() : m.btn_save()}</button>
		<button type="button" onclick={remove} disabled={saving} class="text-sm text-red-600 underline disabled:opacity-50">{m.package_line_remove_from_kit()}</button>
	</div>
	{#if error}
		<p class="text-xs text-red-600" role="alert">{error}</p>
	{/if}
</div>
