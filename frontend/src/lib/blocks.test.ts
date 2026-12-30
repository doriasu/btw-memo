import { describe, expect, it } from 'vitest';
import {
	blocksToText,
	type CommittedBlock,
	deriveTitleLine,
	hasBlockChanges,
	reconcileBlocks,
	splitTextToLines,
} from './blocks';

function makeBlocks(lines: string[]): CommittedBlock[] {
	return lines.map((text, position) => ({
		id: `01900000-0000-7000-8000-00000000000${position + 1}`,
		position,
		text,
	}));
}

describe('blocks conversion and title derivation', () => {
	it('round-trips lines including consecutive blank lines and trailing newlines', () => {
		const samples = ['', '\n', 'one', 'a\n\nb', 'a\n\n\nb\n', '\n\n'];
		for (const sample of samples) {
			const blocks = makeBlocks(splitTextToLines(sample));
			expect(blocks.length).toBeGreaterThanOrEqual(1);
			expect(blocksToText(blocks)).toBe(sample);
		}
	});

	it('normalizes CRLF and CR line endings', () => {
		expect(splitTextToLines('a\r\nb\rc')).toEqual(['a', 'b', 'c']);
	});

	it('derives first line up to 200 Unicode characters without splitting surrogate pairs', () => {
		expect(deriveTitleLine('タイトル\n2行目')).toBe('タイトル');
		expect(deriveTitleLine('')).toBe('');
		const emojis = '📝'.repeat(205);
		expect(Array.from(deriveTitleLine(emojis))).toHaveLength(200);
	});
});

describe('reconcileBlocks', () => {
	it('returns no changes when text is unchanged', () => {
		const committed = makeBlocks(['first', 'second', 'third']);
		const next = reconcileBlocks(committed, 'first\nsecond\nthird');

		expect(hasBlockChanges(committed, next)).toBe(false);
		expect(next).toEqual([
			{ id: committed[0].id, position: 0, text: 'first' },
			{ id: committed[1].id, position: 1, text: 'second' },
			{ id: committed[2].id, position: 2, text: 'third' },
		]);
	});

	it('preserves existing block ID on in-place single-line edit', () => {
		const committed = makeBlocks(['first', 'second', 'third']);
		const next = reconcileBlocks(committed, 'first\nsecond edited\nthird');

		expect(hasBlockChanges(committed, next)).toBe(true);
		expect(next.map((b) => b.id)).toEqual([
			committed[0].id,
			committed[1].id,
			committed[2].id,
		]);
		expect(next[1].text).toBe('second edited');
	});

	it('preserves existing block IDs when inserting a line at the top', () => {
		const committed = makeBlocks(['alpha', 'beta']);
		const next = reconcileBlocks(committed, 'new top\nalpha\nbeta');

		expect(next).toEqual([
			{ id: null, position: 0, text: 'new top' },
			{ id: committed[0].id, position: 1, text: 'alpha' },
			{ id: committed[1].id, position: 2, text: 'beta' },
		]);
	});

	it('preserves existing block IDs when inserting a line in the middle', () => {
		const committed = makeBlocks(['alpha', 'beta']);
		const next = reconcileBlocks(committed, 'alpha\nmiddle\nbeta');

		expect(next).toEqual([
			{ id: committed[0].id, position: 0, text: 'alpha' },
			{ id: null, position: 1, text: 'middle' },
			{ id: committed[1].id, position: 2, text: 'beta' },
		]);
	});

	it('keeps upper line ID and assigns null to lower line when splitting a line with Enter', () => {
		const committed = makeBlocks(['header', 'hello world', 'footer']);
		const next = reconcileBlocks(committed, 'header\nhello\nworld\nfooter');

		expect(next).toEqual([
			{ id: committed[0].id, position: 0, text: 'header' },
			{ id: committed[1].id, position: 1, text: 'hello' },
			{ id: null, position: 2, text: 'world' },
			{ id: committed[2].id, position: 3, text: 'footer' },
		]);
	});

	it('keeps upper line ID when merging two lines with Backspace', () => {
		const committed = makeBlocks(['header', 'hello', 'world', 'footer']);
		const next = reconcileBlocks(committed, 'header\nhello world\nfooter');

		expect(next).toEqual([
			{ id: committed[0].id, position: 0, text: 'header' },
			{ id: committed[1].id, position: 1, text: 'hello world' },
			{ id: committed[3].id, position: 2, text: 'footer' },
		]);
	});

	it('preserves surrounding IDs when deleting a middle line', () => {
		const committed = makeBlocks(['one', 'two', 'three']);
		const next = reconcileBlocks(committed, 'one\nthree');

		expect(next).toEqual([
			{ id: committed[0].id, position: 0, text: 'one' },
			{ id: committed[2].id, position: 1, text: 'three' },
		]);
	});

	it('maintains N >= 1 and preserves first block ID when clearing all content', () => {
		const committed = makeBlocks(['line 1', 'line 2']);
		const next = reconcileBlocks(committed, '');

		expect(next).toEqual([{ id: committed[0].id, position: 0, text: '' }]);
	});

	it('never emits duplicate IDs or unknown IDs even with repeated lines and large input', () => {
		const committed = Array.from({ length: 600 }, (_, position) => ({
			id: `id-${position}`,
			position,
			text: position % 5 === 0 ? '' : `line-${position}`,
		}));
		const nextLines = [
			'inserted-top',
			...committed.map((b, i) => (i === 300 ? 'edited-300' : b.text)),
			'inserted-bottom',
		];

		const next = reconcileBlocks(committed, nextLines.join('\n'));
		const committedSet = new Set(committed.map((b) => b.id));
		const seen = new Set<string>();

		expect(next).toHaveLength(nextLines.length);
		for (let i = 0; i < next.length; i += 1) {
			expect(next[i].position).toBe(i);
			expect(next[i].text).toBe(nextLines[i]);
			const id = next[i].id;
			if (id !== null && id !== undefined) {
				expect(committedSet.has(id)).toBe(true);
				expect(seen.has(id)).toBe(false);
				seen.add(id);
			}
		}
		expect(seen.size).toBe(committed.length);
	});
});
