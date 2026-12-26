<script lang="ts">
	import { createApiClient, type BookingEvent } from '#lib/api/client.ts';
	import UserBadge from '#lib/components/UserBadge.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { msg } from '#lib/msg.ts';
	import { translateError } from '#lib/errors.ts';

	interface Props {
		bookingId: string;
		// Bump this from the parent after an action (submit/approve/reject) that
		// logs an event outside this component, to trigger a reload.
		refreshKey?: number;
	}

	let { bookingId, refreshKey = 0 }: Props = $props();

	const api = createApiClient();

	let events = $state<BookingEvent[]>([]);
	let noteMessage = $state('');
	let error = $state('');

	// A long log is collapsed to the latest entries, every message a person
	// typed and the latest rejection.
	const COLLAPSE_ABOVE = 8;
	const ALWAYS_LATEST = 5;
	let expanded = $state(false);

	let hiddenIds = $derived.by(() => {
		if (events.length <= COLLAPSE_ABOVE) return new Set<string>();
		const rejectionId = events.findLast((e) => e.event_type === 'rejected')?.id;
		return new Set(
			events
				.slice(0, -ALWAYS_LATEST)
				.filter((e) => !e.typed_message && e.id !== rejectionId)
				.map((e) => e.id)
		);
	});
	// The button sits where the first hidden entry is.
	let toggleId = $derived(events.find((e) => hiddenIds.has(e.id))?.id);

	async function loadEvents() {
		try {
			events = await api.listBookingEvents(bookingId);
		} catch { /* ignore */ }
	}

	$effect(() => {
		refreshKey;
		loadEvents();
	});

	async function addNote() {
		if (!noteMessage.trim()) return;
		error = '';
		try {
			await api.addBookingNote(bookingId, noteMessage);
			noteMessage = '';
			loadEvents();
		} catch (e) {
			error = translateError(e);
		}
	}
</script>

<h2 class="font-medium mb-2">{m.page_booking_comment_thread_heading()}</h2>

{#if error}
	<p class="text-red-600 text-xs mb-2">{error}</p>
{/if}

{#if events.length > 0}
	<div class="border rounded mb-3 divide-y">
		{#each events as event (event.id)}
			{#if event.id === toggleId}
				<button
					type="button"
					onclick={() => (expanded = !expanded)}
					aria-expanded={expanded}
					class="block w-full px-4 py-2 text-sm text-blue-700 underline text-left"
				>
					{expanded ? m.page_booking_events_show_fewer() : m.page_booking_events_show_all({ count: String(events.length) })}
				</button>
			{/if}
			{#if expanded || !hiddenIds.has(event.id)}
				<div class="px-4 py-2 text-sm {event.event_type === 'rejected' ? 'bg-red-50' : event.event_type === 'approved' ? 'bg-green-50' : 'bg-neutral-50'}">
					<div class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-neutral-500 mb-0.5">
						{#if event.metadata?.system}
							<span class="font-medium">{m.page_booking_system_actor()}</span>
						{:else}
							<UserBadge userId={event.actor_id} name={event.actor_name} picture={event.actor_picture} contextBookingId={bookingId} size={18} />
						{/if}
						{#if event.event_type !== 'items_changed' && event.event_type !== 'shares_changed'}
							<span>
								{msg(`page_booking_event_${event.event_type}`) ?? event.event_type}
							</span>
						{/if}
						<span>{new Date(event.created_at).toLocaleDateString('sv', { day: 'numeric', month: 'short', hour: '2-digit', minute: '2-digit' })}</span>
					</div>
					{#if event.message}
						<p class="text-neutral-700">{event.message}</p>
					{/if}
					{#if event.event_type === 'merged'}
						{@const otherId = event.metadata?.from ?? event.metadata?.to}
						{#if otherId}
							<a href="/bookings/{otherId}" class="text-blue-700 underline">{m.booking_merge_event_link()}</a>
						{/if}
					{/if}
				</div>
			{/if}
		{/each}
	</div>
{/if}

<div class="flex gap-2 mb-4">
	<input
		type="text"
		bind:value={noteMessage}
		placeholder={m.page_booking_message_to_manager()}
		class="flex-1 border rounded px-3 py-2 text-sm"
		onkeydown={(e) => { if (e.key === 'Enter') addNote(); }}
	/>
	<button onclick={addNote} disabled={!noteMessage.trim()} class="bg-neutral-700 text-white px-3 py-2 rounded text-sm disabled:opacity-50">{m.page_booking_btn_send_comment()}</button>
</div>
