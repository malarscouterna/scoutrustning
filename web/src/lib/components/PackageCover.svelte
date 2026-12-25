<script lang="ts">
	import type { PackageImage } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		image: PackageImage | null;
		/** Alt text; leave empty when the package name is shown right next to the cover. */
		alt?: string;
		/** `tile` fills its (square) parent; `detail` keeps the image's own proportions. */
		mode?: 'tile' | 'detail';
	}

	let { image, alt = '', mode = 'tile' }: Props = $props();

	// Like browse tiles: use the square variant, fall back to the thumbnail when it
	// is missing. Failures are tracked per file so a replaced cover retries.
	let squareFailedFor = $state<string | null>(null);
	let thumbFailedFor = $state<string | null>(null);

	let src = $derived.by(() => {
		if (!image) return null;
		const id = image.file_id;
		if (mode === 'tile' && squareFailedFor !== id) return `/api/v1/images/${id}_square.webp`;
		if (thumbFailedFor !== id) return `/api/v1/images/${id}_thumb.webp`;
		return null;
	});

	function handleError() {
		if (!image) return;
		if (mode === 'tile' && squareFailedFor !== image.file_id) squareFailedFor = image.file_id;
		else thumbFailedFor = image.file_id;
	}
</script>

{#if src}
	<img
		{src}
		{alt}
		class={mode === 'tile' ? 'h-full w-full object-cover' : 'max-h-48 max-w-full rounded object-contain'}
		loading="lazy"
		decoding="async"
		onerror={handleError}
	/>
{:else if mode === 'tile'}
	<span class="flex h-full w-full items-center justify-center bg-neutral-100 px-1 text-center text-xs text-neutral-500">
		{m.page_browse_no_image()}
	</span>
{/if}
