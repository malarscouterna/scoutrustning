<script lang="ts">
	import { onDestroy } from 'svelte';
	import { SvelteSet } from 'svelte/reactivity';
	import { createApiClient, type ContactPerson, type ManagerContacts } from '#lib/api/client.ts';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import UserInfoCard from '#lib/components/UserInfoCard.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { msg } from '#lib/msg.ts';

	interface Props {
		open: boolean;
	}

	let { open = $bindable() }: Props = $props();

	const api = createApiClient();

	let contacts = $state<ManagerContacts | null>(null);
	let loading = $state(false);
	let error = $state('');

	// Which teams have their member list revealed. SvelteSet keeps has() reactive.
	let expandedTeams = new SvelteSet<string>();

	// The single person popup, opened from a member row and stacked above this
	// modal. Only one card is ever rendered.
	let selectedMember = $state<ContactPerson | null>(null);
	let memberCardOpen = $state(false);

	async function load() {
		loading = true;
		error = '';
		contacts = null;
		expandedTeams.clear();
		try {
			contacts = await api.getManagerContacts();
		} catch {
			error = m.contact_managers_error();
		}
		loading = false;
	}

	$effect(() => {
		if (open) load();
	});

	// Focus handling: move focus into the dialog when it opens and hand it back
	// to the footer trigger on close. No full trap - initial focus is enough.
	let dialogEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	$effect(() => {
		if (!open) return;
		const el = dialogEl;
		if (!el) return;
		restoreFocusEl =
			document.activeElement instanceof HTMLElement ? document.activeElement : null;
		el.focus();
	});

	onDestroy(() => {
		resetMemberCard();
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	});

	const isEmpty = $derived(contacts !== null && contacts.teams.length === 0);

	function toggleTeam(teamId: string) {
		if (expandedTeams.has(teamId)) expandedTeams.delete(teamId);
		else expandedTeams.add(teamId);
	}

	function openMember(member: ContactPerson) {
		selectedMember = member;
		memberCardOpen = true;
	}

	// Clear the stacked person card so reopening the modal never shows a stale one.
	function resetMemberCard() {
		selectedMember = null;
		memberCardOpen = false;
	}

	function close() {
		open = false;
		resetMemberCard();
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key !== 'Escape' || !open) return;
		// Escape closes the person popup first, then the contacts modal.
		if (memberCardOpen) {
			memberCardOpen = false;
			return;
		}
		close();
	}
</script>

<svelte:window onkeydown={onKeydown} />

{#if open}
	<button
		type="button"
		class="fixed inset-0 z-40 bg-black/60 print:hidden"
		aria-label={m.btn_close()}
		onclick={close}
	></button>

	<div class="fixed inset-0 z-50 flex items-center justify-center p-4 pointer-events-none print:hidden">
		<div
			class="bg-white rounded-2xl shadow-xl w-full max-w-lg max-h-[calc(100dvh-2rem)] overflow-y-auto p-4 sm:p-6 space-y-5 pointer-events-auto"
			role="dialog"
			aria-modal="true"
			aria-labelledby="contact-managers-heading"
			tabindex="-1"
			bind:this={dialogEl}
		>
			<div class="flex items-start justify-between gap-2">
				<div>
					<h2 id="contact-managers-heading" class="font-semibold text-base">{m.contact_managers_heading()}</h2>
					<p class="text-sm text-neutral-500 mt-1">{m.contact_managers_intro()}</p>
				</div>
				<button
					type="button"
					onclick={close}
					aria-label={m.btn_close()}
					class="text-neutral-400 hover:text-neutral-700 shrink-0 text-lg leading-none"
				>×</button>
			</div>

			{#if loading}
				<p class="text-sm text-neutral-500">{m.contact_managers_loading()}</p>
			{:else if error}
				<p class="text-sm text-red-600">{error}</p>
			{:else if contacts}
				{#if isEmpty}
					<p class="text-sm text-neutral-500">{m.contact_managers_empty()}</p>
				{:else}
					<ul class="space-y-3">
						{#each contacts.teams as team (team.id)}
							{@const expanded = expandedTeams.has(team.id)}
							{@const memberCount = team.members.length}
							<li class="border rounded-lg p-3 space-y-2">
								<div class="flex flex-wrap items-center gap-2">
									<span class="font-medium text-sm break-words">{team.name}</span>
									<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded shrink-0">{msg('team_type_' + team.type)}</span>
									<span class="text-xs text-neutral-500 shrink-0">
										{memberCount === 1
											? m.contact_managers_members_one({ count: String(memberCount) })
											: m.contact_managers_members_many({ count: String(memberCount) })}
									</span>
								</div>

								{#if team.notification_email}
									<a href="mailto:{team.notification_email}" class="block text-sm text-blue-700 hover:underline break-all">{team.notification_email}</a>
								{:else}
									<span class="block text-xs text-neutral-400">{m.contact_managers_no_address()}</span>
								{/if}

								<button
									type="button"
									onclick={() => toggleTeam(team.id)}
									aria-expanded={expanded}
									aria-controls="contact-team-members-{team.id}"
									class="inline-flex items-center gap-1 text-xs text-blue-700 hover:underline"
								>
									<span class="text-neutral-400">{expanded ? '▾' : '▸'}</span>
									{expanded ? m.contact_managers_hide_members() : m.contact_managers_show_members()}
								</button>

								{#if expanded}
									<div id="contact-team-members-{team.id}">
										{#if team.members.length === 0}
											<p class="text-xs text-neutral-400">{m.contact_managers_no_members()}</p>
										{:else}
											<ul class="space-y-1.5">
												{#each team.members as member (member.id)}
													<li class="flex flex-wrap items-center gap-x-2 gap-y-1">
														<button
															type="button"
															onclick={() => openMember(member)}
															class="inline-flex items-center gap-2 min-w-0 text-left hover:underline"
														>
															<UserAvatar name={member.name} picture={member.picture} size={24} />
															<span class="text-sm truncate">{member.name}</span>
														</button>
														{#if member.email}
															<a href="mailto:{member.email}" class="text-xs text-blue-700 hover:underline break-all">{member.email}</a>
														{/if}
													</li>
												{/each}
											</ul>
										{/if}
									</div>
								{/if}
							</li>
						{/each}
					</ul>

					<p class="text-xs text-neutral-400">{m.contact_managers_signed_in_hint()}</p>
				{/if}
			{/if}
		</div>
	</div>

	{#if selectedMember}
		<UserInfoCard
			bind:open={memberCardOpen}
			userId={selectedMember.id}
			contactEmail={selectedMember.email || undefined}
		/>
	{/if}
{/if}
