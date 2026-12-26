import { describe, expect, it } from 'vitest';
import { homesOf, pinsOf } from './homes.ts';

describe('homes on a card', () => {
	it('reads them and their pins', () => {
		const homes = homesOf([
			{
				for: '2 adults',
				name: 'Strandhus',
				price: '€800',
				url: 'https://www.holidu.de/d/1',
				lat: 55.5,
				lon: 8.1,
				guests: 4,
				photo: '85f36b57-7d80-4433-9d92-67858cb55775'
			},
			{ name: 'Klithus', url: 'https://www.holidu.de/d/2', lat: 55.6, lon: 8.2, rating: 9.1 }
		]);
		expect(homes[0]).toMatchObject({ for: '2 adults', guests: 4, bedrooms: null });
		expect(homes.map((h) => h.photo)).toEqual(['85f36b57-7d80-4433-9d92-67858cb55775', '']);
		expect(homes[1].rating).toBe(9.1);
		expect(pinsOf(homes)).toBe('55.50000,8.10000;55.60000,8.20000');
	});

	it('never links to anything but a website, and skips what is no home', () => {
		expect(homesOf([{ name: 'x', url: 'javascript:alert(1)' }])[0].url).toBeNull();
		expect(homesOf(['a', null, {}])).toEqual([]);
		expect(homesOf('text')).toEqual([]);
	});
});
