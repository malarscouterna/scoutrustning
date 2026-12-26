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

/** Every tag used by the packages, once regardless of case, spelled as first seen and sorted. */
export function collectTags(packages: { tags: string[] }[]): string[] {
	const seen = new Map<string, string>();
	for (const tag of packages.flatMap((p) => p.tags)) {
		if (!seen.has(tag.toLowerCase())) seen.set(tag.toLowerCase(), tag);
	}
	return [...seen.values()].sort((a, b) => a.localeCompare(b, 'sv'));
}
