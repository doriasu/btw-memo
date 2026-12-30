import type { SaveStatus } from '#/lib/autosave';

interface SaveStatusIndicatorProps {
	status: SaveStatus | null;
	errorMessage: string | null;
	onRetry: (() => void) | null;
}

const STATUS_DISPLAY: Record<
	Exclude<SaveStatus, 'error'>,
	{ dotClass: string; label: string }
> = {
	idle: { dotClass: 'bg-emerald-500', label: '保存済み' },
	saved: { dotClass: 'bg-emerald-500', label: '保存済み' },
	saving: { dotClass: 'bg-amber-500 animate-pulse', label: '保存中…' },
	dirty: { dotClass: 'bg-neutral-400', label: '未保存' },
};

export function SaveStatusIndicator({
	status,
	errorMessage,
	onRetry,
}: SaveStatusIndicatorProps) {
	if (status === null) {
		return null;
	}

	if (status === 'error') {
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
	}

	const { dotClass, label } = STATUS_DISPLAY[status];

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
