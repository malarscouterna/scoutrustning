<script lang="ts">
	import { createApiClient, type CloseOutcome } from '#lib/api/client.ts';
	import SheetDialog from '#lib/components/SheetDialog.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';

	interface Props {
		bookingId: string;
		/** Closing as never picked up cancels the booking. */
		canCancel: boolean;
		onClose: () => void;
		onClosed: () => void;
		/** Called once everything is marked as collected, to open the return list. */
		onOpenReturn: () => void;
	}

	let { bookingId, canCancel, onClose, onClosed, onOpenReturn }: Props = $props();

	const api = createApiClient();

	let saving = $state(false);
	let error = $state('');

	async function run(action: () => Promise<unknown>, done: () => void) {
		saving = true;
		error = '';
		try {
			await action();
			done();
		} catch (e) {
			error = translateError(e);
		}
		saving = false;
	}

	const close = (outcome: CloseOutcome) => run(() => api.closeBooking(bookingId, outcome), onClosed);
</script>

<SheetDialog title={m.booking_close_heading()} busy={saving} {onClose}>
	{#if error}
		<div class="bg-red-50 border border-red-200 rounded p-3 text-red-800 text-sm" role="alert">{error}</div>
	{/if}

	<p class="text-sm text-neutral-600">{m.booking_close_description()}</p>

	{#if canCancel}
		<button type="button" onclick={() => close('never_picked_up')} disabled={saving} class="block w-full border rounded px-3 py-2 text-left hover:bg-neutral-50 disabled:opacity-50">
			<span class="block font-medium text-sm">{m.booking_close_never()}</span>
			<span class="block text-xs text-neutral-500">{m.booking_close_never_hint()}</span>
		</button>
	{/if}
	<button type="button" onclick={() => close('returned_unrecorded')} disabled={saving} class="block w-full border rounded px-3 py-2 text-left hover:bg-neutral-50 disabled:opacity-50">
		<span class="block font-medium text-sm">{m.booking_close_returned()}</span>
		<span class="block text-xs text-neutral-500">{m.booking_close_returned_hint()}</span>
	</button>

	<div class="rounded bg-amber-50 border border-amber-300 p-3 text-sm text-amber-900 space-y-2">
		<p>{m.booking_close_problem()}</p>
		<button type="button" onclick={() => run(() => api.collectAll(bookingId), onOpenReturn)} disabled={saving} class="underline disabled:opacity-50">{m.booking_close_open_return()}</button>
	</div>

	{#snippet footer()}
		<button type="button" onclick={onClose} disabled={saving} class="border rounded px-4 py-2 text-sm disabled:opacity-50">{m.btn_cancel()}</button>
	{/snippet}
</SheetDialog>
