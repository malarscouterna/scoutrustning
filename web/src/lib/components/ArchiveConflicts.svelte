<script lang="ts">
	import type { ArchiveConflict } from '#lib/api/client.ts';

	let { conflicts }: { conflicts: ArchiveConflict[] } = $props();
</script>

<ul class="mt-1 list-disc list-inside">
	{#each conflicts as conflict (conflict.article_id + '|' + conflict.booking_id)}
		<li>
			<a href="/bookings/{conflict.booking_id}" class="underline">{conflict.article_name} - {conflict.booking_team} ({conflict.booking_dates})</a>
		</li>
	{/each}
</ul>
