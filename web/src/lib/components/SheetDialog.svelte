<script lang="ts">
	import { onDestroy, onMount, type Snippet } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		title: string;
		/** While true the dialog cannot be closed (a save is in progress). */
		busy?: boolean;
		/** `large` is nearly full height and locks the page behind it. */
		size?: 'default' | 'large';
		children: Snippet;
		footer?: Snippet;
		onClose: () => void;
		/**
		 * Set while something is stacked on top of the dialog. Escape then closes
		 * that instead, and it looks after its own focus.
		 */
		onCloseStacked?: () => void;
	}

	let {
		title,
		busy = false,
		size = 'default',
		children,
		footer,
		onClose,
		onCloseStacked
	}: Props = $props();

	const uid = $props.id();
	let dialogEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	onMount(() => {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		dialogEl?.focus();

		if (size !== 'large') return;
		const root = document.documentElement;
		const { overflow, scrollbarGutter } = root.style;
		// Keep the space of a scrollbar that takes up width, so the page does not reflow.
		if (window.innerWidth > root.clientWidth) root.style.scrollbarGutter = 'stable';
		root.style.overflow = 'hidden';
		return () => Object.assign(root.style, { overflow, scrollbarGutter });
	});

	onDestroy(() => {
		restoreFocusEl?.focus();
		restoreFocusEl = null;
	});

	function close() {
		if (!busy) onClose();
	}

	function onKeydown(e: KeyboardEvent) {
		if (onCloseStacked) {
			if (e.key === 'Escape') onCloseStacked();
			return;
		}
		if (e.key === 'Escape') {
			close();
			return;
		}
		// Keep Tab inside the dialog while it is modal.
		if (e.key === 'Tab' && dialogEl) {
			const focusable = [
				...dialogEl.querySelectorAll<HTMLElement>(
					'button, a[href], input, select, textarea, summary'
				)
				// Leaves out disabled and hidden elements, which cannot take focus.
			].filter((el) => !el.matches(':disabled') && el.getClientRects().length > 0);
			if (focusable.length === 0) return;
			const first = focusable[0];
			const last = focusable[focusable.length - 1];
			const active = document.activeElement;
			// Focus is lost to the page when the focused control is replaced.
			const outside = !dialogEl.contains(active);
			if (e.shiftKey && (outside || active === first || active === dialogEl)) {
				e.preventDefault();
				last.focus();
			} else if (!e.shiftKey && (outside || active === last)) {
				e.preventDefault();
				first.focus();
			}
		}
	}
</script>

<svelte:window onkeydown={onKeydown} />

<div
	class="fixed inset-0 z-50 flex items-end sm:items-start justify-center sm:px-4 print:hidden {size === 'large' ? 'sm:pt-8' : 'sm:pt-12'}"
>
	<button type="button" class="absolute inset-0 bg-black/40" onclick={close} aria-label={m.btn_close()} tabindex="-1"></button>
	<div
		class="relative bg-white rounded-t-2xl sm:rounded-2xl w-full flex flex-col shadow-xl {size === 'large'
			? 'max-w-3xl h-[95dvh] sm:h-[calc(100dvh-4rem)]'
			: 'max-w-lg max-h-[85dvh] sm:max-h-[80vh]'}"
		role="dialog"
		aria-modal="true"
		aria-labelledby="{uid}-title"
		tabindex="-1"
		bind:this={dialogEl}
	>
		<div class="flex items-center justify-between gap-3 px-4 pt-4 pb-2 border-b">
			<h2 id="{uid}-title" class="font-semibold text-base min-w-0 break-words">{title}</h2>
			<button type="button" onclick={close} disabled={busy} aria-label={m.btn_close()} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none disabled:opacity-50">×</button>
		</div>
		<div class="overflow-y-auto overscroll-contain flex-1 px-4 py-3 space-y-3">
			{@render children()}
		</div>
		{#if footer}
			<div class="flex flex-wrap gap-3 px-4 py-3 border-t">
				{@render footer()}
			</div>
		{/if}
	</div>
</div>
