<script lang="ts">
	import { onMount } from 'svelte';
	import { createApiClient, type EquipmentPackage, type PackageVisibility } from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import { mergeTags } from '#lib/packageTags.ts';
	import type { User } from '#lib/user.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageMetaFields from './PackageMetaFields.svelte';
	import SheetDialog from './SheetDialog.svelte';

	interface Props {
		user: User;
		bookingId: string;
		initialName: string;
		onSaved: (pkg: EquipmentPackage) => void;
		onClose: () => void;
	}

	let { user, bookingId, initialName, onSaved, onClose }: Props = $props();

	const api = createApiClient();

	let name = $state('');
	let description = $state('');
	let visibility = $state<PackageVisibility>('book');
	let tags = $state<string[]>([]);
	let tagInput = $state('');
	let packages = $state<EquipmentPackage[]>([]);
	let error = $state('');
	let saving = $state(false);

	onMount(async () => {
		name = initialName;
		// Only feeds the tag suggestions.
		packages = await api.listPackages().catch(() => []);
	});

	async function save(e: SubmitEvent) {
		e.preventDefault();
		if (saving) return;
		saving = true;
		error = '';
		try {
			onSaved(
				await api.createPackage({
					name: name.trim(),
					description: description.trim(),
					visibility,
					tags: mergeTags(tags, tagInput),
					from_booking_id: bookingId
				})
			);
		} catch (err) {
			error = translateError(err);
			saving = false;
		}
	}
</script>

<SheetDialog title={m.package_save_from_booking()} busy={saving} {onClose}>
	<p class="text-xs text-neutral-600">{m.package_save_from_booking_note()}</p>
	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-2 text-red-800 text-sm" role="alert">{error}</div>
	{/if}
	<form id="save-as-package" onsubmit={save} class="space-y-3">
		<PackageMetaFields {user} {packages} bind:name bind:description bind:visibility bind:tags bind:tagInput />
	</form>
	{#snippet footer()}
		<button type="submit" form="save-as-package" disabled={saving} class="bg-blue-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50">{saving ? m.btn_saving() : m.btn_save()}</button>
		<button type="button" onclick={onClose} disabled={saving} class="border rounded px-4 py-2 text-sm text-neutral-700 disabled:opacity-50">{m.btn_cancel()}</button>
	{/snippet}
</SheetDialog>
