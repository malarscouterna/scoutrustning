<script lang="ts">
	import type { Snippet } from 'svelte';
	import type { EquipmentPackage } from '#lib/api/client.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageCover from './PackageCover.svelte';

	interface Props {
		pkg: EquipmentPackage;
		/** Shows the access level the package is visible from (for people who manage packages). */
		showVisibility?: boolean;
		/** Replaces the plain list of lines (for example to choose among them). */
		lines?: Snippet;
	}

	let { pkg, showVisibility = false, lines }: Props = $props();
</script>

{#if pkg.image}
	<div class="flex justify-center">
		<PackageCover image={pkg.image} alt={pkg.image.title || pkg.name} mode="detail" />
	</div>
{/if}
<div>
	<h3 class="font-medium text-base break-words">
		{pkg.name}
		{#if pkg.archived}
			<span class="ml-1 text-xs font-normal border rounded px-1.5 py-0.5 text-neutral-500">{m.article_status_archived()}</span>
		{/if}
	</h3>
	{#if pkg.tags.length > 0}
		<div class="mt-1 flex flex-wrap gap-1">
			{#each pkg.tags as tag}
				<span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">{tag}</span>
			{/each}
		</div>
	{/if}
	{#if pkg.description}
		<p class="text-sm text-neutral-600 mt-2 break-words">{pkg.description}</p>
	{/if}
	{#if showVisibility}
		<p class="text-xs text-neutral-500 mt-2">{m.package_visible_to({ level: msg(`team_access_${pkg.visibility}`) ?? pkg.visibility })}</p>
	{/if}
</div>
<div>
	<h4 class="text-sm font-medium mb-1">{m.package_lines_heading()}</h4>
	{#if pkg.items.length === 0}
		<p class="text-xs text-neutral-500">{m.package_picker_no_lines()}</p>
	{:else if lines}
		{@render lines()}
	{:else}
		<ul class="space-y-1">
			{#each pkg.items as item (item.id)}
				<li class="text-sm" class:text-neutral-400={item.stale}>
					<span class="font-medium">{item.quantity} ×</span>
					{item.commercial_name}
					<span class="text-xs text-neutral-500">- {item.location_name}</span>
					{#if item.stale}
						<span class="block text-xs text-orange-600">{m.package_picker_line_stale()}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}
</div>
