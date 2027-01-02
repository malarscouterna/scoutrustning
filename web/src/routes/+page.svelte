<script lang="ts">
	import { canBook, isManager as checkManager } from '#lib/user.ts';
	import { canCopyBooking } from '#lib/bookings.ts';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import BookingCard from '#lib/components/BookingCard.svelte';
	import IssueCard from '#lib/components/IssueCard.svelte';
	import CopyBookingModal from '#lib/components/CopyBookingModal.svelte';
	import type { Booking } from '#lib/api/client.ts';
	import type { PageData } from './$types';
	import { goto } from '$app/navigation';
	import * as m from '#lib/paraglide/messages.js';
	import { switchGroup } from '#lib/activeGroup.ts';
	import { orgTypeLabel } from '#lib/org.ts';

	let { data }: { data: PageData } = $props();

	let copySource = $state<Booking | null>(null);
	function handleCopied(newBookingId: string) {
		copySource = null;
		goto(`/bookings/${newBookingId}?msg=${encodeURIComponent(m.copy_booking_success())}`);
	}

	let showBook = $derived(canBook(data.user));
	let mgr = $derived(checkManager(data.user));

	let drafts = $derived(data.bookings.filter(b => b.status === 'draft'));
	let pendingIds = $derived(new Set(data.pendingApprovals.map(b => b.id)));
	let notClosedIds = $derived(new Set(data.notClosed.map(b => b.id)));
	let active = $derived(data.bookings.filter(b => ['submitted', 'approved', 'confirmed', 'picked_up'].includes(b.status) && !pendingIds.has(b.id) && !notClosedIds.has(b.id)));

	function activateDraft(bookingId: string) {
		cart.activate(bookingId);
	}

	let myIssueIds = $derived(new Set(data.myIssues.map(i => i.id)));
	let managerIssuesLimited = $derived((data.managerIssues ?? []).filter(i => !myIssueIds.has(i.id)).slice(0, 5));

	let groups = $derived(data.user?.groups ?? []);
	let groupMenuOpen = $state(false);
	let logoUrl = $derived(data.user?.group_logo_url || null);
	let squareLogoUrl = $derived(data.user?.group_logo_square_url || null);

</script>

<div class="max-w-4xl mx-auto p-4">
	<!-- Group identity (logo) + primary CTAs on one row. The group block uses ml-auto rather than
	     justify-between on the parent, so on wrap it flows right after the CTAs instead of landing
	     alone on its own right-aligned row. -->
	<div class="flex flex-wrap items-center gap-2 mb-2">
		{#if showBook}
			<scout-button type="link" href="/book" variant="primary">{m.page_home_btn_book()}</scout-button>
		{/if}
		<scout-button type="link" href="/issues/new" variant="primary">{m.page_home_btn_issues()}</scout-button>

		<div class="flex items-center gap-2 ml-auto">
			{#if groups.length > 1}
				<div class="relative inline-block">
					<button
						type="button"
						onclick={() => (groupMenuOpen = !groupMenuOpen)}
						class="flex items-center gap-1 {logoUrl ? '' : 'text-sm text-neutral-500 hover:text-neutral-900'}"
						aria-label={logoUrl ? data.user?.group_name : undefined}
					>
						{#if logoUrl}
							{#if squareLogoUrl}
								<img src={squareLogoUrl} alt={data.user?.group_name ?? ''} class="h-12 max-w-[6rem] object-contain sm:hidden" />
								<img src={logoUrl} alt={data.user?.group_name ?? ''} class="hidden sm:block h-12 max-w-[14rem] object-contain" />
							{:else}
								<img src={logoUrl} alt={data.user?.group_name ?? ''} class="h-12 max-w-[14rem] object-contain" />
							{/if}
						{:else}
							{data.user?.group_name}
						{/if}
						<span class="text-xs text-neutral-500">▾</span>
					</button>
					{#if groupMenuOpen}
						<button type="button" class="fixed inset-0 z-10" aria-label={m.btn_close()} onclick={() => (groupMenuOpen = false)}></button>
						<ul class="absolute right-0 z-20 mt-1 bg-white border rounded-lg shadow-lg min-w-48 py-1">
							{#each groups as group (group.id)}
								<li>
									<button
										type="button"
										disabled={group.id === data.user?.group_id}
										onclick={() => switchGroup(group.id)}
										class="w-full flex items-center justify-between gap-2 px-3 py-1.5 text-sm text-left {group.id === data.user?.group_id ? 'bg-blue-50 font-medium' : 'hover:bg-neutral-50'}"
									>
										<span>{group.name} <span class="text-neutral-400 text-xs">{orgTypeLabel(group.type)}</span></span>
										{#if group.id === data.user?.group_id}
											<span class="text-neutral-500 text-xs">{m.user_info_card_current_group_badge()}</span>
										{/if}
									</button>
								</li>
							{/each}
						</ul>
					{/if}
				</div>
			{:else if logoUrl}
				{#if squareLogoUrl}
					<img src={squareLogoUrl} alt={data.user?.group_name ?? ''} class="h-12 max-w-[6rem] object-contain sm:hidden" />
					<img src={logoUrl} alt={data.user?.group_name ?? ''} class="hidden sm:block h-12 max-w-[14rem] object-contain" />
				{:else}
					<img src={logoUrl} alt={data.user?.group_name ?? ''} class="h-12 max-w-[14rem] object-contain" />
				{/if}
			{:else if data.user?.group_name}
				<p class="text-sm text-neutral-500">{data.user.group_name}</p>
			{/if}
		</div>
	</div>
	<div class="flex flex-wrap gap-2 mb-6">
		<scout-button type="link" href="/browse" variant="outlined">{m.page_home_btn_browse()}</scout-button>
		<scout-button type="link" href="/settings/profile" variant="outlined">{m.page_home_btn_settings()}</scout-button>
		<scout-button type="link" href="/guide" variant="outlined">{m.page_home_btn_guide()}</scout-button>
		<scout-button type="link" href="/welcome" variant="outlined">{m.page_home_btn_about()}</scout-button>
	</div>

	<div class="grid md:grid-cols-2 gap-6">
		<section class="min-w-0">
			<div class="flex items-center justify-between mb-3">
				<h2 class="font-bold text-lg">{m.page_home_bookings_heading()}</h2>
				<a href="/bookings" class="text-sm text-blue-700 hover:underline">{m.page_home_view_all()}</a>
			</div>

			{#if drafts.length > 0}
				<h3 class="text-sm font-medium text-neutral-500 mb-1">{m.page_home_section_draft()}</h3>
				<div class="space-y-1 mb-3">
					{#each drafts as booking (booking.id)}
						<a href="/book?id={booking.id}" onclick={() => activateDraft(booking.id)} class="block border border-l-4 border-l-neutral-300 rounded px-4 py-3 hover:bg-neutral-50 border-dashed">
							<div class="flex flex-wrap items-center justify-between gap-1">
								<span class="font-medium">{booking.start_date} — {booking.end_date}</span>
								{#if booking.team_name}
									<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">{booking.team_name}</span>
								{/if}
							</div>
							{#if booking.title}
								<p class="text-sm text-neutral-500 mt-1 truncate">{booking.title}</p>
							{/if}
						</a>
					{/each}
				</div>
			{/if}

			{#if mgr && data.pendingApprovals.length > 0}
				<h3 class="text-sm font-medium text-orange-700 mb-1">
					{m.page_home_section_pending()} ({data.pendingApprovals.length})
				</h3>
				<div class="space-y-1 mb-3">
					{#each data.pendingApprovals as booking (booking.id)}
						<BookingCard
							{booking}
							href="/bookings/{booking.id}"
							onCopy={canCopyBooking(data.user, booking) ? () => (copySource = booking) : undefined}
						/>
					{/each}
				</div>
			{/if}

			{#if data.notClosed.length > 0}
				<h3 class="text-sm font-medium text-orange-700 mb-1">
					{m.page_home_section_not_closed()} ({data.notClosed.length})
				</h3>
				<div class="space-y-1 mb-3">
					{#each data.notClosed as booking (booking.id)}
						<BookingCard {booking} href="/bookings/{booking.id}" showCreator />
					{/each}
				</div>
			{/if}

			{#if active.length > 0}
				<h3 class="text-sm font-medium text-neutral-500 mb-1">{m.page_home_section_active()}</h3>
				<div class="space-y-1 mb-3">
					{#each active as booking (booking.id)}
						<BookingCard
							{booking}
							href="/bookings/{booking.id}"
							onCopy={canCopyBooking(data.user, booking) ? () => (copySource = booking) : undefined}
						/>
					{/each}
				</div>
			{/if}

			{#if data.bookings.length === 0}
				<p class="text-sm text-neutral-500">{m.page_home_bookings_empty()}</p>
			{/if}
		</section>

		<section class="min-w-0">
			<div class="flex items-center justify-between mb-3">
				<h2 class="font-bold text-lg">{m.page_home_issues_heading()}</h2>
				<a href="/issues" class="text-sm text-blue-700 hover:underline">{m.page_home_view_all()}</a>
			</div>

			{#if data.myIssues.length > 0}
				<h3 class="text-sm font-medium text-neutral-500 mb-1">{m.page_home_my_issues()}</h3>
				<div class="space-y-1 mb-3">
					{#each data.myIssues as issue (issue.id)}
						<IssueCard {issue} />
					{/each}
				</div>
			{/if}

			{#if mgr && managerIssuesLimited.length > 0}
				<h3 class="text-sm font-medium text-neutral-500 mb-1">{m.page_home_active_issues()}</h3>
				<div class="space-y-1 mb-3">
					{#each managerIssuesLimited as issue (issue.id)}
						<IssueCard {issue} />
					{/each}
				</div>
			{/if}

			{#if data.myIssues.length === 0 && (!mgr || managerIssuesLimited.length === 0)}
				<p class="text-sm text-neutral-500">{m.page_home_issues_empty()}</p>
			{/if}
		</section>
	</div>

</div>

{#if copySource}
	<CopyBookingModal source={copySource} onClose={() => (copySource = null)} onCopied={handleCopied} />
{/if}
