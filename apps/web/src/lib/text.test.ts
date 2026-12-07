import { expect, test } from 'vitest';
import { textLength } from './text.ts';

test('counts characters, not UTF-16 units', () => {
	expect(textLength('  Brot  ')).toBe(4);
	expect(textLength('Brötchen 🥐')).toBe(10);
	expect(textLength('')).toBe(0);
});
