import type { PageDetail, SyncBlockRequestItem } from '#/lib/api/client';
import {
	blocksToText,
	type CommittedBlock,
	hasBlockChanges,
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

const DEFAULT_DEBOUNCE_MS = 450;

/**
 * Serialized, IME-aware debounced autosave controller for a single page.
 * Guarantees at most one in-flight PUT per page and updates committed block IDs
 * from server responses without ever overwriting the user's live draft text.
 */
export class PageAutoSaver {
	private readonly pageId: string;
	private readonly debounceMs: number;
	private readonly onSave: PageAutoSaverOptions['onSave'];
	private readonly onSaved?: PageAutoSaverOptions['onSaved'];
	private readonly onStatusChange?: PageAutoSaverOptions['onStatusChange'];

	private committedBlocks: CommittedBlock[];
	private draftText: string;
	private status: SaveStatus = 'idle';
	private errorMessage: string | null = null;
	private isComposing = false;
	private inFlight = false;
	private flushRequestedDuringInFlight = false;
	private timerId: ReturnType<typeof setTimeout> | null = null;
	private disposed = false;
	private hasEverSaved = false;
	private activeSavePromise: Promise<void> | null = null;

	constructor(options: PageAutoSaverOptions) {
		this.pageId = options.pageId;
		this.debounceMs = options.debounceMs ?? DEFAULT_DEBOUNCE_MS;
		this.onSave = options.onSave;
		this.onSaved = options.onSaved;
		this.onStatusChange = options.onStatusChange;
		this.committedBlocks = options.initialBlocks.map((b) => ({ ...b }));
		this.draftText = blocksToText(this.committedBlocks);
	}

	getSnapshot(): AutoSaveSnapshot {
		return {
			status: this.status,
			errorMessage: this.errorMessage,
		};
	}

	getCommittedBlocks(): readonly CommittedBlock[] {
		return this.committedBlocks;
	}

	hasUnsavedWork(): boolean {
		if (this.inFlight) {
			return true;
		}
		const payload = reconcileBlocks(this.committedBlocks, this.draftText);
		return hasBlockChanges(this.committedBlocks, payload);
	}

	updateText(nextText: string): void {
		if (this.disposed) {
			return;
		}
		this.draftText = nextText;
		const payload = reconcileBlocks(this.committedBlocks, this.draftText);
		const dirty = hasBlockChanges(this.committedBlocks, payload);

		if (!dirty) {
			this.clearTimer();
			if (!this.inFlight) {
				this.setStatus(this.hasEverSaved ? 'saved' : 'idle', null);
			}
			return;
		}

		if (!this.inFlight) {
			this.setStatus('dirty', null);
		} else {
			this.errorMessage = null;
		}

		if (this.isComposing) {
			this.clearTimer();
			return;
		}

		this.scheduleDebouncedSave();
	}

	setComposing(composing: boolean): void {
		if (this.disposed || this.isComposing === composing) {
			return;
		}
		this.isComposing = composing;
		if (composing) {
			this.clearTimer();
			return;
		}

		const payload = reconcileBlocks(this.committedBlocks, this.draftText);
		if (hasBlockChanges(this.committedBlocks, payload)) {
			if (!this.inFlight) {
				this.setStatus('dirty', null);
				this.scheduleDebouncedSave();
			}
		}
	}

	retry(): Promise<void> {
		if (this.disposed) {
			return Promise.resolve();
		}
		return this.saveNow();
	}

	saveNow(): Promise<void> {
		this.clearTimer();
		const payload = reconcileBlocks(this.committedBlocks, this.draftText);
		if (!hasBlockChanges(this.committedBlocks, payload)) {
			if (!this.inFlight) {
				this.setStatus(this.hasEverSaved ? 'saved' : 'idle', null);
			}
			return this.activeSavePromise ?? Promise.resolve();
		}

		if (this.inFlight) {
			this.flushRequestedDuringInFlight = true;
			return this.activeSavePromise ?? Promise.resolve();
		}

		const run = this.executeSave(payload);
		this.activeSavePromise = run;
		return run;
	}

	flushOnLeave(): Promise<void> {
		this.disposed = true;
		this.clearTimer();
		this.isComposing = false;

		if (this.inFlight) {
			this.flushRequestedDuringInFlight = true;
			return this.activeSavePromise ?? Promise.resolve();
		}

		const payload = reconcileBlocks(this.committedBlocks, this.draftText);
		if (!hasBlockChanges(this.committedBlocks, payload)) {
			return Promise.resolve();
		}

		const run = this.executeSave(payload);
		this.activeSavePromise = run;
		return run;
	}

	private scheduleDebouncedSave(): void {
		this.clearTimer();
		this.timerId = setTimeout(() => {
			this.timerId = null;
			if (!this.isComposing && !this.disposed) {
				void this.saveNow();
			}
		}, this.debounceMs);
	}

	private clearTimer(): void {
		if (this.timerId !== null) {
			clearTimeout(this.timerId);
			this.timerId = null;
		}
	}

	private setStatus(status: SaveStatus, errorMessage: string | null): void {
		if (this.status === status && this.errorMessage === errorMessage) {
			return;
		}
		this.status = status;
		this.errorMessage = errorMessage;
		if (!this.disposed) {
			this.onStatusChange?.(this.getSnapshot());
		}
	}

	private async executeSave(payload: SyncBlockRequestItem[]): Promise<void> {
		this.inFlight = true;
		this.flushRequestedDuringInFlight = false;
		this.setStatus('saving', null);

		try {
			const detail = await this.onSave(this.pageId, payload);
			this.committedBlocks = detail.blocks.map((b) => ({
				id: b.id,
				position: b.position,
				text: b.text,
			}));
			this.hasEverSaved = true;
			this.onSaved?.(detail);
			this.inFlight = false;

			const remainingPayload = reconcileBlocks(
				this.committedBlocks,
				this.draftText,
			);
			const stillDirty = hasBlockChanges(
				this.committedBlocks,
				remainingPayload,
			);

			if (stillDirty) {
				if (this.disposed || this.flushRequestedDuringInFlight) {
					await this.executeSave(remainingPayload);
					return;
				}
				this.setStatus('dirty', null);
				if (!this.isComposing && this.timerId === null) {
					this.scheduleDebouncedSave();
				}
				return;
			}

			this.setStatus('saved', null);
		} catch (err) {
			this.inFlight = false;
			this.flushRequestedDuringInFlight = false;
			const message =
				err instanceof Error ? err.message : 'メモの保存に失敗しました';
			this.setStatus('error', message);
		} finally {
			if (!this.inFlight) {
				this.activeSavePromise = null;
			}
		}
	}
}
