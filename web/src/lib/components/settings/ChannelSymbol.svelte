<script lang="ts">
	// A shared channel of a team: filled when used for notifications, outlined and
	// grey when only connected, red with a warning mark when the last send failed.
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		channel: 'email' | 'gchat';
		state: 'used' | 'unused' | 'failed';
		/** Without a label the symbol is decoration, as in a legend. */
		label?: boolean;
	}

	let { channel, state, label = true }: Props = $props();

	let text = $derived.by(() => {
		const name =
			channel === 'email'
				? m.page_profile_teams_gruppkanal_channel_email()
				: m.page_profile_teams_gruppkanal_channel_gchat();
		if (state === 'used') return m.team_channel_state_used({ channel: name });
		if (state === 'unused') return m.team_channel_state_unused({ channel: name });
		return m.team_channel_state_failed({ channel: name });
	});

	const colors = { used: 'text-blue-700', unused: 'text-neutral-400', failed: 'text-red-600' };
	let filled = $derived(state !== 'unused');
</script>

<span class="relative inline-flex {colors[state]}" title={label ? text : undefined}>
	<svg
		viewBox="0 0 24 24"
		class="h-5 w-5"
		fill={filled ? 'currentColor' : 'none'}
		stroke="currentColor"
		stroke-width="1.75"
		stroke-linejoin="round"
		aria-hidden="true"
	>
		{#if channel === 'email'}
			<rect x="3" y="5" width="18" height="14" rx="2" />
			<path d="m4 7 8 6 8-6" fill="none" stroke={filled ? 'white' : 'currentColor'} />
		{:else}
			<path d="M4 4h16a1 1 0 0 1 1 1v11a1 1 0 0 1-1 1H9l-5 4V5a1 1 0 0 1 0-1Z" />
			<path d="M8 9h8M8 13h5" fill="none" stroke={filled ? 'white' : 'currentColor'} />
		{/if}
	</svg>
	{#if state === 'failed'}
		<svg viewBox="0 0 12 12" class="absolute -right-1.5 -bottom-1 h-3 w-3" aria-hidden="true">
			<path d="M6 .8 11.6 11H.4Z" fill="currentColor" stroke="white" stroke-width="1" />
			<path d="M6 4.5v3M6 8.8v.9" stroke="white" stroke-width="1.3" />
		</svg>
	{/if}
	{#if label}<span class="sr-only">{text}</span>{/if}
</span>
