<script lang="ts">
	import type { ApplyPackageResult } from '#lib/api/client.ts';
	import { msg } from '#lib/msg.ts';
	import * as m from '#lib/paraglide/messages.js';

	interface Props {
		result: ApplyPackageResult;
		packageName: string;
		reopened: boolean;
		onDismiss: () => void;
	}

	let { result, packageName, reopened, onDismiss }: Props = $props();

	let problems = $derived(result.items.filter((i) => i.reason !== ''));
	let tone = $derived(
		result.added === 0 ? 'bg-red-50 border-red-200 text-red-800'
			: problems.length > 0 ? 'bg-orange-50 border-orange-200 text-orange-900'
			: 'bg-green-50 border-green-200 text-green-800'
	);
</script>

<div class="border rounded p-3 mt-4 text-sm {tone}" role="status">
	<div class="flex items-start justify-between gap-3">
		<p class="font-medium">
			{#if result.added === 0}
				{m.package_result_none({ name: packageName })}
			{:else if problems.length > 0}
				{result.added === 1
					? m.package_result_partial_one({ count: String(result.added), name: packageName })
					: m.package_result_partial_many({ count: String(result.added), name: packageName })}
			{:else}
				{result.added === 1
					? m.package_result_all_one({ count: String(result.added), name: packageName })
					: m.package_result_all_many({ count: String(result.added), name: packageName })}
			{/if}
		</p>
		<button type="button" onclick={onDismiss} aria-label={m.btn_close()} class="text-lg leading-none shrink-0">×</button>
	</div>

	{#if result.items.length > 0}
		<ul class="mt-2 space-y-1">
			{#each result.items as item}
				<li>
					{item.commercial_name} - {item.location_name}: {m.package_result_line({ added: String(item.added), requested: String(item.requested) })}
					{#if item.in_booking > 0}
						<span class="block text-xs">{m.booking_already_count({ count: String(item.in_booking) })}</span>
					{/if}
					{#if item.reason}
						<span class="block text-xs">{msg(`package_reason_${item.reason}`) ?? item.reason}</span>
					{/if}
				</li>
			{/each}
		</ul>
	{/if}

	{#if reopened}
		<p class="mt-2 text-xs">{m.package_result_reopened()}</p>
	{/if}
</div>
