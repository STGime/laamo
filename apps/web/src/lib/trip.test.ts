import { describe, expect, it } from 'vitest';
import {
	addDays,
	familiesText,
	nights,
	parseFamilies,
	parseStay,
	stayText,
	today
} from './trip.ts';

describe('families', () => {
	it('writes people per family with the ages in brackets', () => {
		expect(
			familiesText([
				{ adults: 2, ages: [] },
				{ adults: 2, ages: [6, 9] },
				{ adults: 2, ages: [3, 11, 14] }
			])
		).toBe('2, 4 (6, 9), 5 (3, 11, 14)');
		expect(familiesText([{ adults: 1, ages: [0] }])).toBe('2 (0)');
	});
	it('reads back what it wrote', () => {
		const f = [
			{ adults: 2, ages: [] },
			{ adults: 1, ages: [0, 17] }
		];
		expect(parseFamilies(familiesText(f))).toEqual(f);
		expect(parseFamilies('2,4(6,9)')).toEqual([
			{ adults: 2, ages: [] },
			{ adults: 2, ages: [6, 9] }
		]);
	});
	it('leaves other text to the text field', () => {
		for (const s of [
			'',
			'2',
			'{answer}',
			'2 adults, 4',
			'2, 2 (6, 9)',
			'2, 3 (18)',
			'2 and 4',
			'2, 4 (6',
			'1,2,3,4,5,6,7'
		])
			expect(parseFamilies(s), s).toBeNull();
	});
});

describe('stay', () => {
	it('writes day.month.year, first and last', () => {
		expect(stayText('2027-07-10', '2027-07-17')).toBe('10.7.2027 – 17.7.2027');
		expect(stayText('2027-12-28', '2028-01-04')).toBe('28.12.2027 – 4.1.2028');
	});
	it('is empty until it is a stay', () => {
		expect(stayText('2027-07-10', '')).toBe('');
		expect(stayText('2027-07-10', '2027-07-10')).toBe('');
		expect(stayText('2027-07-10', '2027-07-09')).toBe('');
		expect(stayText('2027-07-10', '2027-09-09')).toBe('');
		expect(stayText('2027-07-10', '2027-09-08')).not.toBe('');
	});
	it('reads back what it wrote', () => {
		expect(parseStay('10.7.2027 – 17.7.2027')).toEqual({ from: '2027-07-10', to: '2027-07-17' });
		expect(parseStay('10.07.2027 - 17.07.2027')).toEqual({ from: '2027-07-10', to: '2027-07-17' });
		for (const s of [
			'',
			'{answer}',
			'10–17 July 2027',
			'10.7.2027',
			'31.2.2027 – 5.3.2027',
			'17.7.2027 – 10.7.2027'
		])
			expect(parseStay(s), s).toBeNull();
	});
	it('counts days', () => {
		expect(addDays('2027-02-27', 2)).toBe('2027-03-01');
		expect(addDays('2027-03-27', 2)).toBe('2027-03-29'); // over the clock change
		expect(nights('2027-07-10', '2027-07-17')).toBe(7);
		expect(today(new Date(2027, 0, 5, 23, 30))).toBe('2027-01-05');
	});
});
