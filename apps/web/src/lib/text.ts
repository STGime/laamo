/**
 * How long a text is where length is limited (a post on Bluesky: 300):
 * characters, not UTF-16 units, without the space around it. The server
 * counts the same way.
 */
export function textLength(s: string): number {
	return [...s.trim()].length;
}
