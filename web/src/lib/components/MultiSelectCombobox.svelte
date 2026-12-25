<script module lang="ts">
	export interface ComboboxOption {
		id: string;
		label: string;
		/** Shown under the label and matched by the search as well. */
		tags?: string[];
	}
</script>

<script lang="ts">
	import { untrack } from 'svelte';

	interface Props {
		options: ComboboxOption[];
		/** Committed selection (for example from the URL). */
		selected: string[];
		/**
		 * Called with the new selection. While the list is open choices are only
		 * collected; they are applied once when it closes, so a slow update (a page
		 * reload) cannot interrupt the user mid-selection.
		 */
		onChange: (ids: string[]) => void;
		label: string;
		/** Shown in the closed field while nothing is selected. */
		placeholder: string;
		searchPlaceholder: string;
		noResults: string;
		clearLabel: string;
		doneLabel: string;
		toggleLabel: string;
		removeLabel: (label: string) => string;
	}

	let {
		options,
		selected,
		onChange,
		label,
		placeholder,
		searchPlaceholder,
		noResults,
		clearLabel,
		doneLabel,
		toggleLabel,
		removeLabel
	}: Props = $props();

	const uid = $props.id();
	const listId = `${uid}-list`;
	const optionId = (index: number) => `${uid}-opt-${index}`;

	let open = $state(false);
	let query = $state('');
	let activeIndex = $state(-1);
	let draft = $state<string[]>(untrack(() => [...selected]));

	let rootEl = $state<HTMLDivElement | null>(null);
	let inputEl = $state<HTMLInputElement | null>(null);

	// Follow the committed selection, but never while the user is choosing.
	$effect(() => {
		const next = [...selected];
		untrack(() => {
			if (!open) draft = next;
		});
	});

	let filtered = $derived.by(() => {
		const q = query.trim().toLowerCase();
		if (!q) return options;
		return options.filter(
			(opt) =>
				opt.label.toLowerCase().includes(q) || (opt.tags ?? []).some((t) => t.toLowerCase().includes(q))
		);
	});

	let chips = $derived(
		draft.map((id) => options.find((o) => o.id === id)).filter((o): o is ComboboxOption => o !== undefined)
	);

	function commit() {
		const same = draft.length === selected.length && draft.every((id) => selected.includes(id));
		if (!same) onChange([...draft]);
	}

	function openList() {
		if (open) return;
		open = true;
		const firstSelected = filtered.findIndex((o) => draft.includes(o.id));
		activeIndex = firstSelected >= 0 ? firstSelected : filtered.length > 0 ? 0 : -1;
	}

	function closeList() {
		if (!open) return;
		open = false;
		query = '';
		activeIndex = -1;
		commit();
	}

	function toggle(id: string) {
		draft = draft.includes(id) ? draft.filter((d) => d !== id) : [...draft, id];
	}

	function removeChip(id: string) {
		draft = draft.filter((d) => d !== id);
		if (!open) commit();
	}

	function clear() {
		draft = [];
		if (!open) commit();
	}

	function onInput(e: Event & { currentTarget: HTMLInputElement }) {
		query = e.currentTarget.value;
		if (!open) open = true;
		activeIndex = 0;
	}

	function onKeydown(e: KeyboardEvent) {
		if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
			e.preventDefault();
			if (!open) {
				openList();
				return;
			}
			if (filtered.length === 0) return;
			const step = e.key === 'ArrowDown' ? 1 : -1;
			activeIndex = (activeIndex + step + filtered.length) % filtered.length;
		} else if (e.key === 'Enter') {
			if (!open) return;
			e.preventDefault();
			const opt = filtered[activeIndex];
			if (opt) toggle(opt.id);
		} else if (e.key === 'Escape') {
			if (!open) return;
			e.preventDefault();
			e.stopPropagation();
			closeList();
		}
	}

	function onFocusOut(e: FocusEvent) {
		const next = e.relatedTarget;
		if (next instanceof Node && rootEl?.contains(next)) return;
		closeList();
	}

	function toggleOpen() {
		if (open) closeList();
		else openList();
		inputEl?.focus();
	}

	// Taps on non-focusable areas do not always blur the input (Safari), so also
	// close on any pointer press outside the component.
	$effect(() => {
		if (!open) return;
		const onPointerDown = (e: PointerEvent) => {
			if (e.target instanceof Node && !rootEl?.contains(e.target)) closeList();
		};
		document.addEventListener('pointerdown', onPointerDown);
		return () => document.removeEventListener('pointerdown', onPointerDown);
	});

	// Keep the keyboard-active option visible. Depends only on the index, so a
	// re-render with new option objects never moves the list under the user.
	$effect(() => {
		if (open && activeIndex >= 0) {
			document.getElementById(optionId(activeIndex))?.scrollIntoView({ block: 'nearest' });
		}
	});
</script>

<div class="relative" bind:this={rootEl} onfocusout={onFocusOut}>
	<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_no_static_element_interactions -->
	<div
		class="flex flex-wrap items-center gap-1 rounded border border-neutral-300 bg-white px-2 py-1 focus-within:border-blue-400"
		onclick={(e) => {
			if (e.target === e.currentTarget) {
				inputEl?.focus();
				openList();
			}
		}}
	>
		{#each chips as chip (chip.id)}
			<span class="inline-flex max-w-full items-center rounded-full border border-blue-300 bg-blue-50 pl-2.5 text-xs text-blue-800">
				<span class="truncate">{chip.label}</span>
				<button
					type="button"
					onclick={() => removeChip(chip.id)}
					aria-label={removeLabel(chip.label)}
					class="h-7 w-7 shrink-0 rounded-full leading-none hover:bg-blue-100"
				>×</button>
			</span>
		{/each}
		<input
			bind:this={inputEl}
			type="text"
			role="combobox"
			aria-expanded={open}
			aria-controls={listId}
			aria-haspopup="listbox"
			aria-autocomplete="list"
			aria-activedescendant={open && activeIndex >= 0 ? optionId(activeIndex) : undefined}
			aria-label={label}
			autocomplete="off"
			value={query}
			placeholder={open ? searchPlaceholder : draft.length === 0 ? placeholder : ''}
			oninput={onInput}
			onclick={openList}
			onkeydown={onKeydown}
			class="min-w-24 flex-1 border-0 bg-transparent py-1 text-sm outline-none"
		/>
		<button
			type="button"
			tabindex="-1"
			onclick={toggleOpen}
			aria-label={toggleLabel}
			class="h-7 w-7 shrink-0 text-xs text-neutral-500"
		><span aria-hidden="true">{open ? '▴' : '▾'}</span></button>
	</div>

	{#if open}
		<!-- Pressing inside the list must not move focus away from the input. -->
		<!-- svelte-ignore a11y_no_static_element_interactions -->
		<div
			class="absolute left-0 right-0 z-30 mt-1 rounded border border-neutral-300 bg-white shadow-lg sm:min-w-72"
			onmousedown={(e) => e.preventDefault()}
		>
			<ul
				id={listId}
				role="listbox"
				aria-multiselectable="true"
				aria-label={label}
				class="max-h-[min(16rem,50dvh)] overflow-y-auto overscroll-contain py-1"
			>
				{#each filtered as opt, i (opt.id)}
					{@const on = draft.includes(opt.id)}
					<!-- Keyboard use goes through the input (aria-activedescendant), so options take no focus. -->
					<!-- svelte-ignore a11y_click_events_have_key_events --><!-- svelte-ignore a11y_interactive_supports_focus -->
					<li
						id={optionId(i)}
						role="option"
						aria-selected={on}
						onclick={() => toggle(opt.id)}
						class="flex cursor-pointer items-start gap-2 px-3 py-2.5 text-sm {i === activeIndex ? 'bg-neutral-100' : ''}"
					>
						<span
							class="mt-0.5 flex h-4 w-4 shrink-0 items-center justify-center rounded border text-[11px] leading-none {on ? 'border-blue-700 bg-blue-700 text-white' : 'border-neutral-400'}"
							aria-hidden="true"
						>{on ? '✓' : ''}</span>
						<span class="min-w-0">
							<span class="block break-words">{opt.label}</span>
							{#if opt.tags && opt.tags.length > 0}
								<span class="mt-0.5 flex flex-wrap gap-1">
									{#each opt.tags as tag}
										<span class="rounded-full bg-neutral-100 px-2 py-0.5 text-[11px] text-neutral-600">{tag}</span>
									{/each}
								</span>
							{/if}
						</span>
					</li>
				{/each}
			</ul>
			{#if filtered.length === 0}
				<p class="px-3 py-3 text-sm text-neutral-500">{noResults}</p>
			{/if}
			<div class="flex items-center justify-between gap-3 border-t border-neutral-200 px-3 py-2">
				<button
					type="button"
					onclick={clear}
					disabled={draft.length === 0}
					class="py-1 text-xs text-blue-700 hover:underline disabled:opacity-50"
				>{clearLabel}</button>
				<button
					type="button"
					onclick={closeList}
					class="rounded bg-blue-700 px-4 py-1.5 text-sm text-white"
				>{doneLabel}</button>
			</div>
		</div>
	{/if}
</div>
