<script lang="ts">
	import { onDestroy } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		imageId: string;
		alt?: string;
		class?: string;
	}

	let { imageId, alt = '', class: className = '' }: Props = $props();

	let opening = false;
	let destroyed = false;
	let pswp: any = null;

	onDestroy(() => {
		destroyed = true;
		pswp?.destroy();
		pswp = null;
	});

	function getImageSize(src: string): Promise<{ width: number; height: number }> {
		return new Promise((resolve, reject) => {
			const image = new Image();
			image.onload = () => resolve({ width: image.naturalWidth, height: image.naturalHeight });
			image.onerror = () => reject(new Error('Could not load image'));
			image.src = src;
		});
	}

	async function open(event: MouseEvent) {
		event.preventDefault();
		event.stopPropagation();
		if (opening) return;
		opening = true;
		const src = `/api/v0/images/${imageId}.webp`;
		try {
			const { width, height } = await getImageSize(src);
			if (destroyed) return;
			const [{ default: PhotoSwipe }] = await Promise.all([
				import('photoswipe'),
				import('photoswipe/style.css')
			]);
			if (destroyed) return;
			pswp = new PhotoSwipe({
				dataSource: [{ src, width, height, alt }],
				pswpModule: () => import('photoswipe')
			});
			pswp.on('destroy', () => {
				pswp = null;
			});
			pswp.init();
		} catch {
			// The source image could not be loaded; leave the card unchanged.
		} finally {
			opening = false;
		}
	}
</script>

<button
	type="button"
	onclick={open}
	class="flex h-8 w-8 shrink-0 items-center justify-center rounded-full bg-black/35 p-0 text-white backdrop-blur-sm hover:bg-black/55 {className}"
	aria-label={m.page_browse_view_image()}
	title={m.page_browse_view_image()}
>
	<svg
		class="h-4 w-4"
		viewBox="0 0 24 24"
		fill="none"
		stroke="currentColor"
		stroke-width="2"
		stroke-linecap="round"
		stroke-linejoin="round"
		aria-hidden="true"
	>
		<path d="M8 3H5a2 2 0 0 0-2 2v3" />
		<path d="M16 3h3a2 2 0 0 1 2 2v3" />
		<path d="M8 21H5a2 2 0 0 1-2-2v-3" />
		<path d="M16 21h3a2 2 0 0 0 2-2v-3" />
	</svg>
</button>
