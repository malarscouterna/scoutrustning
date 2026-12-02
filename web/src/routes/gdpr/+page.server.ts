import { readFileSync } from 'fs';
import { resolve } from 'path';
import { renderMarkdown } from '#lib/markdown.ts';
import type { PageServerLoad } from './$types';

let cachedHtml: string | null = null;

export const load: PageServerLoad = async () => {
	if (!cachedHtml) {
		try {
			const md = readFileSync(resolve(process.cwd(), 'gdpr.md'), 'utf-8');
			cachedHtml = await renderMarkdown(md);
		} catch {
			cachedHtml = '<p>GDPR-informationen kunde inte laddas.</p>';
		}
	}
	return { html: cachedHtml };
};
