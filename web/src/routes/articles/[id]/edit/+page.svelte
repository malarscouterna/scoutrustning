<script lang="ts">
	import { goto } from '$app/navigation';
	import { page } from '$app/state';
	import { ApiError, createApiClient, type ArchiveConflict } from '#lib/api/client.ts';
	import ArchiveConflicts from '#lib/components/ArchiveConflicts.svelte';
	import { msg } from '#lib/msg.ts';
	import { articleStatusColors } from '#lib/styles.ts';
	import ArticleForm from '#lib/components/ArticleForm.svelte';
	import ImageViewer from '#lib/components/ImageViewer.svelte';
	import ImageUpload from '#lib/components/ImageUpload.svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { translateError } from '#lib/errors.ts';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
	const api = createApiClient();
	let user = $derived(data.user);

	let isGroupEdit = $derived(page.url.searchParams.get('group') === 'true');
	let error = $state('');
	let saving = $state(false);
	let conflicts = $state<ArchiveConflict[]>([]);
	let showItems = $state(false);
	let imageIds = $state<string[]>([]);
	let converting = $state(false);

	$effect(() => {
		imageIds = data.article.image_ids ?? [];
	});

	function statusBadgeClass(status: string): string {
		return articleStatusColors[status] ?? 'bg-neutral-100';
	}

	async function handleSubmit(articles: Record<string, unknown>[]) {
		saving = true;
		error = '';
		conflicts = [];
		try {
			const articleData = { ...articles[0] };
			const newCount = articleData._newCount as number | undefined;
			delete articleData._newCount;

			await api.updateArticle(data.article.id, articleData, isGroupEdit);

			if (newCount !== undefined) {
				await api.updateGroupCount({
					commercial_name: data.article.commercial_name,
					location_id: data.article.location_id,
					new_count: newCount
				});
			}

			goto('/browse');
		} catch (e) {
			error = translateError(e);
			if (e instanceof ApiError) conflicts = e.body.conflicts ?? [];
			saving = false;
		}
	}

	async function handleConvertTracking() {
		const toIndividual = !data.article.individually_tracked;
		const confirmMsg = toIndividual
			? m.article_form_convert_confirm_to_individual({ commercial_name: data.article.commercial_name })
			: m.article_form_convert_confirm_to_quantity();
		if (!confirm(confirmMsg)) return;
		converting = true;
		error = '';
		try {
			await api.convertTracking(data.article.id, toIndividual);
			goto('/browse');
		} catch (e) {
			error = translateError(e);
			converting = false;
		}
	}

	async function handleDelete() {
		if (!confirm(m.page_article_confirm_delete())) return;
		try {
			await api.deleteArticle(data.article.id);
			goto('/browse');
		} catch (e) {
			error = translateError(e);
		}
	}
</script>

<div class="max-w-2xl mx-auto p-4">
	<h1 class="text-heading-sm font-bold mt-2 mb-4">
		{m.page_article_edit_heading()} {isGroupEdit ? data.article.commercial_name || data.article.common_name : data.article.common_name}
	</h1>

	{#if data.article.commercial_name && data.article.location_id}
		<div class="mb-4">
			{#if imageIds.length > 0}
				<ImageViewer
					imageIds={imageIds}
					alt={data.article.commercial_name || data.article.common_name}
					commercialName={data.article.commercial_name}
					locationId={data.article.location_id}
					showMeta
					userId={user?.member_id ?? ''}
					isManager={true}
					editMode
					onDelete={(_, newIds) => {
						imageIds = newIds;
					}}
					onReorder={async (newIds) => {
						try {
							const result = await api.reorderProductImages(data.article.commercial_name, data.article.location_id, newIds);

							imageIds = result.image_ids;
						} catch {
							/* ignore */
						}
					}}
				/>
			{/if}
			<div class:mt-2={imageIds.length > 0}>
				<ImageUpload
					commercialName={data.article.commercial_name}
					locationId={data.article.location_id}
					imageIds={imageIds}
					userName={user?.name ?? ''}
					userGroup={user?.group_name ?? ''}
					onUpdate={(ids) => imageIds = ids}
				/>
			</div>
		</div>
	{/if}

	<ArticleForm
		mode="edit"
		locations={data.locations}
		categories={data.categories}
		initial={data.article}
		isManager={true}
		userName={user?.name ?? ''}
		userGroup={user?.group_name ?? ''}
		individuallyTrackedEdit={data.article.individually_tracked && !isGroupEdit}
		quantityTrackedEdit={isGroupEdit}
		groupCount={data.groupCount}
		submitLabel={m.btn_save()}
		onSubmit={handleSubmit}
		onCancel={() => goto('/browse')}
		error={error}
		saving={saving}
	/>

	{#if conflicts.length > 0}
		<div class="bg-amber-50 border border-amber-200 rounded p-3 mt-4 text-amber-800 text-sm" role="alert">
			<ArchiveConflicts {conflicts} />
		</div>
	{/if}

	{#if data.article.status === 'archived' && !isGroupEdit}
		<div class="mt-8 pt-4 border-t">
			<button onclick={handleDelete} class="text-sm text-red-600 underline">{m.page_article_btn_delete()}</button>
		</div>
	{/if}

	{#if isGroupEdit && data.groupItems && data.groupItems.length > 0}
		<div class="mt-6">
			<button onclick={() => showItems = !showItems} class="text-sm text-neutral-500 hover:text-neutral-700">
				{showItems ? `${m.page_article_hide_individuals_btn()} ▲` : `${m.page_article_show_individuals_btn()} (${data.groupItems.length} ${m.common_unit_count()}) ▼`}
			</button>
			{#if showItems}
				<div class="mt-2 border rounded divide-y divide-neutral-200 text-sm">
					{#each data.groupItems as item}
						<div class="px-3 py-2 flex flex-wrap items-center gap-x-4 gap-y-1">
							<span class="font-medium text-neutral-700 min-w-24">{item.common_name}</span>
							<span class="text-xs px-2 py-0.5 rounded {statusBadgeClass(item.status)}">{msg(`article_status_${item.status}`) ?? item.status}</span>
							{#if item.purchase_date}
								<span class="text-xs text-neutral-500">{m.page_article_purchased_label()} {item.purchase_date}</span>
							{/if}
							{#if item.purchase_price}
								<span class="text-xs text-neutral-500">{item.purchase_price} {m.common_currency()}</span>
							{/if}
						</div>
					{/each}
				</div>
			{/if}
		</div>
	{/if}

	{#if isGroupEdit || data.article.individually_tracked}
		<div class="mt-6 pt-4 border-t">
			<button
				onclick={handleConvertTracking}
				disabled={converting}
				class="text-sm text-neutral-500 underline disabled:opacity-50"
			>
				{converting
					? m.btn_saving()
					: data.article.individually_tracked
						? m.article_form_convert_to_quantity()
						: m.article_form_convert_to_individual()}
			</button>
		</div>
	{/if}
</div>
