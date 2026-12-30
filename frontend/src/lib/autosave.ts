import type { PageDetail, SyncBlockRequestItem } from '#/lib/api/client';
import {
	blocksToText,
	type CommittedBlock,
	hasBlockChanges,
	normalizeLineEndings,
	reconcileBlocks,
} from './blocks';

export type SaveStatus = 'idle' | 'dirty' | 'saving' | 'saved' | 'error';

export interface AutoSaveSnapshot {
	status: SaveStatus;
	errorMessage: string | null;
}

export interface PageAutoSaverOptions {
	pageId: string;
	initialBlocks: readonly CommittedBlock[];
	debounceMs?: number;
	onSave: (
		pageId: string,
		blocks: SyncBlockRequestItem[],
	) => Promise<PageDetail>;
	onSaved?: (detail: PageDetail) => void;
	onStatusChange?: (snapshot: AutoSaveSnapshot) => void;
}

export interface PageAutoSaver {
	getSnapshot: () => AutoSaveSnapshot;
	hasUnsavedWork: () => boolean;
	updateText: (nextText: string) => void;
	setComposing: (composing: boolean) => void;
	retry: () => Promise<void>;
	flushOnLeave: () => Promise<void>;
}

const DEFAULT_DEBOUNCE_MS = 450;

/**
 * Creates a serialized, IME-aware debounced autosave controller for a single page.
 * Ensures at most one in-flight PUT per page and updates committed block IDs
 * from server responses without ever overwriting the user's live draft text.
 */
export function createPageAutoSaver({
	pageId,
	initialBlocks,
	debounceMs = DEFAULT_DEBOUNCE_MS,
	onSave,
	onSaved,
	onStatusChange,
}: PageAutoSaverOptions): PageAutoSaver {
	let committedBlocks: CommittedBlock[] = initialBlocks.map((b) => ({ ...b }));
	let committedText = blocksToText(committedBlocks);
	let draftText = committedText;

	let status: SaveStatus = 'idle';
	let errorMessage: string | null = null;
	let isComposing = false;
	let hasEverSaved = false;
	let disposed = false;

	let timerId: ReturnType<typeof setTimeout> | null = null;
	let activeSave: Promise<void> | null = null;
	let flushQueued = false;

	const isDirty = () => normalizeLineEndings(draftText) !== committedText;
	const getSnapshot = (): AutoSaveSnapshot => ({ status, errorMessage });

	const clearTimer = () => {
		if (timerId !== null) {
			clearTimeout(timerId);
			timerId = null;
		}
	};

	const setStatus = (nextStatus: SaveStatus, nextError: string | null) => {
		if (status === nextStatus && errorMessage === nextError) {
			return;
		}
		status = nextStatus;
		errorMessage = nextError;
		if (!disposed) {
			onStatusChange?.(getSnapshot());
		}
	};

	const scheduleDebouncedSave = () => {
		clearTimer();
		timerId = setTimeout(() => {
			timerId = null;
			if (!isComposing && !disposed) {
				void saveNow();
			}
		}, debounceMs);
	};

	const runSave = async (payload: SyncBlockRequestItem[]): Promise<void> => {
		flushQueued = false;
		setStatus('saving', null);

		try {
			const detail = await onSave(pageId, payload);
			committedBlocks = detail.blocks.map(({ id, position, text }) => ({
				id,
				position,
				text,
			}));
			committedText = blocksToText(committedBlocks);
			hasEverSaved = true;
			onSaved?.(detail);

			if (!isDirty()) {
				activeSave = null;
				setStatus('saved', null);
				return;
			}

			if (disposed || flushQueued) {
				const followUp = reconcileBlocks(committedBlocks, draftText);
				if (hasBlockChanges(committedBlocks, followUp)) {
					await runSave(followUp);
					return;
				}
				activeSave = null;
				setStatus('saved', null);
				return;
			}

			activeSave = null;
			setStatus('dirty', null);
			if (!isComposing && timerId === null) {
				scheduleDebouncedSave();
			}
		} catch (err) {
			flushQueued = false;
			activeSave = null;
			const message =
				err instanceof Error ? err.message : 'メモの保存に失敗しました';
			setStatus('error', message);
		}
	};

	const saveNow = (): Promise<void> => {
		clearTimer();
		if (!isDirty()) {
			if (!activeSave) {
				setStatus(hasEverSaved ? 'saved' : 'idle', null);
			}
			return activeSave ?? Promise.resolve();
		}

		if (activeSave) {
			flushQueued = true;
			return activeSave;
		}

		const payload = reconcileBlocks(committedBlocks, draftText);
		if (!hasBlockChanges(committedBlocks, payload)) {
			setStatus(hasEverSaved ? 'saved' : 'idle', null);
			return Promise.resolve();
		}

		const promise = runSave(payload).finally(() => {
			activeSave = null;
		});
		activeSave = promise;
		return promise;
	};

	return {
		getSnapshot,

		hasUnsavedWork: () => activeSave !== null || isDirty(),

		updateText(nextText: string) {
			if (disposed) {
				return;
			}
			draftText = nextText;
			if (!isDirty()) {
				clearTimer();
				if (!activeSave) {
					setStatus(hasEverSaved ? 'saved' : 'idle', null);
				}
				return;
			}

			if (!activeSave) {
				setStatus('dirty', null);
			} else {
				errorMessage = null;
			}

			if (isComposing) {
				clearTimer();
				return;
			}
			scheduleDebouncedSave();
		},

		setComposing(composing: boolean) {
			if (disposed || isComposing === composing) {
				return;
			}
			isComposing = composing;
			if (composing) {
				clearTimer();
				return;
			}
			if (isDirty() && !activeSave) {
				setStatus('dirty', null);
				scheduleDebouncedSave();
			}
		},

		retry: () => (disposed ? Promise.resolve() : saveNow()),

		flushOnLeave() {
			disposed = true;
			isComposing = false;
			clearTimer();
			return saveNow();
		},
	};
}
