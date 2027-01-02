<script lang="ts">
	import { onMount } from 'svelte';
	import { browser } from '$app/env';
	import { createApiClient } from '#lib/api/client.ts';
	import { translateError } from '#lib/errors.ts';
	import * as m from '#lib/paraglide/messages.js';

	const api = createApiClient();

	let myImages = $state<{ id: string; file_id: string; title: string; description: string; format: string; shared: boolean; created_at: string; own_group_count: number; other_group_count: number }[]>([]);
	let myImagesLoaded = $state(false);
	let expandedImageId = $state<string | null>(null);
	let expandedArticles = $state<{ commercial_name: string; location_name: string; article_id: string }[]>([]);
	// A package the user cannot see comes back with a null id and name.
	let expandedPackages = $state<{ id: string | null; name: string | null }[]>([]);

	let editingMyImage = $state<typeof myImages[0] | null>(null);
	let editMyTitle = $state('');
	let editMyDescription = $state('');
	let editMyShared = $state(false);
	let editMyAttribution = $state('');
	let editMySaving = $state(false);
	let editMyError = $state('');

	function startEditMyImage(img: typeof myImages[0]) {
		editingMyImage = img;
		editMyTitle = img.title;
		editMyDescription = img.description;
		editMyShared = img.shared;
		editMyAttribution = '';
		editMyError = '';
	}

	async function saveEditMyImage() {
		if (!editingMyImage) return;
		editMySaving = true;
		editMyError = '';
		try {
			await api.updateProductImage(editingMyImage.id, {
				title: editMyTitle,
				description: editMyDescription,
				shared: editMyShared,
				attribution: editMyAttribution,
			});

			myImages = myImages.map((i) => i.id === editingMyImage!.id
				? {
					...i,
					title: editMyTitle,
					description: editMyDescription,
					shared: editMyShared
				}
				: i);

			editingMyImage = null;
		} catch (e: any) {
			editMyError = translateError(e);
		} finally {
			editMySaving = false;
		}
	}

	async function loadMyImages() {
		if (myImagesLoaded) return;
		try {
			myImages = await api.listMyImages();
		} catch { /* ignore */ }
		myImagesLoaded = true;
	}

	async function toggleImageDetail(img: typeof myImages[0]) {
		if (expandedImageId === img.id) {
			expandedImageId = null;
			return;
		}
		expandedImageId = img.id;
		const [articles, usedByPackages] = await Promise.all([
			api.listArticlesUsingImage(img.id).catch(() => []),
			api.listPackagesUsingImage(img.id).catch(() => [])
		]);
		expandedArticles = articles;
		expandedPackages = usedByPackages;
	}

	function openFullscreen(img: { file_id: string; format: string }) {
		if (!browser) return;
		const dims: Record<string, { w: number; h: number }> = {
			landscape: { w: 2560, h: 1920 },
			portrait:  { w: 1920, h: 2560 },
			square:    { w: 2048, h: 2048 },
		};
		const d = dims[img.format] ?? { w: 1920, h: 1440 };
		import('photoswipe').then((pswpModule) => {
			import('photoswipe/style.css');
			const pswp = new pswpModule.default({
				dataSource: [{ src: `/api/v1/images/${img.file_id}.webp`, width: d.w, height: d.h }],
				index: 0,
				padding: { top: 20, bottom: 40, left: 0, right: 0 },
			});
			pswp.init();
		});
	}

	let deletingImageId = $state<string | null>(null);

	async function deleteMyImage(img: typeof myImages[0]) {
		if (deletingImageId) return;
		deletingImageId = img.id;
		try {
			// Packages that use the image as cover lose it, so the confirmation
			// must name them. Wait for the answer before asking.
			let usedByPackages: { id: string | null; name: string | null }[] | null = null;
			try {
				usedByPackages = await api.listPackagesUsingImage(img.id);
			} catch {
				usedByPackages = null;
			}

			const totalRefs = img.own_group_count + img.other_group_count;
			let confirmMsg = m.page_profile_delete_image_confirm();
			if (totalRefs > 1) {
				const parts: string[] = [];
				if (img.own_group_count > 1) parts.push(m.page_profile_image_in_own_group({ count: String(img.own_group_count - 1) }));
				if (img.other_group_count > 0) parts.push(m.page_profile_image_in_other_groups({ count: String(img.other_group_count) }));
				confirmMsg = m.page_profile_image_delete_used({ refs: parts.join(' & ') });
			}

			const notes: string[] = [];
			if (usedByPackages === null) {
				notes.push(m.page_profile_image_delete_covers_unknown());
			} else {
				const names = usedByPackages.flatMap((p) => (p.name ? [p.name] : []));
				if (names.length > 0) notes.push(m.page_profile_image_delete_covers({ names: names.join(', ') }));
				if (usedByPackages.some((p) => !p.name)) notes.push(m.page_profile_image_delete_covers_hidden());
			}
			if (!confirm([...notes, confirmMsg].join('\n\n'))) return;

			await api.deleteMyImage(img.id);
			myImages = myImages.filter((i) => i.id !== img.id);
			if (expandedImageId === img.id) expandedImageId = null;
		} catch (e: any) {
			alert(translateError(e));
		} finally {
			deletingImageId = null;
		}
	}

	onMount(() => {
		loadMyImages();
	});
</script>

<section class="mb-6 border rounded-lg p-4">
	<h2 class="font-medium mb-3">{m.page_profile_images_heading()}</h2>

	{#if !myImagesLoaded}
		<p class="text-sm text-neutral-400">{m.btn_loading()}</p>
	{:else if myImages.length === 0}
		<p class="text-sm text-neutral-500">{m.page_profile_images_empty()}</p>
	{:else}
<p class="text-xs text-neutral-400 mb-2">{myImages.length} {myImages.length === 1 ? m.page_profile_image_singular() : m.page_profile_image_plural()}</p>
		{#if editingMyImage}
	<div class="border rounded-lg p-4 bg-white space-y-3 mb-4">
				<div class="flex items-start gap-4">
			<img src="/api/v1/images/{editingMyImage.file_id}_thumb.webp" alt={editingMyImage.title} class="h-32 rounded object-contain shrink-0" />
					<div class="flex-1 space-y-3 min-w-0">
						<label class="block">
							<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_image_title_label()}</span>
					<input type="text" bind:value={editMyTitle} class="border rounded px-2 py-1.5 text-sm w-full" />
						</label>
						<label class="block">
							<span class="text-sm text-neutral-600 block mb-1">{m.lbl_description()}</span>
					<textarea bind:value={editMyDescription} rows={2} class="border rounded px-2 py-1.5 text-sm w-full"></textarea>
						</label>
						<label class="block">
							<span class="text-sm text-neutral-600 block mb-1">{m.page_profile_image_photographer_label()}</span>
					<input type="text" bind:value={editMyAttribution} class="border rounded px-2 py-1.5 text-sm w-full" />
						</label>
						<label class="flex items-center gap-2 text-sm">
							<input type="checkbox" bind:checked={editMyShared} />
							{m.page_profile_image_share_label()}
						</label>
					</div>
				</div>
				{#if editMyError}
					<p class="text-xs text-red-600">{editMyError}</p>
				{/if}
				<div class="flex gap-2">
			<button type="button" onclick={saveEditMyImage} disabled={editMySaving} class="text-sm bg-blue-700 text-white px-4 py-2 rounded disabled:opacity-50">{editMySaving ? m.btn_saving() : m.btn_save()}</button>
			<button type="button" onclick={() => editingMyImage = null} class="text-sm text-neutral-500 underline">{m.btn_cancel()}</button>
				</div>
			</div>
		{/if}
		<div class="flex flex-wrap gap-3">
			{#each myImages as img}
		<div class="border rounded overflow-hidden w-[calc(33.333%-0.5rem)]">
			<button type="button" onclick={() => openFullscreen(img)} class="w-full cursor-zoom-in">
						<img
							src="/api/v1/images/{img.file_id}_thumb.webp"
							alt={img.title || m.page_profile_image_no_title()}
							class="w-full h-[160px] rounded-t object-contain bg-neutral-50"
							loading="lazy"
						/>
					</button>
					<div class="px-2 py-1.5">
						<p class="text-xs font-medium truncate">{img.title || m.page_profile_image_no_title()}</p>
						{#if img.shared}
					<span class="text-[10px] bg-blue-100 text-blue-700 px-1 rounded">{m.page_profile_image_shared_badge()}</span>
						{/if}
						<div class="flex gap-1.5 mt-1">
					<button type="button" onclick={() => toggleImageDetail(img)} class="text-[11px] text-blue-700 border border-blue-200 bg-blue-50 rounded px-1.5 py-0.5 hover:bg-blue-100">
						{expandedImageId === img.id ? m.page_profile_btn_hide() : m.page_profile_btn_details()}
							</button>
					<button type="button" onclick={() => startEditMyImage(img)} class="text-[11px] text-blue-700 border border-blue-200 bg-blue-50 rounded px-1.5 py-0.5 hover:bg-blue-100">{m.btn_edit()}</button>
						</div>
					</div>

					{#if expandedImageId === img.id}
						<div class="border-t px-2 py-2 space-y-2 bg-neutral-50">

							{#if img.description}
								<p class="text-xs text-neutral-600">{img.description}</p>
							{/if}

							<p class="text-[10px] text-neutral-400">
						{img.format === 'landscape' ? m.page_profile_image_orientation_landscape() : img.format === 'portrait' ? m.page_profile_image_orientation_portrait() : m.page_profile_image_orientation_square()}
						· {new Date(img.created_at).toLocaleDateString('sv')}
							</p>

							{#if expandedArticles.length > 0 || expandedPackages.length > 0}
								<div>
									<span class="text-[10px] font-medium text-neutral-500">{m.page_profile_image_used_on()}</span>
									{#each expandedArticles as a}
								<a href="/articles/{a.article_id}" class="block text-[10px] text-blue-700 hover:underline">{a.commercial_name} — {a.location_name}</a>
									{/each}
									{#each expandedPackages as p, index (p.id ?? `hidden-${index}`)}
										<span class="block text-[10px] text-neutral-600">{p.name ? m.package_used_as_cover({ name: p.name }) : m.package_used_as_cover_hidden()}</span>
									{/each}
								</div>
							{:else}
								<p class="text-[10px] text-neutral-400">{m.page_profile_image_not_linked()}</p>
							{/if}

							{#if img.other_group_count > 0}
						<p class="text-[10px] text-neutral-400">{m.page_profile_image_other_groups({ count: String(img.other_group_count) })}</p>
							{/if}

					<button type="button" onclick={() => deleteMyImage(img)} disabled={deletingImageId !== null} class="text-[10px] text-red-600 hover:underline disabled:opacity-50">{m.page_profile_btn_delete_image()}</button>
						</div>
					{/if}
				</div>
			{/each}
		</div>
	{/if}
</section>
