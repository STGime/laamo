// Who comes along and when, for Find homes together. The brick reads plain
// text ("2, 4 (6, 9)" and "10.7.2027 – 17.7.2027"); the pickers write
// exactly that, so a helper can still be typed or edited by hand.

export interface Family {
	adults: number;
	/** One age per child, 0 to 17. */
	ages: number[];
}

export const MIN_FAMILIES = 2;
export const MAX_FAMILIES = 6;
export const MAX_ADULTS = 12;
export const MAX_CHILDREN = 8;
export const MAX_NIGHTS = 60;
/** A new child's age until it's picked. */
export const CHILD_AGE = 10;

/** "2, 4 (6, 9)": people per family, the children's ages in brackets. */
export function familiesText(families: Family[]): string {
	return families
		.map((f) => `${f.adults + f.ages.length}${f.ages.length ? ` (${f.ages.join(', ')})` : ''}`)
		.join(', ');
}

/** The families in text the pickers wrote; null for anything else. */
export function parseFamilies(s: string): Family[] | null {
	const out: Family[] = [];
	const part = /\s*(\d{1,2})\s*(?:\(([\d,\s]*)\))?\s*(?:,|$)/y;
	let at = 0;
	while (at < s.length) {
		part.lastIndex = at;
		const m = part.exec(s);
		if (!m || m[0] === '') return null;
		const ages = (m[2] ?? '')
			.split(',')
			.map((x) => x.trim())
			.filter(Boolean)
			.map(Number);
		const adults = Number(m[1]) - ages.length;
		if (adults < 1 || adults > MAX_ADULTS || ages.length > MAX_CHILDREN || ages.some((a) => a > 17))
			return null;
		out.push({ adults, ages });
		at = part.lastIndex;
	}
	return out.length >= MIN_FAMILIES && out.length <= MAX_FAMILIES ? out : null;
}

const DAY = 86_400_000;
const iso = (d: Date) => d.toISOString().slice(0, 10);
const at = (day: string) => new Date(`${day}T00:00:00Z`);

/** The day n days after an ISO day ("2027-07-10"). */
export function addDays(day: string, n: number): string {
	return iso(new Date(at(day).getTime() + n * DAY));
}

export function nights(from: string, to: string): number {
	return Math.round((at(to).getTime() - at(from).getTime()) / DAY);
}

/** Today's date where the user is, as an ISO day. */
export function today(now = new Date()): string {
	return `${now.getFullYear()}-${String(now.getMonth() + 1).padStart(2, '0')}-${String(now.getDate()).padStart(2, '0')}`;
}

const isDay = (s: string) => /^\d{4}-\d{2}-\d{2}$/.test(s) && !Number.isNaN(at(s).getTime());

/** "10.7.2027 – 17.7.2027" from two ISO days; '' while the stay isn't one. */
export function stayText(from: string, to: string): string {
	if (!isDay(from) || !isDay(to)) return '';
	const n = nights(from, to);
	if (n < 1 || n > MAX_NIGHTS) return '';
	const show = (s: string) => {
		const [y, m, d] = s.split('-').map(Number);
		return `${d}.${m}.${y}`;
	};
	return `${show(from)} – ${show(to)}`;
}

/** The two ISO days in text the picker wrote; null for anything else. */
export function parseStay(s: string): { from: string; to: string } | null {
	const m = /^\s*(\d{1,2})\.(\d{1,2})\.(\d{4})\s*[–-]\s*(\d{1,2})\.(\d{1,2})\.(\d{4})\s*$/.exec(s);
	if (!m) return null;
	const day = (d: string, mo: string, y: string) =>
		`${y}-${mo.padStart(2, '0')}-${d.padStart(2, '0')}`;
	const from = day(m[1], m[2], m[3]);
	const to = day(m[4], m[5], m[6]);
	// 31.2. isn't a day: the round trip would change it.
	if (!isDay(from) || !isDay(to) || iso(at(from)) !== from || iso(at(to)) !== to) return null;
	return stayText(from, to) ? { from, to } : null;
}
