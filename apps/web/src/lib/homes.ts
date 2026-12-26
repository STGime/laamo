// Find homes together: the homes on a card, one per family.
import { safeURL } from './links.ts';

export interface Home {
	for: string;
	name: string;
	location: string;
	price: string;
	url: string | null;
	guests: number | null;
	bedrooms: number | null;
	rating: number | null;
	photo: string; // id of the main photo, or ""
	at: string; // "lat,lon", or ""
}

/** The homes in a card's fields; anything that isn't one is left out. */
export function homesOf(v: unknown): Home[] {
	if (!Array.isArray(v)) return [];
	return v.flatMap((h: unknown) => {
		if (typeof h !== 'object' || h === null) return [];
		const o = h as Record<string, unknown>;
		const text = (k: string) => (typeof o[k] === 'string' ? (o[k] as string).trim() : '');
		const num = (k: string) => (typeof o[k] === 'number' ? (o[k] as number) : null);
		if (!text('name') && !text('url')) return [];
		const lat = num('lat');
		const lon = num('lon');
		return [
			{
				for: text('for'),
				name: text('name'),
				location: text('location'),
				price: text('price'),
				url: text('url') ? safeURL(text('url')) : null,
				guests: num('guests'),
				bedrooms: num('bedrooms'),
				rating: num('rating'),
				photo: /^[0-9a-f-]{36}$/.test(text('photo')) ? text('photo') : '',
				at: lat !== null && lon !== null ? `${lat.toFixed(5)},${lon.toFixed(5)}` : ''
			}
		];
	});
}

/** All homes as pins for one map. */
export const pinsOf = (homes: Home[]): string =>
	homes
		.map((h) => h.at)
		.filter(Boolean)
		.slice(0, 6)
		.join(';');
