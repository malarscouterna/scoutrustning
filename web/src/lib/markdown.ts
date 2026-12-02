import { Marked, type Renderer, type Tokens } from 'marked';

// GitHub-style heading slugs: lowercase, no HTML tags, no punctuation other
// than letters, numbers, spaces and hyphens, spaces collapsed to hyphens.
// Unicode-aware so Swedish letters (å, ä, ö) survive.
export function slugifyHeading(text: string): string {
	return text
		.replace(/<[^>]*>/g, '')
		.toLowerCase()
		.trim()
		.replace(/[^\p{L}\p{N}\s-]/gu, '')
		.trim()
		.replace(/\s+/g, '-');
}

const ENTITIES: Record<string, string> = {
	'&amp;': '&',
	'&lt;': '<',
	'&gt;': '>',
	'&quot;': '"',
	'&#39;': "'"
};

function decodeEntities(text: string): string {
	return text.replace(/&(amp|lt|gt|quot|#39);/g, (match) => ENTITIES[match] ?? match);
}

/**
 * Render markdown to HTML with GitHub-style `id` attributes on headings, so
 * in-document table-of-contents links work.
 *
 * Each call uses a fresh marked instance and its own duplicate counter, so
 * there is no shared renderer state between requests.
 */
export async function renderMarkdown(md: string): Promise<string> {
	const seen = new Map<string, number>();
	const marked = new Marked();

	marked.use({
		renderer: {
			heading(this: Renderer, { tokens, depth }: Tokens.Heading): string {
				const inner = this.parser.parseInline(tokens);
				const base = slugifyHeading(decodeEntities(inner)) || 'section';
				const count = seen.get(base) ?? 0;
				seen.set(base, count + 1);
				const id = count === 0 ? base : `${base}-${count}`;
				return `<h${depth} id="${id}">${inner}</h${depth}>\n`;
			}
		}
	});

	return marked.parse(md, { async: false });
}
