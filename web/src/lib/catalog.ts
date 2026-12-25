/** Identity of a product group: the product type at one location (ids, since names can repeat). */
export function groupKey(g: { commercial_name: string; location_id: string }): string {
	return `${g.commercial_name}|${g.location_id}`;
}
