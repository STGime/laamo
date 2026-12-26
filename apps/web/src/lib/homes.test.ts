import { describe, expect, it } from 'vitest';
import { homesOf, pinsOf, rowHomes, tagsOf } from './homes.ts';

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

describe('rowHomes', () => {
	it('takes the homes a row kept', () => {
		const homes = [
			{ for: '2 adults', name: 'Hus', price: '€780', url: 'https://www.holidu.de/d/1' }
		];
		expect(rowHomes({ homes, homes_apart: 'at most 50 m apart', snippet: 'x' })).toHaveLength(1);
	});
	it('reads a row saved before homes were kept from its text', () => {
		const snippet = [
			'2 adults, 3 children: Vacation Home Alperosevej 2 E with Terrace, €1,088 https://www.holidu.de/d/69541512?checkin=2027-06-30&adults=2',
			'2 Erwachsene: Nørrevang 43, mit Terrasse, 762 € https://www.holidu.de/d/69541575?x=1'
		].join('\n');
		const got = rowHomes({ homes_apart: 'at most 50 m apart', snippet });
		expect(got.map((h) => [h.for, h.name, h.price])).toEqual([
			['2 adults, 3 children', 'Vacation Home Alperosevej 2 E with Terrace', '€1,088'],
			['2 Erwachsene', 'Nørrevang 43, mit Terrasse', '762 €']
		]);
		expect(got[0].url).toContain('holidu.de/d/69541512');
	});
	it('leaves other rows alone', () => {
		expect(rowHomes({ snippet: 'a: b, €5 https://x.example' })).toEqual([]);
		expect(rowHomes({ homes_apart: 'x', snippet: 'just text' })).toEqual([]);
	});
});

describe('which pin is which home', () => {
	it('numbers the pins as the list numbers the homes', () => {
		const homes = homesOf([
			{
				for: '2 adults',
				name: 'Hus A',
				price: '€793',
				url: 'https://www.holidu.de/d/1',
				lat: 55.7,
				lon: 8.1
			},
			{
				for: '2 adults, 2 children',
				name: 'Hus B',
				price: '€900',
				url: 'https://www.holidu.de/d/2'
			},
			{
				for: '4 adults',
				name: 'Hus C',
				price: '€836',
				url: 'https://www.holidu.de/d/3',
				lat: 55.8,
				lon: 8.2
			}
		]);
		// The second home has no place: the third keeps its number.
		expect(pinsOf(homes)).toBe('55.70000,8.10000;55.80000,8.20000');
		expect(tagsOf(homes)).toEqual([
			{ label: '1', title: '2 adults', detail: 'Hus A · €793' },
			{ label: '3', title: '4 adults', detail: 'Hus C · €836' }
		]);
	});
});
