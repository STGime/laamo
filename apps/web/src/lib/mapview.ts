// The map to look around on, worked out in the app: where its middle is,
// which tiles (squares of the map, 256 points each) cover the screen and
// where each one goes. Moving the map only moves tiles that are there
// already; the server is asked for new ground alone.

export interface MapView {
	lat: number;
	lon: number;
	/** As web maps count it: the world is 256·2^zoom points wide. */
	zoom: number;
}

export interface Pin {
	lat: number;
	lon: number;
}

export const TILE = 256;
export const MIN_ZOOM = 3;
export const MAX_ZOOM = 18;
/** A first look is never closer than this (about 400 m across). */
const FIT_ZOOM = 17;
const MAX_LAT = 85;

const world = (zoom: number) => TILE * 2 ** zoom;

/** Where a place is on the map of the world at this zoom, in points. */
export function project(p: Pin, zoom: number): { x: number; y: number } {
	const rad = (Math.max(-MAX_LAT, Math.min(MAX_LAT, p.lat)) * Math.PI) / 180;
	return {
		x: ((p.lon + 180) / 360) * world(zoom),
		y: ((1 - Math.log(Math.tan(rad) + 1 / Math.cos(rad)) / Math.PI) / 2) * world(zoom)
	};
}

function unproject(x: number, y: number, zoom: number): Pin {
	const w = world(zoom);
	// Round the world and back to -180…180.
	const lon = ((((x / w) * 360) % 360) + 360) % 360;
	const lat = (Math.atan(Math.sinh(Math.PI * (1 - (2 * y) / w))) * 180) / Math.PI;
	return { lat: Math.max(-MAX_LAT, Math.min(MAX_LAT, lat)), lon: lon - 180 };
}

/** "lat,lon;lat,lon" (as a card has its pins) as places. */
export function parsePins(s: string): Pin[] {
	return s.split(';').flatMap((p) => {
		const [lat, lon] = p.split(',').map(Number);
		return Number.isFinite(lat) && Number.isFinite(lon) && Math.abs(lat) <= 90
			? [{ lat, lon }]
			: [];
	});
}

/** The view that shows all pins with room around them, on a map w×h points. */
export function fit(pins: Pin[], w: number, h: number): MapView {
	const lats = pins.map((p) => p.lat);
	const lons = pins.map((p) => p.lon);
	const [south, north] = [Math.min(...lats), Math.max(...lats)];
	const [west, east] = [Math.min(...lons), Math.max(...lons)];
	// At zoom 0, how much of the world the pins span.
	const a = project({ lat: north, lon: west }, 0);
	const b = project({ lat: south, lon: east }, 0);
	let zoom = FIT_ZOOM;
	// A pin is drawn above its place: more room is left above and below.
	if (b.x > a.x) zoom = Math.min(zoom, Math.log2((0.7 * w) / (b.x - a.x)));
	if (b.y > a.y) zoom = Math.min(zoom, Math.log2((0.5 * h) / (b.y - a.y)));
	const mid = unproject((a.x + b.x) / 2, (a.y + b.y) / 2, 0);
	return { ...mid, zoom: Math.max(MIN_ZOOM, Math.floor(zoom)) };
}

/**
 * The view after the map was dragged dx to the right and dy down, in
 * points: the middle moves the other way.
 */
export function pan(v: MapView, dx: number, dy: number): MapView {
	const c = project(v, v.zoom);
	return { ...unproject(c.x - dx, c.y - dy, v.zoom), zoom: v.zoom };
}

/** Closer (+1) or further out (-1), as far as the map goes. */
export function zoomBy(v: MapView, steps: number): MapView {
	return { ...v, zoom: Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, Math.round(v.zoom + steps))) };
}

export interface Tile {
	key: string;
	z: number;
	x: number;
	y: number;
	/** Where its top left corner goes on the map, in points. */
	left: number;
	top: number;
}

/** The tiles that cover a map w×h points, the ones nearest the middle first. */
export function tiles(v: MapView, w: number, h: number): Tile[] {
	const c = project(v, v.zoom);
	const n = 2 ** v.zoom;
	const out: (Tile & { far: number })[] = [];
	const first = { x: Math.floor((c.x - w / 2) / TILE), y: Math.floor((c.y - h / 2) / TILE) };
	const last = { x: Math.floor((c.x + w / 2) / TILE), y: Math.floor((c.y + h / 2) / TILE) };
	for (let ty = Math.max(0, first.y); ty <= Math.min(n - 1, last.y); ty++) {
		for (let tx = first.x; tx <= last.x; tx++) {
			const x = ((tx % n) + n) % n; // round the world
			const left = tx * TILE - (c.x - w / 2);
			const top = ty * TILE - (c.y - h / 2);
			out.push({
				key: `${v.zoom}/${x}/${ty}/${tx}`,
				z: v.zoom,
				x,
				y: ty,
				left,
				top,
				far: Math.hypot(left + TILE / 2 - w / 2, top + TILE / 2 - h / 2)
			});
		}
	}
	return out.sort((p, q) => p.far - q.far).map(({ far: _, ...t }) => t);
}

/** Where a pin's point goes on a map w×h points. */
export function place(pin: Pin, v: MapView, w: number, h: number): { left: number; top: number } {
	const c = project(v, v.zoom);
	const p = project(pin, v.zoom);
	return { left: p.x - c.x + w / 2, top: p.y - c.y + h / 2 };
}
