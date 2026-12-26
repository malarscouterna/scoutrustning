<script lang="ts">
	import { createApiClient, type PackageEvent } from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import UserBadge from './UserBadge.svelte';

	interface Props {
		packageId: string;
	}

	let { packageId }: Props = $props();

	const api = createApiClient();

	let events = $state<PackageEvent[] | null>(null);
	let error = $state('');

	// Loaded on every opening, so it includes what was saved in the meantime.
	async function onToggle(e: Event) {
		if (!(e.currentTarget as HTMLDetailsElement).open) return;
		error = '';
		try {
			events = await api.listPackageEvents(packageId);
		} catch (err) {
			error = translateError(err);
		}
	}

	const level = (value: string) => msg(`team_access_${value}`) ?? value;

	function describe({ event_type, detail: d }: PackageEvent): string {
		const name = d.commercial_name ?? '';
		const location = d.location_name ?? '';
		switch (event_type) {
			case 'created':
				return m.package_event_created();
			case 'renamed':
				return m.package_event_renamed({ from: d.from ?? '', to: d.to ?? '' });
			case 'item_added':
				return m.package_event_item_added({ quantity: String(d.quantity), name, location });
			case 'item_removed':
				return m.package_event_item_removed({ name, location });
			case 'item_quantity_changed':
				return m.package_event_item_quantity_changed({ name, location, from: String(d.old_quantity), to: String(d.quantity) });
			case 'visibility_changed':
				return m.package_event_visibility_changed({ from: level(d.from ?? ''), to: level(d.to ?? '') });
			case 'archived':
				return m.package_event_archived();
			case 'unarchived':
				return m.package_event_unarchived();
			default:
				return event_type;
		}
	}
</script>

<details ontoggle={onToggle} class="border rounded">
	<summary class="cursor-pointer px-3 py-2 text-sm font-medium">{m.page_article_history_heading()}</summary>
	<div class="border-t px-3 py-2">
		{#if error}
			<p class="text-xs text-red-600" role="alert">{error}</p>
		{:else if events === null}
			<p class="text-xs text-neutral-400">{m.article_history_loading()}</p>
		{:else if events.length === 0}
			<p class="text-xs text-neutral-400">{m.article_history_empty()}</p>
		{:else}
			<ul class="space-y-2">
				{#each events as event (event.id)}
					<li class="text-sm">
						<div class="flex flex-wrap items-center gap-x-2 gap-y-0.5 text-xs text-neutral-500">
							<UserBadge userId={event.user_id} name={event.user_name} picture={event.user_picture} size={18} />
							<span>{new Date(event.created_at).toLocaleDateString('sv', { day: 'numeric', month: 'short', year: 'numeric', hour: '2-digit', minute: '2-digit' })}</span>
						</div>
						<p class="text-neutral-700 break-words">{describe(event)}</p>
					</li>
				{/each}
			</ul>
		{/if}
	</div>
</details>
