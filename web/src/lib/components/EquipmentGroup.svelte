<script lang="ts">
	import EquipmentGroupDetails from '#lib/components/EquipmentGroupDetails.svelte';
	import ImageZoomButton from '#lib/components/ImageZoomButton.svelte';
	import { isPreApproved, type EquipmentGroup, type EquipmentGrouping, type EquipmentView } from '#lib/equipment.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		group: EquipmentGroup;
		view: EquipmentView;
		grouping: EquipmentGrouping;
		cartActive: boolean;
		cartAvailable: number;
		inCart: number;
		/** Articles in the active booking. */
		cartArticleIds: Set<string>;
		adding: boolean;
		removing: boolean;
		managerMode: boolean;
		isManager: boolean;
		access: string;
		selectedArticles: Set<string>;
		isGroupSelected: boolean;
		/** Whether this card's details panel is open (grid view only). */
		gridExpanded?: boolean;
		/** id of the grid details panel, for aria-controls and focus management. */
		detailsId?: string;
		onToggleExpanded?: () => void;
		onToggleSelectGroup: () => void;
		onToggleSelectArticle: (id: string) => void;
		onAddToCart: () => void;
		onRemoveFromCart: () => void;
		onReport: (article: {
			id: string;
			name: string;
			isQuantityTracked?: boolean;
			groupTotal?: number;
		}) => void;
	}

	let {
		group,
		view,
		grouping,
		cartActive,
		cartAvailable,
		inCart,
		cartArticleIds,
		adding,
		removing,
		managerMode,
		isManager,
		access,
		selectedArticles,
		isGroupSelected,
		gridExpanded = false,
		detailsId,
		onToggleExpanded,
		onToggleSelectGroup,
		onToggleSelectArticle,
		onAddToCart,
		onRemoveFromCart,
		onReport
	}: Props = $props();

	let expanded = $state(false);
	let isExpanded = $derived(view === 'grid' ? gridExpanded : expanded);

	let representative = $derived(group.articles[0]);
	let imageId = $derived(representative?.image_ids?.[0] ?? null);
	// Failures are tracked per image id so a later data refresh with a different
	// image automatically retries the square variant instead of sticking to the
	// thumb fallback.
	let squareFailedFor = $state<string | null>(null);
	let thumbFailedFor = $state<string | null>(null);
	let imageMode = $derived.by((): 'square' | 'thumb' | 'none' => {
		if (!imageId) return 'none';
		if (squareFailedFor !== imageId) return 'square';
		if (thumbFailedFor !== imageId) return 'thumb';
		return 'none';
	});
	let imageSrc = $derived(
		!imageId
			? null
			: imageMode === 'square'
				? `/api/v1/images/${imageId}_square.webp`
				: imageMode === 'thumb'
					? `/api/v1/images/${imageId}_thumb.webp`
					: null
	);

	function handleImageError() {
		if (!imageId) return;
		if (imageMode === 'square') squareFailedFor = imageId;
		else if (imageMode === 'thumb') thumbFailedFor = imageId;
	}

	let approvalBadge = $derived.by(():
		| { label: string; variant: 'low-pre' | 'low' | 'high' }
		| null => {
		const level = group.approvalLevel;
		const preApproved = isPreApproved(level, access);
		if (level === 'none' && preApproved) return null;
		if (preApproved) {
			return { label: m.availability_pre_approved(), variant: 'low-pre' };
		}
		return {
			label: m.report_issue_requires_approval(),
			variant: access === 'personal' || level === 'high' ? 'high' : 'low'
		};
	});

	// Grid dot: in inventory mode it reflects the raw approval level; in booking
	// mode it reflects whether this cart's access is pre-approved.
	let approvalDot = $derived.by(() => {
		if (cartActive) {
			return isPreApproved(group.approvalLevel, access)
				? { className: 'bg-green-500', label: m.page_browse_approval_preapproved() }
				: { className: 'bg-red-500', label: m.page_browse_approval_requires() };
		}
		if (group.approvalLevel === 'high') {
			return { className: 'bg-red-500', label: m.page_browse_approval_dot_high() };
		}
		if (group.approvalLevel === 'low') {
			return { className: 'bg-orange-500', label: m.page_browse_approval_dot_low() };
		}
		return { className: 'bg-green-500', label: m.page_browse_approval_dot_none() };
	});

	// What the booking already holds is named, so "0 remaining" does not read as
	// taken by someone else.
	let bookingRemaining = $derived(
		[
			inCart > 0 ? m.booking_already_count({ count: String(inCart) }) : '',
			m.availability_remaining_count({ count: String(cartAvailable) })
		]
			.filter(Boolean)
			.join(' · ')
	);

	let availabilityLabel = $derived(
		cartActive
			? bookingRemaining
			: group.individuallyTracked
				? m.page_browse_available_individual({
						available: String(group.availableCount),
						total: String(group.nonArchivedCount)
					})
				: m.page_browse_available_quantity({
						available: String(group.availableCount),
						total: String(group.nonArchivedCount)
					})
	);
	let availabilityBadgeClass = $derived(
		group.individuallyTracked ? 'bg-blue-600 text-white' : 'bg-blue-100 text-blue-800'
	);
	let contextLine = $derived(
		grouping === 'category'
			? group.locationName
			: grouping === 'location'
				? group.categoryName
				: `${group.categoryName} · ${group.locationName}`
	);

	function toggleGroup() {
		if (view === 'grid') {
			onToggleExpanded?.();
			return;
		}
		expanded = !expanded;
	}
</script>

<div
	class="relative border rounded overflow-hidden {view === 'grid' ? 'flex flex-col' : ''} {view === 'grid' && !gridExpanded
		? 'h-full'
		: ''} {view === 'grid' && gridExpanded ? 'self-start ring-2 ring-blue-600' : ''}"
>
	{#if view === 'grid'}
		<div class="relative aspect-square w-full overflow-hidden bg-neutral-100">
			<button
				id={detailsId ? `${detailsId}-toggle` : undefined}
				type="button"
				onclick={toggleGroup}
				class="block h-full w-full focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 focus-visible:outline-none"
				aria-expanded={isExpanded}
				aria-controls={detailsId}
			>
				{#if imageSrc}
					<img
						src={imageSrc}
						alt=""
						class="h-full w-full {imageMode === 'square' ? 'object-cover' : 'object-contain'}"
						loading="lazy"
						decoding="async"
						onerror={handleImageError}
					/>
				{:else}
					<span class="flex h-full w-full items-center justify-center text-xs text-neutral-500">
						{m.page_browse_no_image()}
					</span>
				{/if}
				<span class="sr-only">{group.commercialName}</span>
			</button>

			{#if managerMode}
				<div class="absolute bottom-2 left-2 z-30 rounded bg-white/90 p-1">
					<input
						type="checkbox"
						checked={isGroupSelected}
						onclick={onToggleSelectGroup}
						class="h-4 w-4"
						aria-label={group.commercialName}
					/>
				</div>
			{/if}

			{#if imageId && imageSrc}
				<ImageZoomButton
					imageId={imageId}
					alt={representative?.commercial_name || representative?.common_name || ''}
					class="absolute left-2 top-2 z-30"
				/>
			{/if}

			{#if !isExpanded}
				<span class="pointer-events-none absolute right-2 top-2 z-20 flex items-center gap-1.5">
					<span
						class="h-2.5 w-2.5 shrink-0 rounded-full ring-2 ring-white/80 {approvalDot.className}"
						title={approvalDot.label}
						aria-hidden="true"
					></span>
					<span class="sr-only">{approvalDot.label}</span>
					{#if !cartActive}
						<span
							class="rounded px-1.5 py-0.5 text-[11px] font-medium tabular-nums {availabilityBadgeClass}"
						>
							{availabilityLabel}
						</span>
					{/if}
				</span>
			{/if}
		</div>
		{#if !isExpanded}
			<button
				type="button"
				onclick={toggleGroup}
				class="flex w-full flex-1 flex-wrap items-center gap-x-2 gap-y-1 p-2 text-left focus-visible:ring-2 focus-visible:ring-inset focus-visible:ring-blue-500 focus-visible:outline-none"
				aria-expanded={isExpanded}
				aria-controls={detailsId}
			>
				<span
					class="line-clamp-2 min-w-0 break-words text-xs font-medium leading-snug text-neutral-900"
				>
					{group.commercialName}
				</span>
				<span class="ml-auto min-w-0 truncate text-[11px] text-neutral-500">{contextLine}</span>
			</button>
		{/if}
		{#if cartActive}
			<div class="flex items-center justify-between gap-2 border-t bg-white px-2.5 py-1.5">
				<span
					class="text-xs {cartAvailable === 0 && inCart === 0
						? 'text-neutral-500'
						: group.individuallyTracked
							? 'text-blue-600'
							: 'text-blue-800'}"
				>
					{bookingRemaining}
				</span>
				<div class="flex items-center gap-2">
					{#if inCart > 0}
						<button
							type="button"
							onclick={onRemoveFromCart}
							disabled={removing}
							class="h-7 w-7 rounded border text-center text-sm font-bold hover:bg-neutral-50 disabled:cursor-not-allowed"
							aria-label={m.booking_items_decrease_aria()}
						>
							{removing ? '...' : '−'}
						</button>
						<span class="w-6 text-center text-sm font-medium">{inCart}</span>
					{/if}
					<button
						type="button"
						onclick={onAddToCart}
						disabled={cartAvailable === 0 || adding}
						class="h-7 min-w-7 rounded border px-2 text-center text-sm font-bold {cartAvailable > 0 ? 'hover:bg-blue-50' : 'text-neutral-300 disabled:cursor-not-allowed'}"
						aria-label={m.page_article_btn_add_to_booking()}
					>
						{adding ? '...' : '+'}
					</button>
				</div>
			</div>
		{/if}
	{:else}
		<div class="flex items-stretch">
			{#if managerMode}
				<div class="flex shrink-0 items-center pl-4">
					<input
						type="checkbox"
						checked={isGroupSelected}
						onclick={onToggleSelectGroup}
						class="shrink-0"
						aria-label={group.commercialName}
					/>
				</div>
			{/if}
			<button
				type="button"
				onclick={toggleGroup}
				class="flex-1 flex flex-wrap items-center justify-between gap-1 px-4 py-3 hover:bg-neutral-50 text-left min-w-0"
				aria-expanded={expanded}
			>
				<span class="flex items-center gap-2 min-w-0">
					<span class="font-medium">{group.commercialName}</span>
					<span class="text-sm text-neutral-500 ml-2">{contextLine}</span>
				</span>
				<span class="flex flex-wrap items-center gap-2 text-sm text-neutral-600">
					{#if approvalBadge?.variant === 'low-pre'}
						<span class="px-1.5 py-0.5 rounded text-xs" style="background:#fffbeb;color:#b45309;border:1px solid #fde68a">{approvalBadge.label}</span>
					{:else if approvalBadge?.variant === 'low'}
						<span class="px-1.5 py-0.5 rounded text-xs" style="background:#fef3c7;color:#92400e">{approvalBadge.label}</span>
					{:else if approvalBadge?.variant === 'high'}
						<span class="px-1.5 py-0.5 rounded text-xs" style="background:#fee2e2;color:#b91c1c">{approvalBadge.label}</span>
					{/if}
					<span class="px-2 py-0.5 rounded {cartActive && cartAvailable === 0 && inCart === 0
						? 'bg-neutral-200 text-neutral-500'
						: availabilityBadgeClass}">{availabilityLabel}</span>
					<span class="text-xs" aria-hidden="true">{expanded ? '▲' : '▼'}</span>
				</span>
			</button>
			{#if cartActive}
				{#if inCart > 0}
					<div class="border-l px-2 flex items-center gap-1 shrink-0">
						<button
							type="button"
							onclick={onRemoveFromCart}
							disabled={removing}
							class="w-7 h-7 rounded border text-center text-sm font-bold hover:bg-neutral-50 disabled:cursor-not-allowed"
							aria-label={m.booking_items_decrease_aria()}
						>
							{removing ? '...' : '−'}
						</button>
						<span class="w-6 text-center text-sm font-medium">{inCart}</span>
						<button
							type="button"
							onclick={onAddToCart}
							disabled={cartAvailable === 0 || adding}
							class="w-7 h-7 rounded border text-center text-sm font-bold {cartAvailable > 0 ? 'hover:bg-neutral-50' : 'text-neutral-300 disabled:cursor-not-allowed'}"
							aria-label={m.page_article_btn_add_to_booking()}
						>
							{adding ? '...' : '+'}
						</button>
					</div>
				{:else}
					<button
						type="button"
						onclick={onAddToCart}
						disabled={cartAvailable === 0 || adding}
						class="border-l px-4 flex items-center justify-center text-sm font-bold shrink-0 transition-colors
							{cartAvailable > 0 ? 'text-blue-700 hover:bg-blue-50' : 'text-neutral-300'}
							disabled:cursor-not-allowed"
						aria-label={m.page_article_btn_add_to_booking()}
					>
						{adding ? '...' : '+'}
					</button>
				{/if}
			{/if}
		</div>
	{/if}

	{#if view !== 'grid' && expanded}
		<div class="border-t bg-neutral-50 px-4 py-2">
			<EquipmentGroupDetails
				{group}
				showImage={!managerMode}
				{cartActive}
				{cartAvailable}
				{inCart}
				{cartArticleIds}
				{access}
				{managerMode}
				{isManager}
				{selectedArticles}
				{onToggleSelectArticle}
				{onReport}
			/>
		</div>
	{/if}
</div>
