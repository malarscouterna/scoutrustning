<script lang="ts">
	import type { EquipmentPackage, PackageVisibility } from '#lib/api/client.ts';
	import { msg } from '#lib/msg.ts';
	import { MAX_PACKAGE_TAGS, mergeTags } from '#lib/packageTags.ts';
	import { accessAtLeast, type User } from '#lib/user.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		user: User;
		name: string;
		description: string;
		visibility: PackageVisibility;
		tags: string[];
		/** Text typed in the tag field but not yet added; include it with `mergeTags` on save. */
		tagInput: string;
		/** Existing packages, whose tags are offered as suggestions. */
		packages: EquipmentPackage[];
	}

	let {
		user,
		name = $bindable(),
		description = $bindable(),
		visibility = $bindable(),
		tags = $bindable(),
		tagInput = $bindable(),
		packages
	}: Props = $props();

	const uid = $props.id();
	const levels: PackageVisibility[] = ['view', 'book', 'trusted', 'manager'];
	// A package may not be made visible above the editor's own access level.
	let visibilityOptions = $derived(levels.filter((l) => accessAtLeast(user.max_access, l)));

	// Tags already used in the group, offered as suggestions (the server reuses their spelling).
	let tagSuggestions = $derived.by(() => {
		const taken = new Set(tags.map((t) => t.toLowerCase()));
		const seen = new Map<string, string>();
		for (const pkg of packages) {
			for (const tag of pkg.tags) {
				if (!taken.has(tag.toLowerCase()) && !seen.has(tag.toLowerCase())) seen.set(tag.toLowerCase(), tag);
			}
		}
		return [...seen.values()].sort((a, b) => a.localeCompare(b, 'sv'));
	});

	function onTagKeydown(e: KeyboardEvent) {
		// Enter and comma add a tag; Enter must never submit the package form.
		if (e.key === 'Enter' || e.key === ',') {
			e.preventDefault();
			tags = mergeTags(tags, tagInput);
			tagInput = '';
		}
	}

	function removeTag(tag: string) {
		tags = tags.filter((t) => t !== tag);
	}
</script>

<div>
	<label for="{uid}-name" class="block text-sm font-medium mb-1">{m.package_name_label()}</label>
	<input id="{uid}-name" type="text" bind:value={name} maxlength="200" required class="w-full border rounded px-3 py-2 text-sm" />
</div>

<div>
	<label for="{uid}-description" class="block text-sm font-medium mb-1">{m.package_description_label()}</label>
	<textarea id="{uid}-description" bind:value={description} maxlength="2000" rows="3" class="w-full border rounded px-3 py-2 text-sm"></textarea>
</div>

<div>
	<label for="{uid}-visibility" class="block text-sm font-medium mb-1">{m.package_visibility_label()}</label>
	<select id="{uid}-visibility" bind:value={visibility} class="border rounded px-2 py-1.5 text-sm">
		{#each visibilityOptions as level}
			<option value={level}>{msg(`team_access_${level}`) ?? level}</option>
		{/each}
	</select>
	<p class="text-xs text-neutral-500 mt-1">{m.package_visibility_help()}</p>
</div>

<div>
	<label for="{uid}-tags" class="block text-sm font-medium mb-1">{m.package_tags_label()}</label>
	{#if tags.length > 0}
		<ul class="flex flex-wrap gap-1.5 mb-2">
			{#each tags as tag (tag)}
				<li class="inline-flex items-center gap-1 rounded-full bg-neutral-100 pl-3 pr-1 py-0.5 text-xs text-neutral-700">
					{tag}
					<button type="button" onclick={() => removeTag(tag)} aria-label={m.package_tag_remove_aria({ tag })} class="rounded-full w-5 h-5 leading-none text-neutral-500 hover:bg-neutral-200">×</button>
				</li>
			{/each}
		</ul>
	{/if}
	<input
		id="{uid}-tags"
		type="text"
		list="{uid}-tag-suggestions"
		bind:value={tagInput}
		onkeydown={onTagKeydown}
		maxlength="40"
		disabled={tags.length >= MAX_PACKAGE_TAGS}
		class="w-full border rounded px-3 py-2 text-sm disabled:opacity-50"
	/>
	<datalist id="{uid}-tag-suggestions">
		{#each tagSuggestions as tag}<option value={tag}></option>{/each}
	</datalist>
	<p class="text-xs text-neutral-500 mt-1">{m.package_tags_hint()}</p>
</div>
