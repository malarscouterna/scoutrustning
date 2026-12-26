<script lang="ts">
	import { onDestroy, onMount, type Snippet } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		title: string;
		/** While true the dialog cannot be closed (a save is in progress). */
		busy?: boolean;
		children: Snippet;
		footer: Snippet;
		onClose: () => void;
	}

	let { title, busy = false, children, footer, onClose }: Props = $props();

	const uid = $props.id();
	let dialogEl = $state<HTMLDivElement | null>(null);
	let restoreFocusEl: HTMLElement | null = null;

	onMount(() => {
		restoreFocusEl = document.activeElement instanceof HTMLElement ? document.activeElement : null;
		dialogEl?.focus();
	});

	onDestroy(() => {
		restoreFocusEl?.focus();
		restoreFocusEl = null;
	});

	function close() {
		if (!busy) onClose();
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			close();
			return;
		}
		// Keep Tab inside the dialog while it is modal.
		if (e.key === 'Tab' && dialogEl) {
			const focusable = [
				...dialogEl.querySelectorAll<HTMLElement>(
					'button:not([disabled]), a[href], input:not([disabled]), select:not([disabled]), textarea:not([disabled]), summary'
				)
			];
			if (focusable.length === 0) return;
			const first = focusable[0];
			const last = focusable[focusable.length - 1];
			const active = document.activeElement;
			if (e.shiftKey && (active === first || active === dialogEl)) {
				e.preventDefault();
				last.focus();
			} else if (!e.shiftKey && active === last) {
				e.preventDefault();
				first.focus();
			}
		}
	}
</script>

<svelte:window onkeydown={onKeydown} />

<div class="fixed inset-0 z-50 flex items-end sm:items-start justify-center sm:pt-12 sm:px-4 print:hidden">
	<button type="button" class="absolute inset-0 bg-black/40" onclick={close} aria-label={m.btn_close()} tabindex="-1"></button>
	<div
		class="relative bg-white rounded-t-2xl sm:rounded-2xl w-full max-w-lg max-h-[85dvh] sm:max-h-[80vh] flex flex-col shadow-xl"
		role="dialog"
		aria-modal="true"
		aria-labelledby="{uid}-title"
		tabindex="-1"
		bind:this={dialogEl}
	>
		<div class="flex items-center justify-between gap-3 px-4 pt-4 pb-2 border-b">
			<h2 id="{uid}-title" class="font-semibold text-base">{title}</h2>
			<button type="button" onclick={close} disabled={busy} aria-label={m.btn_close()} class="text-neutral-400 hover:text-neutral-600 text-xl leading-none disabled:opacity-50">×</button>
		</div>
		<div class="overflow-y-auto flex-1 px-4 py-3 space-y-3">
			{@render children()}
		</div>
		<div class="flex flex-wrap gap-3 px-4 py-3 border-t">
			{@render footer()}
		</div>
	</div>
</div>
