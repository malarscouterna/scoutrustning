import adapter from '@sveltejs/adapter-node';
import { vitePreprocess } from '@sveltejs/vite-plugin-svelte';
import { sveltekit } from '@sveltejs/kit/vite';
import tailwindcss from '@tailwindcss/vite';
import { paraglideVitePlugin } from '@inlang/paraglide-js';
import { defineConfig } from 'vite';
import { cpSync } from 'node:fs';
import { resolve } from 'node:path';

export default defineConfig({
	plugins: [
		paraglideVitePlugin({
			project: './project.inlang',
			outdir: './src/lib/paraglide',
			// No URL-based language prefixing - language is resolved from the
			// paraglide_lang cookie (set server-side from the user's stored
			// language preference), never from the URL.
			strategy: ['cookie', 'baseLocale'],
			cookieName: 'paraglide_lang',
			// One module per locale instead of one per message key. The app has
			// >1,000 keys; per-message modules make a dev full reload request
			// ~1,000 separate modules. Production is bundled either way.
			outputStructure: 'locale-modules'
		}),
		tailwindcss(),
		sveltekit({ preprocess: vitePreprocess(), adapter: adapter() }),
		{
			name: 'copy-scout-components',
			buildStart() {
				cpSync(
					resolve('./node_modules/@scouterna/ui-webc/dist/ui-webc'),
					resolve('./static/ui-webc'),
					{ recursive: true }
				);
			}
		}
	]
});
