<script lang="ts">
	import type { PackageImage } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		image: PackageImage | null;
		/** Alt text; leave empty when the package name is shown right next to the cover. */
		alt?: string;
		/** `tile` fits the image inside its parent's box; `detail` is limited in height. */
		mode?: 'tile' | 'detail';
	}

	let { image, alt = '', mode = 'tile' }: Props = $props();

	// Always the thumbnail, which has the cover's own proportions (never the
	// blurred-fill square variant). Failure is tracked per file so a replaced
	// cover retries.
	let failedFor = $state<string | null>(null);

	let src = $derived(
		image && failedFor !== image.file_id ? `/api/v1/images/${image.file_id}_thumb.webp` : null
	);
</script>

{#if src}
	<img
		{src}
		{alt}
		class={mode === 'tile' ? 'h-full w-full object-contain' : 'max-h-48 max-w-full rounded object-contain'}
		loading="lazy"
		decoding="async"
		onerror={() => (failedFor = image?.file_id ?? null)}
	/>
{:else if mode === 'tile'}
	<span class="flex h-full w-full items-center justify-center bg-neutral-100 px-1 text-center text-xs text-neutral-500">
		{m.page_browse_no_image()}
	</span>
{/if}
