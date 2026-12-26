// The big map to look around on: where its middle is and how close it is.
// The picture comes from the server; moving it is worked out here. The
// world is 512·2^zoom points wide (the map service's scale), and the map
// is 560 points wide however big it is drawn.

export interface MapView {
	lat: number;
	lon: number;
	zoom: number;
}

export const MIN_ZOOM = 3;
export const MAX_ZOOM = 19;
/** The map's width and height in map points. */
export const MAP_WIDTH = 560;
export const MAP_HEIGHT = 420;

const world = (zoom: number) => 512 * 2 ** zoom;
const MAX_LAT = 85;

/** "lat,lon,zoom" (the X-Map-View header) as a view. */
export function parseView(s: string | null | undefined): MapView | null {
	const [lat, lon, zoom] = (s ?? '').split(',').map(Number);
	if (![lat, lon, zoom].every(Number.isFinite) || Math.abs(lat) > 90 || Math.abs(lon) > 180)
		return null;
	return { lat, lon, zoom };
}

/**
 * The view after the picture was dragged dx to the right and dy down, in
 * map points: the middle moves the other way.
 */
export function pan(v: MapView, dx: number, dy: number): MapView {
	const w = world(v.zoom);
	const rad = (v.lat * Math.PI) / 180;
	const x = ((v.lon + 180) / 360) * w - dx;
	const y = ((1 - Math.log(Math.tan(rad) + 1 / Math.cos(rad)) / Math.PI) / 2) * w - dy;
	const lat = (Math.atan(Math.sinh(Math.PI * (1 - (2 * y) / w))) * 180) / Math.PI;
	// Round the world and back to -180…180.
	const lon = ((((x / w) * 360) % 360) + 360) % 360;
	return {
		lat: Math.max(-MAX_LAT, Math.min(MAX_LAT, lat)),
		lon: lon - 180,
		zoom: v.zoom
	};
}

/** Closer (+1) or further out (-1), as far as the map goes. */
export function zoomBy(v: MapView, steps: number): MapView {
	return { ...v, zoom: Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, v.zoom + steps)) };
}

/** A view as the server takes it. */
export function viewQuery(v: MapView): { center: string; zoom: number } {
	return { center: `${v.lat.toFixed(5)},${v.lon.toFixed(5)}`, zoom: v.zoom };
}
