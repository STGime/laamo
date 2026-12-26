import { describe, expect, it } from 'vitest';
import { fit, pan, parsePins, place, tiles, zoomBy } from './mapview.ts';

describe('the map to look around on', () => {
	const henne = { lat: 55.737, lon: 8.178, zoom: 14 };
	it("reads a card's pins", () => {
		expect(parsePins('55.5,8.1;55.6,8.2')).toEqual([
			{ lat: 55.5, lon: 8.1 },
			{ lat: 55.6, lon: 8.2 }
		]);
		expect(parsePins('x;99,1;')).toEqual([]);
	});
	it('covers the screen with tiles, the middle ones first', () => {
		const got = tiles(henne, 560, 420);
		// Henne Strand is on tile 14/8564/5123 (checked against the map service).
		expect(got[0]).toMatchObject({ z: 14, x: 8564, y: 5123 });
		expect(got.length).toBeGreaterThanOrEqual(6);
		expect(got.length).toBeLessThanOrEqual(12);
		// Side by side without gaps: every tile starts where its neighbour ends.
		const row = got.filter((t) => t.y === 5123).sort((a, b) => a.left - b.left);
		for (let i = 1; i < row.length; i++) expect(row[i].left - row[i - 1].left).toBe(256);
		expect(Math.min(...got.map((t) => t.left))).toBeLessThanOrEqual(0);
		expect(Math.max(...got.map((t) => t.left + 256))).toBeGreaterThanOrEqual(560);
		expect(Math.min(...got.map((t) => t.top))).toBeLessThanOrEqual(0);
		expect(Math.max(...got.map((t) => t.top + 256))).toBeGreaterThanOrEqual(420);
	});
	it('wraps round the world and stops at its top', () => {
		const got = tiles({ lat: 84, lon: 179.9, zoom: 3 }, 560, 420);
		expect(got.every((t) => t.x >= 0 && t.x < 8 && t.y >= 0 && t.y < 8)).toBe(true);
		expect(got.some((t) => t.x === 0)).toBe(true);
	});
	it('moves the middle against the drag', () => {
		// Measured on the map service: at this scale 200 points are 0.03433° of longitude.
		const z13 = { ...henne, zoom: 13 };
		const east = pan(z13, -200, 0);
		expect(east.lon - z13.lon).toBeCloseTo(0.03433, 4);
		expect(east.lat).toBeCloseTo(z13.lat, 6);
		// Dragging the map down shows what is further north.
		expect(pan(henne, 0, 100).lat).toBeGreaterThan(henne.lat);
		const back = pan(pan(henne, 123, -45), -123, 45);
		expect(back.lat).toBeCloseTo(henne.lat, 6);
		expect(back.lon).toBeCloseTo(henne.lon, 6);
	});
	it('puts a pin where its place is', () => {
		expect(place(henne, henne, 560, 420)).toEqual({ left: 280, top: 210 });
		const moved = place(henne, pan(henne, 50, -20), 560, 420);
		expect(moved.left).toBeCloseTo(330, 3);
		expect(moved.top).toBeCloseTo(190, 3);
	});
	it('fits the first view to the pins', () => {
		const one = fit([henne], 560, 420);
		expect(one.zoom).toBe(17);
		expect(one.lat).toBeCloseTo(henne.lat, 6);
		expect(one.lon).toBeCloseTo(henne.lon, 6);
		// Henne Strand and Nymindegab, 9 km apart: both on the map, with room.
		const pins = [henne, { lat: 55.816, lon: 8.194 }];
		const v = fit(pins, 560, 420);
		for (const p of pins) {
			const at = place(p, v, 560, 420);
			expect(at.left).toBeGreaterThan(40);
			expect(at.left).toBeLessThan(520);
			expect(at.top).toBeGreaterThan(60);
			expect(at.top).toBeLessThan(400);
		}
		expect(v.zoom).toBeGreaterThanOrEqual(10);
	});
	it('zooms as far as the map goes', () => {
		expect(zoomBy(henne, 1).zoom).toBe(15);
		expect(zoomBy({ ...henne, zoom: 18 }, 1).zoom).toBe(18);
		expect(zoomBy({ ...henne, zoom: 3 }, -1).zoom).toBe(3);
	});
});
