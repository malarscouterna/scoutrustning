export const MAX_PACKAGE_TAGS = 10;

/** Adds comma-separated tags, dropping blanks and case-insensitive duplicates. */
export function mergeTags(tags: string[], raw: string): string[] {
	const out = [...tags];
	for (const part of raw.split(',')) {
		const tag = part.trim();
		if (!tag || out.length >= MAX_PACKAGE_TAGS) continue;
		if (out.some((t) => t.toLowerCase() === tag.toLowerCase())) continue;
		out.push(tag);
	}
	return out;
}
