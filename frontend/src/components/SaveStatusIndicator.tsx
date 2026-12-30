import type { SaveStatus } from '#/lib/autosave';

interface SaveStatusIndicatorProps {
	status: SaveStatus | null;
	errorMessage: string | null;
	onRetry: (() => void) | null;
}

function StatusBadge({ dotClass, label }: { dotClass: string; label: string }) {
	return (
		<output
			className="flex shrink-0 items-center gap-1.5 text-xs text-neutral-500"
			data-testid="save-status"
			aria-live="polite"
		>
			<span className={`h-2 w-2 rounded-full ${dotClass}`} aria-hidden="true" />
			<span>{label}</span>
		</output>
	);
}

export function SaveStatusIndicator({
	status,
	errorMessage,
	onRetry,
}: SaveStatusIndicatorProps) {
	if (status === null) {
		return null;
	}

	switch (status) {
		case 'error':
			return (
				<output
					className="flex shrink-0 items-center gap-2 text-xs text-red-700"
					data-testid="save-status"
					aria-live="polite"
				>
					<span className="hidden sm:inline" title={errorMessage ?? undefined}>
						保存エラー
					</span>
					{onRetry && (
						<button
							type="button"
							onClick={onRetry}
							className="inline-flex min-h-9 items-center rounded-md border border-red-300 bg-red-50 px-2.5 py-1 text-xs font-medium text-red-700 transition hover:bg-red-100"
						>
							再試行
						</button>
					)}
				</output>
			);
		case 'saving':
			return (
				<StatusBadge dotClass="bg-amber-500 animate-pulse" label="保存中…" />
			);
		case 'dirty':
			return <StatusBadge dotClass="bg-neutral-400" label="未保存" />;
		case 'idle':
		case 'saved':
			return <StatusBadge dotClass="bg-emerald-500" label="保存済み" />;
	}
}
