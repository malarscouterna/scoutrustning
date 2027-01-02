<script lang="ts">
	import { afterNavigate, goto, invalidate } from '$app/navigation';
	import { page } from '$app/state';
	import { createApiClient, type TeamChannelState, type TeamOverview } from '#lib/api/client.ts';
	import ChannelSymbol from '#lib/components/settings/ChannelSymbol.svelte';
	import TeamDialog from '#lib/components/settings/TeamDialog.svelte';
	import type { PageData } from './$types';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import { pressDrag } from '#lib/pressDrag.ts';
	import { accessLevels, confirmOwnAccess } from '#lib/settings.ts';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();

	const channels = ['email', 'gchat'] as const;

	let teams = $derived<TeamOverview[]>(data.teams);
	let search = $state('');
	let onlyWithoutChannel = $state(false);
	let levelError = $state('');
	let teamError = $state('');
	let showAddTeam = $state(false);
	let newTeam = $state({ name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' });

	let levels = $derived.by(() => {
		const needle = search.trim().toLocaleLowerCase('sv');
		const shown = teams
			.filter((t) => t.name.toLocaleLowerCase('sv').includes(needle))
			.filter((t) => !onlyWithoutChannel || !channels.some((ch) => t[ch].used))
			.sort((a, b) => {
				if (a.type !== b.type) return a.type === 'troop' ? -1 : 1;
				return a.name.localeCompare(b.name, 'sv');
			});
		return accessLevels
			.toReversed()
			.map((level) => ({ level, teams: shown.filter((t) => t.access_level === level) }))
			.filter((group) => group.teams.length > 0);
	});

	function symbolState(channel: TeamChannelState) {
		if (!channel.used) return 'unused';
		return channel.failure ? 'failed' : 'used';
	}

	// The open team lives in the URL; an unknown id shows no dialog.
	let openTeam = $derived(teams.find((t) => t.id === page.url.searchParams.get('team')));

	function openDialog(e: MouseEvent & { currentTarget: HTMLAnchorElement }, id: string) {
		// Leave opening in a new tab or window to the browser.
		if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
		e.preventDefault();
		// Safari does not focus a clicked link; the dialog returns focus here.
		e.currentTarget.focus();
		goto(`?team=${id}`, { reset: false, state: { teamDialog: true }, persistState: true });
	}

	let closing = false;
	let closed: (() => void) | undefined;

	function closeDialog() {
		if (closing) return;
		closing = true;
		// Going back keeps the history free of an entry per opened team.
		if (page.state.teamDialog) history.back();
		else goto(page.url.pathname, { replace: true, reset: false });
	}

	afterNavigate(({ from, to }) => {
		closing = false;
		const left = from?.url.searchParams.get('team');
		if (left && !to?.url.searchParams.get('team')) {
			document.getElementById(`team-row-${left}`)?.focus({ preventScroll: true });
			closed?.();
			closed = undefined;
		}
	});

	// `rights` also reloads the user, whose own access or team names may have changed.
	function refresh(rights: boolean) {
		return invalidate((url) => url.href === 'app:teams' || (rights && url.href === 'app:user'), true);
	}

	type Level = (typeof accessLevels)[number];

	// A row can be dragged to another access level. The dialog has the same
	// choice, for keyboards and screen readers.
	let drag = $state<{ team: TeamOverview; x: number; y: number; over: Level | null } | null>(null);
	let moved = $state<{ id: string; name: string; from: string; to: string } | null>(null);
	let movedTimer: ReturnType<typeof setTimeout> | undefined;

	function levelAt(x: number, y: number): Level | null {
		const target = document.elementFromPoint(x, y)?.closest<HTMLElement>('[data-drop-level]');
		return accessLevels.find((l) => l === target?.dataset.dropLevel) ?? null;
	}

	function dragOptions(team: TeamOverview) {
		return {
			onmove: (x: number, y: number) => (drag = { team, x, y, over: levelAt(x, y) }),
			ondrop: (x: number, y: number) => {
				const level = levelAt(x, y);
				if (level && level !== team.access_level) changeLevel(team, level);
			},
			onend: () => (drag = null)
		};
	}

	async function changeLevel(team: { id: string; name: string; access_level: string }, level: string) {
		levelError = '';
		moved = null;
		clearTimeout(movedTimer);
		if (!confirmOwnAccess(data.user, team, level)) return;
		try {
			await api.updateTeam(team.id, { access_level: level });
		} catch (e) {
			levelError = translateError(e);
			return;
		}
		moved = { id: team.id, name: team.name, from: team.access_level, to: level };
		movedTimer = setTimeout(() => (moved = null), 8000);
		await refresh(true);
	}

	function undoMove() {
		if (!moved) return;
		changeLevel({ id: moved.id, name: moved.name, access_level: moved.to }, moved.from).then(() => (moved = null));
	}

	async function afterDelete() {
		const navigated = new Promise<void>((resolve) => (closed = resolve));
		closeDialog();
		await navigated;
		await refresh(true);
	}

	async function addTeam() {
		if (!newTeam.name.trim() || !newTeam.claim_id.trim()) return;
		teamError = '';
		try {
			await api.createTeam({
				name: newTeam.name.trim(),
				type: newTeam.type,
				access_level: newTeam.access_level,
				claim_scope: newTeam.claim_scope,
				claim_id: newTeam.claim_id.trim()
			});
			newTeam = { name: '', type: 'troop', access_level: 'book', claim_scope: 'troop', claim_id: '' };
			showAddTeam = false;
			await refresh(true);
		} catch (e) { teamError = translateError(e); }
	}
</script>

<!-- Teams -->
<section class="mb-6 border rounded-lg p-4">
	<h3 class="font-medium mb-1">{m.page_profile_teams_heading()}</h3>
	<p class="text-xs text-neutral-500 mb-2">{m.page_profile_teams_help()}</p>
	<p class="text-xs text-neutral-500 mb-3">{m.team_drag_help()}</p>

	<input
		type="search"
		bind:value={search}
		placeholder={m.team_search_placeholder()}
		aria-label={m.team_search_label()}
		class="border rounded px-2 py-1.5 text-sm w-full sm:max-w-xs mb-2"
	/>
	<label class="flex items-center gap-2 text-sm text-neutral-700 mb-3 cursor-pointer w-fit">
		<input type="checkbox" bind:checked={onlyWithoutChannel} class="h-4 w-4 accent-blue-700" />
		{m.team_filter_no_channel()}
	</label>

	<ul class="flex flex-wrap gap-x-4 gap-y-1 mb-3 text-xs text-neutral-500">
		<li class="flex items-center gap-1.5">
			<ChannelSymbol channel="email" state="used" label={false} />
			<ChannelSymbol channel="gchat" state="used" label={false} />
			{m.team_channel_legend_used()}
		</li>
		<li class="flex items-center gap-1.5">
			<ChannelSymbol channel="email" state="unused" label={false} />
			{m.team_channel_legend_unused()}
		</li>
		<li class="flex items-center gap-2">
			<ChannelSymbol channel="email" state="failed" label={false} />
			{m.team_channel_legend_failed()}
		</li>
	</ul>

	{#each levels as group (group.level)}
		<h4 class="text-sm font-semibold text-neutral-700 mt-4 mb-1">
			{msg(`team_access_${group.level}`)}
			<span class="font-normal text-neutral-400">({group.teams.length})</span>
		</h4>
		<ul class="grid grid-cols-1 lg:grid-cols-2 gap-x-4">
			{#each group.teams as team (team.id)}
				{@const members =
					team.member_count === 1
						? m.contact_managers_members_one({ count: String(team.member_count) })
						: m.contact_managers_members_many({ count: String(team.member_count) })}
				<li class="min-w-0 border-t flex items-center gap-2">
					<a
						id="team-row-{team.id}"
						href="?team={team.id}"
						data-sveltekit-reset="false"
						onclick={(e) => openDialog(e, team.id)}
						{@attach pressDrag(() => dragOptions(team))}
						class="select-none [-webkit-touch-callout:none] {drag?.team.id === team.id ? 'opacity-40' : ''} flex-1 min-w-0 flex items-center gap-3 h-full px-2 py-1.5 hover:bg-blue-50"
					>
						<span class="flex-1 min-w-0">
							<span class="block text-sm break-words">{team.name}</span>
							<span class="flex flex-wrap items-center gap-x-1.5 text-xs text-neutral-500">
								<span>{msg(`team_type_${team.type}`)}</span>
								<!-- Narrow rows have no room for a column of its own. -->
								<span class="tabular-nums lg:hidden">· {members}</span>
								{#if team.members_can_book}
									<span class="bg-neutral-100 rounded px-1.5">{m.team_marker_scouts_book()}</span>
								{/if}
							</span>
						</span>
						<span class="hidden lg:block shrink-0 text-xs text-neutral-500 tabular-nums text-right">{members}</span>
						<span class="shrink-0 flex gap-2.5 pr-1">
							{#each channels as channel (channel)}
								<span class="flex h-5 w-5">
									{#if team[channel].connected}
										<ChannelSymbol {channel} state={symbolState(team[channel])} />
									{/if}
								</span>
							{/each}
						</span>
					</a>
				</li>
			{/each}
		</ul>
	{:else}
		<p class="text-sm text-neutral-500 py-3" role="status">{m.team_search_empty()}</p>
	{/each}

	<div class="border-t pt-3 mt-4">
		{#if teamError}
			<div class="bg-red-50 border border-red-200 rounded p-2 mb-2 text-red-800 text-sm" role="alert">{teamError}</div>
		{/if}
		{#if showAddTeam}
			<div class="border rounded-lg p-3 space-y-2">
				<div class="flex flex-wrap gap-2">
					<label class="flex flex-col gap-0.5 flex-1 min-w-[150px]">
						<span class="text-xs text-neutral-500">{m.page_profile_team_name_label()}</span>
						<input type="text" bind:value={newTeam.name} placeholder={m.page_profile_team_name_placeholder()} class="border rounded px-2 py-1 text-sm" />
					</label>
					<label class="flex flex-col gap-0.5">
						<span class="text-xs text-neutral-500">{m.page_profile_team_type_label()}</span>
						<select bind:value={newTeam.type} class="border rounded px-2 py-1 text-sm">
							<option value="troop">{m.page_profile_team_type_troop()}</option>
							<option value="role">{m.page_profile_team_type_role()}</option>
						</select>
					</label>
					<label class="flex flex-col gap-0.5">
						<span class="text-xs text-neutral-500">{m.team_access_level()}</span>
						<select bind:value={newTeam.access_level} class="border rounded px-2 py-1 text-sm">
							{#each accessLevels as level (level)}
								<option value={level}>{msg(`team_access_${level}`)}</option>
							{/each}
						</select>
					</label>
				</div>
				<div class="flex flex-wrap gap-2">
					<label class="flex flex-col gap-0.5">
						<span class="text-xs text-neutral-500">{m.page_profile_scoutnet_id()}</span>
						<select bind:value={newTeam.claim_scope} class="border rounded px-2 py-1 text-sm">
							<option value="troop">{m.page_profile_team_type_troop()}</option>
							<option value="group">{m.page_profile_team_type_group_role()}</option>
						</select>
					</label>
					<label class="flex flex-col gap-0.5 flex-1 min-w-[100px]">
						<span class="text-xs text-neutral-500">{newTeam.claim_scope === 'troop' ? m.page_profile_troop_id() : m.page_profile_role_name()} <span class="text-neutral-400">{m.page_profile_from_scoutnet()}</span></span>
						<input type="text" bind:value={newTeam.claim_id} required placeholder={newTeam.claim_scope === 'troop' ? 'T.ex. 17443' : 'T.ex. it_manager'} class="border rounded px-2 py-1 text-sm" />
					</label>
				</div>
				<p class="text-xs text-neutral-400">{m.page_profile_scoutnet_id_help()}</p>
				<div class="flex gap-2">
					<button onclick={addTeam} class="text-sm bg-blue-700 text-white px-3 py-1 rounded">{m.btn_add()}</button>
					<button onclick={() => (showAddTeam = false)} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
				</div>
			</div>
		{:else}
			<button onclick={() => (showAddTeam = true)} class="text-sm text-blue-700 underline">{m.page_profile_btn_add_team()}</button>
		{/if}
	</div>
</section>

{#if drag}
	<!-- Always within reach, however long the list is. -->
	<div class="fixed inset-x-0 bottom-0 z-40 bg-white border-t shadow-xl px-3 pt-2 pb-5 select-none">
		<p class="text-xs text-neutral-500 text-center mb-2">{m.team_drop_hint({ teamName: drag.team.name })}</p>
		<div class="grid grid-cols-2 sm:grid-cols-4 gap-2 max-w-4xl mx-auto">
			{#each accessLevels.toReversed() as level (level)}
				{@const current = level === drag.team.access_level}
				<div
					data-drop-level={level}
					class="flex items-center justify-center min-h-14 rounded-lg border-2 px-2 text-sm text-center {drag.over === level && !current
						? 'border-blue-700 bg-blue-100 font-medium'
						: current
							? 'border-neutral-200 bg-neutral-50 text-neutral-400'
							: 'border-dashed border-neutral-400'}"
				>{msg(`team_access_${level}`)}</div>
			{/each}
		</div>
	</div>
	<div
		class="fixed z-50 pointer-events-none -translate-x-1/2 -translate-y-[120%] rounded-lg bg-blue-700 text-white text-sm px-3 py-1.5 shadow-lg whitespace-nowrap"
		style:left="{drag.x}px"
		style:top="{drag.y}px"
	>{drag.team.name}</div>
{/if}

<div class="fixed inset-x-0 bottom-4 z-40 flex justify-center px-4 pointer-events-none">
	<div role="status">
		{#if moved && !drag}
			<div class="pointer-events-auto flex items-center gap-3 rounded-lg bg-neutral-900 text-white text-sm px-4 py-2 shadow-lg">
				<span>{m.team_moved({ teamName: moved.name, level: msg(`team_access_${moved.to}`) ?? moved.to })}</span>
				<button type="button" onclick={undoMove} class="underline shrink-0">{m.btn_undo()}</button>
			</div>
		{/if}
	</div>
	<div role="alert">
		{#if levelError}
			<div class="pointer-events-auto flex items-center gap-3 rounded-lg bg-red-50 border border-red-200 text-red-800 text-sm px-4 py-2 shadow-lg">
				<span>{levelError}</span>
				<button type="button" onclick={() => (levelError = '')} aria-label={m.btn_close()} class="shrink-0 text-lg leading-none">×</button>
			</div>
		{/if}
	</div>
</div>

{#if openTeam}
	{#key openTeam.id}
		<TeamDialog
			team={openTeam}
			demo={data.demo}
			onchanged={refresh}
			ondelete={afterDelete}
			onclose={closeDialog}
		/>
	{/key}
{/if}
