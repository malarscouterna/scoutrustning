<script lang="ts">
	import { getLocale } from '#lib/paraglide/runtime.js';
	import * as m from '#lib/paraglide/messages.js';

	// Language autonyms are intentionally not translated - each option is shown
	// in its own language so it stays recognisable to a speaker of that language.
	const languages = [
		{ code: 'sv', label: 'Svenska' },
		{ code: 'en', label: 'English' }
	] as const;

	// getLocale() resolves from the paraglide_lang cookie via the Paraglide
	// middleware on the server and from the same cookie in the browser, so the
	// SSR markup already marks the active language.
	let current = $derived(getLocale());

	function selectLanguage(code: string) {
		if (code === current) return;
		// Same cookie the profile settings page sets. Paraglide reads it on the
		// next request, so reload to activate the language immediately.
		document.cookie = `paraglide_lang=${code}; path=/; max-age=${60 * 60 * 24 * 365}; samesite=lax`;
		location.reload();
	}

	const buttonBase =
		'cursor-pointer rounded underline-offset-2 hover:text-neutral-700 hover:underline focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-neutral-400';
	const buttonCurrent = 'font-semibold text-neutral-700';
</script>

<footer class="mt-10 flex justify-center">
	<div
		role="group"
		aria-label={m.page_profile_language_label()}
		class="flex items-center gap-3 text-xs text-neutral-400"
	>
		{#each languages as language (language.code)}
			<button
				type="button"
				lang={language.code}
				onclick={() => selectLanguage(language.code)}
				aria-current={current === language.code ? 'true' : undefined}
				class="{buttonBase} {current === language.code ? buttonCurrent : ''}"
			>
				{language.label}
			</button>
		{/each}
	</div>
</footer>
