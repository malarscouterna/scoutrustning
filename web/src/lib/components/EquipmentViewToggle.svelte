<script lang="ts">
	import {
		resolveSortForGrouping,
		resolvedApprovalFilter,
		type EquipmentApprovalFilter,
		type EquipmentGrouping,
		type EquipmentSort,
		type EquipmentView
	} from '#lib/equipment.ts';
	import { currentEquipmentUrl } from '#lib/equipmentUrl.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		view: EquipmentView;
		grouping: EquipmentGrouping;
		sort: EquipmentSort;
		approval: EquipmentApprovalFilter;
		available: boolean;
		cartActive: boolean;
		personal: boolean;
		/** Offers the manager-only manage mode as a third option. */
		allowManage?: boolean;
		onViewChange: (value: EquipmentView) => void;
	}

	let { view, grouping, sort, approval, available, cartActive, personal, allowManage = false, onViewChange }: Props =
		$props();

	const chipBase =
		'inline-flex cursor-pointer items-center gap-1.5 rounded-full border px-3 py-1 text-xs';
	const chipSelected = 'border-blue-300 bg-blue-50 text-blue-800';
	const chipIdle = 'border-neutral-300 text-neutral-600 hover:bg-neutral-50';

	function viewHref(target: EquipmentView): string {
		const url = currentEquipmentUrl();
		const params = url.searchParams;
		if (target === 'list') params.delete('view');
		else params.set('view', target);
		if (grouping === 'category') params.delete('group');
		else params.set('group', grouping);
		const normalizedSort = resolveSortForGrouping(sort, grouping);
		if (normalizedSort === 'name') params.delete('sort');
		else params.set('sort', normalizedSort);
		if (available) params.set('available', 'true');
		else params.delete('available');
		if (approval === resolvedApprovalFilter(null, cartActive, personal)) params.delete('approval');
		else params.set('approval', approval);
		return `${url.pathname}${url.search}`;
	}

	function handleViewClick(event: MouseEvent, target: EquipmentView) {
		// Let modified/middle clicks and anything already handled fall through to
		// the real link. Normal clicks update local state first, then mirror in the
		// background.
		if (
			event.defaultPrevented ||
			event.button !== 0 ||
			event.metaKey ||
			event.ctrlKey ||
			event.shiftKey ||
			event.altKey
		) {
			return;
		}
		event.preventDefault();
		onViewChange(target);
	}
</script>

<div class="flex items-center gap-1" role="group" aria-label={m.page_browse_filter_view()}>
	<a
		href={viewHref('list')}
		onclick={(event) => handleViewClick(event, 'list')}
		data-sveltekit-preload-data="off"
		aria-current={view === 'list' ? 'page' : undefined}
		class="{chipBase} {view === 'list' ? chipSelected : chipIdle}"
	>
		{m.page_browse_view_list()}
	</a>
	<a
		href={viewHref('grid')}
		onclick={(event) => handleViewClick(event, 'grid')}
		data-sveltekit-preload-data="off"
		aria-current={view === 'grid' ? 'page' : undefined}
		class="{chipBase} {view === 'grid' ? chipSelected : chipIdle}"
	>
		{m.page_browse_view_grid()}
	</a>
	{#if allowManage}
		<a
			href={viewHref('manage')}
			onclick={(event) => handleViewClick(event, 'manage')}
			data-sveltekit-preload-data="off"
			aria-current={view === 'manage' ? 'page' : undefined}
			class="{chipBase} {view === 'manage' ? chipSelected : chipIdle}"
		>
			{m.page_browse_manage_mode()}
		</a>
	{/if}
</div>
