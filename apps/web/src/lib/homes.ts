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

/** What a pin on a map stands for: its number, and the line that says so. */
export interface MapTag {
	label: string;
	title: string;
	detail: string;
}

// The homes that have a place, each with its number in the list (the first
// home is 1, whether or not it has a place): at most 6 on one map.
const placed = (homes: Home[]) =>
	homes
		.map((h, i) => ({ h, no: i + 1 }))
		.filter(({ h }) => h.at)
		.slice(0, 6);

/** All homes as pins for one map. */
export const pinsOf = (homes: Home[]): string =>
	placed(homes)
		.map(({ h }) => h.at)
		.join(';');

/** Which home each of those pins is, in the same order. */
export const tagsOf = (homes: Home[]): MapTag[] =>
	placed(homes).map(({ h, no }) => ({
		label: String(no),
		title: h.for,
		detail: [h.name, h.price].filter(Boolean).join(' · ')
	}));

/**
 * The homes in a list's row. Rows saved before homes were kept only have
 * the card's text, one line per home ("2 adults: Name, €780 https://…"):
 * family, name, price and link are read from there.
 */
export function rowHomes(data: Record<string, unknown>): Home[] {
	const homes = homesOf(data.homes);
	if (homes.length || typeof data.homes_apart !== 'string' || typeof data.snippet !== 'string')
		return homes;
	return data.snippet.split('\n').flatMap((line) => {
		const m = /^(.+?): (.+), (\S*\d\S*(?: €)?) (https:\/\/\S+)$/.exec(line.trim());
		const url = m ? safeURL(m[4]) : null;
		if (!m || !url) return [];
		return [
			{
				for: m[1],
				name: m[2],
				location: '',
				price: m[3],
				url,
				guests: null,
				bedrooms: null,
				rating: null,
				photo: '',
				at: ''
			}
		];
	});
}

/** Columns a row with homes doesn't repeat: the homes say it better. */
export const HOMES_HIDE = ['snippet', 'location', 'homes_apart'];
