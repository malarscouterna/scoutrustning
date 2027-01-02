<script lang="ts">
	import PackagesTab from '#lib/components/PackagesTab.svelte';
	import type { PageData } from './$types';

	let { data }: { data: PageData } = $props();
</script>

{#if data.user}
	<PackagesTab user={data.user} />
{/if}
