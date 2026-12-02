<script lang="ts">
	import '../app.css';
	import { page } from '$app/state';
	import { goto } from '$app/navigation';
	import { onMount } from 'svelte';
	import * as m from '#lib/paraglide/messages.js';
	import { cart } from '#lib/stores/cart.svelte.ts';
	import DevPersonaSwitcher from '#lib/components/DevPersonaSwitcher.svelte';
	import FloatingCart from '#lib/components/FloatingCart.svelte';
	import UserAvatar from '#lib/components/UserAvatar.svelte';
	import UserInfoCard from '#lib/components/UserInfoCard.svelte';
	import ContactManagersModal from '#lib/components/ContactManagersModal.svelte';


	let { children, data } = $props();

	onMount(() => {
		cart.hydrate();
	});

	interface Section { label: string; href: string }

	let section = $derived.by((): Section | null => {
		const path = page.url.pathname;
		if (path.startsWith('/bookings') || path.startsWith('/book')) return { label: 'Bokningar', href: '/bookings' };
		if (path.startsWith('/issues')) return { label: 'Ärenden', href: '/issues' };
		if (path.startsWith('/browse') || path.startsWith('/articles')) return { label: 'Utrustning', href: '/browse' };
		return null;
	});

	// True when we're on the section's own index page (the breadcrumb leaf, not a sub-page)
	let onSectionRoot = $derived(section !== null && page.url.pathname === section.href);

	// /welcome and /join have their own handling of the "logged in, unmapped group" state
	// (join CTA, demo link, the join form itself) - this layout's generic contact-your-manager
	// box must not intercept them, or those pages' own content never renders.
	let isPublicUnmappedPage = $derived(page.url.pathname === '/welcome' || page.url.pathname === '/join');

	let profileCardOpen = $state(false);
	let contactModalOpen = $state(false);

	// Public pages that already handle their own footer/contact affordances.
	let hideFooter = $derived(
		page.url.pathname === '/welcome' || page.url.pathname === '/join' || page.url.pathname === '/gdpr'
	);

	$effect(() => {
		if (!data.user && data.oidcName && page.url.pathname !== '/welcome' && page.url.pathname !== '/join') {
			goto('/welcome');
		}
	});

</script>

<svelte:head>
	<title>{data.demo ? 'Demo Scoutrustning' : data.dev ? 'Dev Scoutrustning' : 'Scoutrustning'}</title>
</svelte:head>

{#if data.demo}
	<a href="/guide" class="block bg-adventurerorange-100 border-b border-adventurerorange-300 text-adventurerorange-900 text-center text-sm py-2 px-4 font-medium hover:bg-adventurerorange-200 print:hidden">
		🏕️ Demo — detta är en testmiljö. Bokningar och data kan återställas när som helst.
	</a>
{/if}

{#if !data.user && data.dev && !isPublicUnmappedPage}
	<!-- Only reachable when the selected/default dev persona failed to resolve via /me
	     (misconfigured dev-personas.json, API down, etc.) - a local debugging aid, not
	     the "unmapped group" case, which /welcome and /join handle themselves. -->
	<div class="flex flex-col items-center justify-center min-h-screen px-4 bg-white text-neutral-900">
		<img src="/PNG Utrustningsgruppen - Logotyp.png" alt="Scoutrustning" class="w-48 mb-6" />
		<p class="text-sm text-neutral-600 mb-4 max-w-sm text-center">{m.layout_dev_no_persona()}</p>
		<DevPersonaSwitcher personas={data.dev.personas} currentPersona={data.dev.currentPersona} user={null} />
	</div>
{:else}
	{#if data.user}
		<nav class="sticky top-0 z-10 bg-white border-b print:hidden">
			<div class="max-w-4xl mx-auto px-4 py-2 flex items-center justify-between">
				<a href="/">
					<img src="/PNG Utrustningsgruppen - Logotyp.png" alt="Hem" class="w-10 h-10 object-contain" />
				</a>
				<div class="flex items-center gap-3">
					<div
						class="flex items-center gap-1 text-sm text-neutral-500"
						aria-label="Brödsmulor"
					>
						<a
							href="/"
							class="hover:text-neutral-900 {page.url.pathname === '/' ? 'font-medium text-neutral-900' : ''}"
						>Hem</a>

						{#if section}
							<span class="select-none">/</span>
							{#if onSectionRoot}
								<span class="font-medium text-neutral-900">{section.label}</span>
							{:else}
								<a href={section.href} class="hover:text-neutral-900">{section.label}</a>
							{/if}
						{/if}
					</div>
					{#if data.dev}
						<DevPersonaSwitcher personas={data.dev.personas} currentPersona={data.dev.currentPersona} user={data.user} />
					{/if}
					{#if data.user}
						<button
							type="button"
							aria-label={data.user.name}
							onclick={() => profileCardOpen = true}
						>
							<UserAvatar name={data.user.name} picture={data.user.picture} size={32} />
						</button>
					{/if}
				</div>
			</div>
		</nav>
		<UserInfoCard bind:open={profileCardOpen} userId={data.user.member_id} />
	{:else if data.dev}
		<!-- Show persona switcher in a floating bubble for unmapped users in dev/demo mode -->
		<div class="fixed top-4 right-4 z-50">
			<DevPersonaSwitcher personas={data.dev.personas} currentPersona={data.dev.currentPersona} user={null} />
		</div>
	{/if}
{/if}

<div>
	{#if data.user || isPublicUnmappedPage || !data.oidcName && !data.dev}
		{@render children()}
	{/if}
</div>

{#if data.user && !hideFooter}
	<footer class="max-w-4xl mx-auto px-4 py-6 text-xs text-neutral-400 print:hidden">
		<div class="flex flex-wrap items-center gap-2">
			<a href="/guide" class="hover:text-neutral-700 hover:underline">{m.page_home_btn_guide()}</a>
			<span aria-hidden="true">·</span>
			<button type="button" class="hover:text-neutral-700 hover:underline" onclick={() => contactModalOpen = true}>
				{m.page_footer_contact_link()}
			</button>
		</div>
	</footer>
	<ContactManagersModal bind:open={contactModalOpen} />
{/if}

{#if data.user}
	<FloatingCart />
{/if}
