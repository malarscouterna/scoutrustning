<script lang="ts">
	// Whether only leaders, or also scouts, can book for a troop.
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		membersCanBook: boolean;
		/** Saves the choice; resolves to false when it was refused. */
		onchoose: (membersCanBook: boolean) => Promise<boolean>;
	}

	let { membersCanBook, onchoose }: Props = $props();

	let saving = $state(false);

	async function choose(select: HTMLSelectElement) {
		const previous = membersCanBook ? 'members' : 'leaders';
		saving = true;
		if (!(await onchoose(select.value === 'members'))) select.value = previous;
		saving = false;
	}
</script>

<label class="flex flex-wrap items-center gap-1.5 text-sm min-w-0 max-w-full">
	<span class="text-neutral-600">{m.page_profile_who_can_book_label()}</span>
	<select
		value={membersCanBook ? 'members' : 'leaders'}
		onchange={(e) => choose(e.currentTarget)}
		disabled={saving}
		class="border rounded px-2 py-1 text-sm min-w-0"
	>
		<option value="leaders">{m.page_profile_who_can_book_leaders()}</option>
		<option value="members">{m.page_profile_who_can_book_members()}</option>
	</select>
</label>
