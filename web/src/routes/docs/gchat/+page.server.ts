import { readFileSync } from 'fs';
import { resolve } from 'path';
import { renderMarkdown } from '#lib/markdown.ts';
import type { PageServerLoad } from './$types';

let cachedHtml: string | null = null;

export const load: PageServerLoad = async () => {
	if (!cachedHtml) {
		try {
			const md = readFileSync(resolve(process.cwd(), 'gchat-manager-guide.md'), 'utf-8');
			cachedHtml = await renderMarkdown(md);
		} catch {
			cachedHtml = '<p>Guiden kunde inte laddas.</p>';
		}
	}
	return { html: cachedHtml };
};
