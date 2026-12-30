import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import type { PageDetail, SyncBlockRequestItem } from '#/lib/api/client';
import { type AutoSaveSnapshot, createPageAutoSaver } from './autosave';

const PAGE_ID = '01900000-0000-7000-8000-000000000100';
const INITIAL_BLOCK_ID = '01900000-0000-7000-8000-000000000101';

function makeDetail(
	blocks: { id: string; position: number; text: string }[],
): PageDetail {
	const now = '2026-12-30T05:00:00Z';
	return {
		id: PAGE_ID,
		pinned: false,
		created_at: now,
		updated_at: now,
		blocks: blocks.map((b) => ({
			...b,
			created_at: now,
			updated_at: now,
		})),
		btw_links: [],
		ancestors: [],
	};
}

function createDeferred<T>() {
	let resolve!: (value: T) => void;
	let reject!: (reason?: unknown) => void;
	const promise = new Promise<T>((res, rej) => {
		resolve = res;
		reject = rej;
	});
	return { promise, resolve, reject };
}

describe('PageAutoSaver', () => {
	beforeEach(() => {
		vi.useFakeTimers();
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it('does not trigger PUT when text has no changes', async () => {
		const onSave = vi.fn();
		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: 'hello' }],
			onSave,
		});

		saver.updateText('hello');
		await vi.advanceTimersByTimeAsync(1000);

		expect(onSave).not.toHaveBeenCalled();
		expect(saver.getSnapshot().status).toBe('idle');
	});

	it('debounces saves and cancels if user reverts back to committed text', async () => {
		const onSave = vi.fn();
		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: 'hello' }],
			debounceMs: 450,
			onSave,
		});

		saver.updateText('hello!');
		expect(saver.getSnapshot().status).toBe('dirty');

		await vi.advanceTimersByTimeAsync(300);
		saver.updateText('hello');
		await vi.advanceTimersByTimeAsync(1000);

		expect(onSave).not.toHaveBeenCalled();
		expect(saver.getSnapshot().status).toBe('idle');
	});

	it('pauses autosave during IME composition and saves after compositionend', async () => {
		const onSave = vi.fn(
			async (_pageId: string, blocks: SyncBlockRequestItem[]) =>
				makeDetail(
					blocks.map((b, i) => ({
						id: b.id ?? `server-id-${i}`,
						position: i,
						text: b.text,
					})),
				),
		);
		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: '' }],
			debounceMs: 450,
			onSave,
		});

		saver.setComposing(true);
		saver.updateText('にほんご');
		await vi.advanceTimersByTimeAsync(2000);
		expect(onSave).not.toHaveBeenCalled();

		saver.setComposing(false);
		await vi.advanceTimersByTimeAsync(449);
		expect(onSave).not.toHaveBeenCalled();

		await vi.advanceTimersByTimeAsync(1);
		expect(onSave).toHaveBeenCalledTimes(1);
		expect(saver.getSnapshot().status).toBe('saved');
	});

	it('serializes in-flight PUTs and reuses server-issued UUIDs on follow-up save', async () => {
		const firstCall = createDeferred<PageDetail>();
		const sentPayloads: SyncBlockRequestItem[][] = [];
		const onSave = vi.fn(
			async (_pageId: string, blocks: SyncBlockRequestItem[]) => {
				sentPayloads.push(blocks);
				if (sentPayloads.length === 1) {
					return firstCall.promise;
				}
				return makeDetail(
					blocks.map((b, i) => ({
						id: b.id ?? `generated-second-${i}`,
						position: i,
						text: b.text,
					})),
				);
			},
		);

		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: 'line1' }],
			debounceMs: 450,
			onSave,
		});

		// Add a second line (id: null) and trigger save #1.
		saver.updateText('line1\nline2');
		await vi.advanceTimersByTimeAsync(450);

		expect(onSave).toHaveBeenCalledTimes(1);
		expect(sentPayloads[0]).toEqual([
			{ id: INITIAL_BLOCK_ID, position: 0, text: 'line1' },
			{ id: null, position: 1, text: 'line2' },
		]);

		// While save #1 is still in flight, edit line2 further.
		saver.updateText('line1\nline2 edited');
		await vi.advanceTimersByTimeAsync(1000);
		// Must NOT send a concurrent 2nd PUT while 1st is in flight!
		expect(onSave).toHaveBeenCalledTimes(1);

		// Resolve save #1 with server-assigned UUID for line2.
		const newBlockID = '01900000-0000-7000-8000-000000000102';
		firstCall.resolve(
			makeDetail([
				{ id: INITIAL_BLOCK_ID, position: 0, text: 'line1' },
				{ id: newBlockID, position: 1, text: 'line2' },
			]),
		);
		await Promise.resolve();

		// Follow-up save runs after debounce and MUST carry newBlockID (not null!).
		await vi.advanceTimersByTimeAsync(450);
		expect(onSave).toHaveBeenCalledTimes(2);
		expect(sentPayloads[1]).toEqual([
			{ id: INITIAL_BLOCK_ID, position: 0, text: 'line1' },
			{ id: newBlockID, position: 1, text: 'line2 edited' },
		]);
		expect(saver.getSnapshot().status).toBe('saved');
	});

	it('flushes pending edits immediately on leave without losing keystrokes', async () => {
		const onSaved = vi.fn();
		const onSave = vi.fn(
			async (_pageId: string, blocks: SyncBlockRequestItem[]) =>
				makeDetail(
					blocks.map((b, i) => ({
						id: b.id ?? `id-${i}`,
						position: i,
						text: b.text,
					})),
				),
		);

		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: 'before' }],
			debounceMs: 450,
			onSave,
			onSaved,
		});

		saver.updateText('before -> after');
		await saver.flushOnLeave();

		expect(onSave).toHaveBeenCalledTimes(1);
		expect(onSave).toHaveBeenCalledWith(PAGE_ID, [
			{ id: INITIAL_BLOCK_ID, position: 0, text: 'before -> after' },
		]);
		expect(onSaved).toHaveBeenCalledTimes(1);
	});

	it('reports error status on failure and succeeds on manual retry', async () => {
		const statuses: AutoSaveSnapshot[] = [];
		let shouldFail = true;
		const onSave = vi.fn(
			async (_pageId: string, blocks: SyncBlockRequestItem[]) => {
				if (shouldFail) {
					throw new Error('network error');
				}
				return makeDetail(
					blocks.map((b, i) => ({
						id: b.id ?? `id-${i}`,
						position: i,
						text: b.text,
					})),
				);
			},
		);

		const saver = createPageAutoSaver({
			pageId: PAGE_ID,
			initialBlocks: [{ id: INITIAL_BLOCK_ID, position: 0, text: '' }],
			debounceMs: 450,
			onSave,
			onStatusChange: (s) => statuses.push(s),
		});

		saver.updateText('draft');
		await vi.advanceTimersByTimeAsync(450);

		expect(saver.getSnapshot()).toEqual({
			status: 'error',
			errorMessage: 'network error',
		});

		shouldFail = false;
		await saver.retry();

		expect(saver.getSnapshot()).toEqual({
			status: 'saved',
			errorMessage: null,
		});
		expect(statuses.map((s) => s.status)).toEqual([
			'dirty',
			'saving',
			'error',
			'saving',
			'saved',
		]);
	});
});
