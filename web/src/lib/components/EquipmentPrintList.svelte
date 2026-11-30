<script lang="ts">
	import { ARTICLE_STATUS_ORDER } from '#lib/articles.ts';
	import {
		isPreApproved,
		type EquipmentGroup,
		type EquipmentSection
	} from '#lib/equipment.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		sections: EquipmentSection[];
		groupName: string;
		availabilityDate: string;
		cartActive: boolean;
		cartStart: string | null;
		cartEnd: string | null;
		cartAvailability: Map<string, number>;
		filterSummary: string;
		access: string;
	}

	let {
		sections,
		groupName,
		availabilityDate,
		cartActive,
		cartStart,
		cartEnd,
		cartAvailability,
		filterSummary,
		access
	}: Props = $props();

	let totalGroups = $derived(sections.reduce((sum, section) => sum + section.groups.length, 0));
	let printDate = $derived(
		cartActive && cartStart && cartEnd ? `${cartStart} – ${cartEnd}` : availabilityDate
	);

	function statusSummary(statuses: string[]): string {
		return ARTICLE_STATUS_ORDER
			.map((status) => {
				const count = statuses.filter((value) => value === status).length;
				return count > 0 ? `${count} ${msg(`article_status_${status}`) ?? status}` : '';
			})
			.filter(Boolean)
			.join(', ');
	}

	function availabilityCount(group: EquipmentGroup): number {
		return cartActive ? (cartAvailability.get(group.key) ?? 0) : group.availableCount;
	}

	function approvalLabel(level: string): string {
		if (level === 'none' && isPreApproved(level, access)) return '—';
		return isPreApproved(level, access)
			? m.page_browse_approval_preapproved()
			: m.page_browse_approval_requires();
	}
</script>

<div class="hidden print:block">
	<header class="mb-4 border-b border-neutral-300 pb-3">
		<div class="flex flex-wrap items-baseline justify-between gap-x-4 gap-y-1">
			<div>
				{#if groupName}
					<p class="text-xs uppercase tracking-wide text-neutral-500">{groupName}</p>
				{/if}
				<h1 class="text-lg font-bold">{m.page_browse_print_title()}</h1>
			</div>
			<p class="text-xs text-neutral-600">
				{m.page_browse_print_availability_date({ date: printDate })} ·
				{m.page_browse_print_count({ count: String(totalGroups) })}
			</p>
		</div>
		<p class="mt-1 text-[11px] leading-snug text-neutral-600">{filterSummary}</p>
	</header>

	{#if totalGroups === 0}
		<p class="text-sm text-neutral-500">{m.page_browse_print_empty()}</p>
	{:else}
		<div class="space-y-4">
			{#each sections as section (section.key)}
				{#if section.label}
					<h2 class="mb-1 border-b border-neutral-200 pb-1 text-sm font-semibold break-after-avoid">
						{section.label}
					</h2>
				{/if}
				<table class="w-full border-collapse text-left text-xs">
					<thead>
						<tr class="border-b border-neutral-300">
							<th class="py-1 pr-2 font-medium">{m.page_browse_print_equipment()}</th>
							<th class="py-1 pr-2 font-medium">{m.page_browse_print_category()}</th>
							<th class="py-1 pr-2 font-medium">{m.page_browse_print_location()}</th>
							<th class="py-1 pr-2 font-medium">{m.page_browse_print_status()}</th>
							<th class="py-1 pr-2 font-medium">{m.page_browse_print_approval()}</th>
							<th class="py-1 text-right font-medium">{m.page_browse_print_availability()}</th>
						</tr>
					</thead>
					<tbody>
						{#each section.groups as group (group.key)}
							<tr class="break-inside-avoid border-b border-neutral-200">
								<td class="py-1 pr-2 font-medium">{group.commercialName}</td>
								<td class="py-1 pr-2">{group.categoryName}</td>
								<td class="py-1 pr-2">{group.locationName}</td>
								<td class="py-1 pr-2">{statusSummary(group.articles.map((article) => article.status))}</td>
								<td class="py-1 pr-2">{approvalLabel(group.approvalLevel)}</td>
								<td class="py-1 text-right">{availabilityCount(group)}/{group.nonArchivedCount}</td>
							</tr>
						{/each}
					</tbody>
				</table>
			{/each}
		</div>
	{/if}
</div>
