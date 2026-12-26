import { describe, expect, it } from 'vitest';
import { pan, parseView, viewQuery, zoomBy } from './mapview.ts';

describe('the map to look around on', () => {
	const henne = { lat: 55.737, lon: 8.178, zoom: 12 };
	it('reads the view the server sent', () => {
		expect(parseView('55.73700,8.17800,12.0')).toEqual(henne);
		for (const s of [null, '', 'x', '55,8', '99,8,12']) expect(parseView(s), String(s)).toBeNull();
	});
	it('moves the middle against the drag', () => {
		// Measured on the map service: at zoom 12, 200 points are 0.03433° of longitude.
		const east = pan(henne, -200, 0);
		expect(east.lon - henne.lon).toBeCloseTo(0.03433, 4);
		expect(east.lat).toBeCloseTo(henne.lat, 6);
		// Dragging the picture down shows what is further north.
		expect(pan(henne, 0, 100).lat).toBeGreaterThan(henne.lat);
		const back = pan(pan(henne, 123, -45), -123, 45);
		expect(back.lat).toBeCloseTo(henne.lat, 6);
		expect(back.lon).toBeCloseTo(henne.lon, 6);
	});
	it('stays on the map', () => {
		expect(pan({ lat: 84.9, lon: 0, zoom: 3 }, 0, 4000).lat).toBe(85);
		expect(pan({ lat: 0, lon: 179.9, zoom: 3 }, -100, 0).lon).toBeLessThan(-170);
		expect(zoomBy(henne, 1).zoom).toBe(13);
		expect(zoomBy({ ...henne, zoom: 19 }, 1).zoom).toBe(19);
		expect(zoomBy({ ...henne, zoom: 3 }, -1).zoom).toBe(3);
	});
	it('asks the server for a view', () => {
		expect(viewQuery(henne)).toEqual({ center: '55.73700,8.17800', zoom: 12 });
	});
});
