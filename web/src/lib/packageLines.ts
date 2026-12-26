import type { createApiClient, EquipmentPackage, PackageLineInput } from '#lib/api/client.ts';

/**
 * Changes a package's lines. The package is read right before writing: the PUT
 * replaces all lines, so a stale copy would overwrite someone else's change.
 *
 * `change` returns the new lines, or null to write nothing. It is not called
 * for an archived package. `saved` tells whether a write was made, and `pkg` is
 * the package after it.
 */
export async function updatePackageLines(
	api: Pick<ReturnType<typeof createApiClient>, 'getPackage' | 'updatePackage'>,
	id: string,
	change: (lines: PackageLineInput[]) => PackageLineInput[] | null
): Promise<{ pkg: EquipmentPackage; saved: boolean }> {
	const fresh = await api.getPackage(id);
	const items = fresh.archived
		? null
		: change(
				fresh.items.map((i) => ({
					commercial_name: i.commercial_name,
					location_id: i.location_id,
					quantity: i.quantity
				}))
			);
	if (!items) return { pkg: fresh, saved: false };
	const pkg = await api.updatePackage(id, { name: fresh.name, description: fresh.description, items });
	return { pkg, saved: true };
}
