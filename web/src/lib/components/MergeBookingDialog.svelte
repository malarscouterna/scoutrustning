<script lang="ts">
	import { createApiClient, type MergeCandidate } from '#lib/api/client.ts';
	import { bookingStatusColors } from '#lib/styles.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';

	interface Props {
		bookingId: string;
		candidates: MergeCandidate[];
		onClose: () => void;
		onMerged: () => void;
	}

	let { bookingId, candidates, onClose, onMerged }: Props = $props();

	const api = createApiClient();

	let selected = $state('');
	let saving = $state(false);
	let error = $state('');

	async function submit() {
		saving = true;
		error = '';
		try {
			await api.mergeBooking(bookingId, selected);
			onMerged();
		} catch (e) {
			error = translateError(e);
		}
		saving = false;
	}
</script>

<div class="fixed inset-0 z-50 flex items-start justify-center pt-12 px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={onClose} aria-label={m.btn_close()}></button>
	<div role="dialog" aria-modal="true" aria-labelledby="merge-booking-heading" class="relative bg-white rounded-2xl w-full max-w-md max-h-[calc(100dvh-6rem)] overflow-y-auto shadow-xl p-6 space-y-4">
		<h2 id="merge-booking-heading" class="font-medium text-lg">{m.booking_merge_heading()}</h2>
		<p class="text-sm text-neutral-600">{m.booking_merge_description()}</p>

		{#if error}
			<div class="bg-red-50 border border-red-200 rounded p-3 text-red-800 text-sm break-words" role="alert">{error}</div>
		{/if}

		{#if candidates.length === 0}
			<p class="text-sm text-neutral-500">{m.booking_merge_empty()}</p>
		{:else}
			<div class="border rounded divide-y">
				{#each candidates as candidate (candidate.id)}
					<label class="flex items-start gap-3 px-3 py-2 cursor-pointer">
						<input type="radio" name="merge-source" value={candidate.id} bind:group={selected} class="mt-1" />
						<span class="min-w-0 flex-1">
							<span class="block font-medium text-sm break-words">{candidate.title}</span>
							<span class="block text-xs text-neutral-500">
								{candidate.start_date} — {candidate.end_date} · {m.booking_merge_item_count({ count: String(candidate.item_count) })}
							</span>
							<span class="block text-xs text-neutral-500 break-words">
								{[candidate.team_name ?? candidate.used_by_external, candidate.creator_name].filter(Boolean).join(' · ')}
							</span>
						</span>
						<span class="text-xs px-2 py-0.5 rounded {bookingStatusColors[candidate.status] ?? 'bg-neutral-100'}">
							{msg(`booking_status_${candidate.status}`) ?? candidate.status}
						</span>
					</label>
				{/each}
			</div>
		{/if}

		<div class="flex justify-end gap-2 pt-2">
			<button type="button" onclick={onClose} class="border rounded px-4 py-2 text-sm">{m.btn_cancel()}</button>
			<button
				type="button"
				onclick={submit}
				disabled={saving || !candidates.some((c) => c.id === selected)}
				class="bg-green-700 text-white rounded px-4 py-2 text-sm disabled:opacity-50"
			>{m.booking_merge_btn_confirm()}</button>
		</div>
	</div>
</div>
