<script lang="ts">
	import { onDestroy, onMount, type Snippet } from 'svelte';
	import type { EquipmentPackage } from '#lib/api/client.ts';
	import * as m from '#lib/paraglide/messages.js';
	import PackageDetail from './PackageDetail.svelte';

	interface Props {
		pkg: EquipmentPackage;
		showVisibility?: boolean;
		/** Extra buttons next to Close (for example Edit). */
		actions?: Snippet;
		onClose: () => void;
	}

	let { pkg, showVisibility = false, actions, onClose }: Props = $props();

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

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'Escape') {
			onClose();
			return;
		}
		// Keep Tab inside the dialog while it is modal.
		if (e.key === 'Tab' && dialogEl) {
			const focusable = [
				...dialogEl.querySelectorAll<HTMLElement>('button:not([disabled]), a[href], [tabindex]:not([tabindex="-1"])')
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
	<button type="button" class="absolute inset-0 bg-black/40" onclick={onClose} aria-label={m.btn_close()} tabindex="-1"></button>
	<div
		class="relative bg-white rounded-t-2xl sm:rounded-2xl w-full max-w-lg max-h-[85dvh] sm:max-h-[80vh] flex flex-col shadow-xl"
		role="dialog"
		aria-modal="true"
		aria-label={pkg.name}
		tabindex="-1"
		bind:this={dialogEl}
	>
		<div class="overflow-y-auto flex-1 px-4 py-4 space-y-3">
			<PackageDetail {pkg} {showVisibility} />
		</div>
		<div class="flex flex-wrap gap-3 px-4 py-3 border-t">
			{#if actions}{@render actions()}{/if}
			<button type="button" onclick={onClose} class="border rounded px-4 py-2 text-sm text-neutral-700">{m.btn_close()}</button>
		</div>
	</div>
</div>
