<script lang="ts">
	import { onDestroy } from 'svelte';
	import { createApiClient, type ManagerContacts } from '#lib/api/client.ts';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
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

	async function load() {
		loading = true;
		error = '';
		contacts = null;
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
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	});

	const isEmpty = $derived(
		contacts !== null && contacts.teams.length === 0 && contacts.people.length === 0
	);

	function close() {
		open = false;
		const previous = restoreFocusEl;
		restoreFocusEl = null;
		previous?.focus();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape' && open) close();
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
			class="bg-white rounded-2xl shadow-xl w-full max-w-lg max-h-[calc(100dvh-2rem)] overflow-y-auto p-6 space-y-5 pointer-events-auto"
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
				{#if contacts.teams.length > 0}
					<div>
						<p class="text-xs font-medium text-neutral-500 mb-1">{m.contact_managers_shared_address()}</p>
						<ul class="space-y-2">
							{#each contacts.teams as team (team.id)}
								<li class="text-sm flex flex-col gap-0.5">
									<span class="flex items-center gap-2 flex-wrap">
										<span class="font-medium">{team.name}</span>
										<span class="text-xs bg-blue-50 text-blue-700 px-1.5 py-0.5 rounded">{msg('team_type_' + team.type)}</span>
									</span>
									<a href="mailto:{team.notification_email}" class="text-blue-700 hover:underline break-all">{team.notification_email}</a>
								</li>
							{/each}
						</ul>
					</div>
				{/if}

				{#if contacts.people.length > 0}
					<div>
						<p class="text-xs font-medium text-neutral-500 mb-1">{m.contact_managers_people_heading()}</p>
						<ul class="space-y-2">
							{#each contacts.people as person (person.id)}
								<li class="text-sm flex items-center gap-3">
									<UserAvatar name={person.name} picture={person.picture} size={32} />
									<div class="min-w-0">
										<p class="font-medium truncate">{person.name}</p>
										<a href="mailto:{person.email}" class="text-blue-700 hover:underline break-all">{person.email}</a>
									</div>
								</li>
							{/each}
						</ul>
					</div>
				{/if}

				{#if isEmpty}
					<p class="text-sm text-neutral-500">{m.contact_managers_empty()}</p>
				{/if}
			{/if}
		</div>
	</div>
{/if}
