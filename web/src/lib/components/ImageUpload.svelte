<script lang="ts">
	import ImageUploadDialog from './ImageUploadDialog.svelte';
	import SharedImageBrowser from './SharedImageBrowser.svelte';
	import { createApiClient } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		commercialName: string;
		locationId: string;
		imageIds: string[];
		userName: string;
		userGroup: string;
		onUpdate: (newIds: string[]) => void;
	}

	let { commercialName, locationId, imageIds, userName, userGroup, onUpdate }: Props = $props();

	const api = createApiClient();

	let showUploadDialog = $state(false);
	let showBrowser = $state(false);


	function handleUploadComplete(result: { image_ids: string[] }) {
		showUploadDialog = false;
		onUpdate(result.image_ids);
	}

	function handleBrowseComplete(result: { image_ids: string[] }) {
		showBrowser = false;
		onUpdate(result.image_ids);
	}
</script>

<div class="space-y-2">
	{#if imageIds.length === 0}
		<div class="rounded-lg border border-dashed border-neutral-300 bg-neutral-50 px-3 py-2">
			<p class="text-xs font-medium text-neutral-600">{m.image_upload_empty_title()}</p>
			<p class="text-xs text-neutral-500 mt-0.5">{m.image_upload_empty_hint()}</p>
		</div>
	{/if}

	<div class="flex flex-wrap gap-2">
		<button
			type="button"
			onclick={() => showUploadDialog = true}
			class="inline-flex items-center gap-2 text-sm text-blue-700 border border-blue-200 bg-blue-50 rounded px-3 py-1.5 cursor-pointer hover:bg-blue-100"
		>{m.image_upload_btn_upload()}</button>
		<button
			type="button"
			onclick={() => showBrowser = true}
			class="inline-flex items-center gap-2 text-sm text-neutral-600 border border-neutral-200 bg-neutral-50 rounded px-3 py-1.5 cursor-pointer hover:bg-neutral-100"
		>{m.image_upload_btn_browse()}</button>
	</div>

</div>

{#if showUploadDialog}
	<ImageUploadDialog
		defaultTitle={`${commercialName} ${imageIds.length + 1}`}
		upload={(blob, meta) => api.uploadProductImage(blob, commercialName, locationId, meta)}
		{userName}
		{userGroup}
		onComplete={handleUploadComplete}
		onCancel={() => showUploadDialog = false}
	/>
{/if}

{#if showBrowser}
	<SharedImageBrowser
		matchName={commercialName}
		defaultTitle={`${commercialName} ${imageIds.length + 1}`}
		add={(sourceId, title, description) => api.addFromShared(sourceId, commercialName, locationId, title, description)}
		existingFileIds={imageIds}
		onComplete={handleBrowseComplete}
		onCancel={() => showBrowser = false}
	/>
{/if}
