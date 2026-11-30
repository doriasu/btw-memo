import { createFileRoute } from '@tanstack/react-router';
import { useCallback, useEffect, useState } from 'react';

export const Route = createFileRoute('/')({ component: Home });

type HealthState =
	| { status: 'loading' }
	| { status: 'ok'; ok: boolean }
	| { status: 'error'; message: string };

function isHealthResponse(value: unknown): value is { ok: boolean } {
	return (
		typeof value === 'object' &&
		value !== null &&
		'ok' in value &&
		typeof (value as { ok: unknown }).ok === 'boolean'
	);
}

function Home() {
	const [health, setHealth] = useState<HealthState>({ status: 'loading' });

	const checkHealth = useCallback(async (signal?: AbortSignal) => {
		setHealth({ status: 'loading' });
		try {
			const res = await fetch('/api/health', { signal });
			const data: unknown = await res.json().catch(() => null);
			if (!res.ok) {
				setHealth({
					status: 'error',
					message: `HTTP ${res.status}`,
				});
				return;
			}
			if (!isHealthResponse(data)) {
				setHealth({
					status: 'error',
					message: '予期しないレスポンス形式です',
				});
				return;
			}
			setHealth({ status: 'ok', ok: data.ok });
		} catch (err) {
			if (err instanceof DOMException && err.name === 'AbortError') {
				return;
			}
			setHealth({
				status: 'error',
				message: err instanceof Error ? err.message : '通信エラー',
			});
		}
	}, []);

	useEffect(() => {
		const controller = new AbortController();
		void checkHealth(controller.signal);
		return () => controller.abort();
	}, [checkHealth]);

	return (
		<main className="mx-auto flex min-h-dvh max-w-2xl flex-col justify-center px-6">
			<h1 className="text-2xl font-semibold tracking-tight">btw-memo</h1>
			<p className="mt-2 text-sm text-neutral-600">
				TanStack Start + TypeScript + Tailwind CSS + Biome
			</p>

			<section
				aria-label="API ヘルスチェック"
				className="mt-6 rounded-lg border border-neutral-200 p-4"
			>
				<div className="flex flex-wrap items-center justify-between gap-3">
					<div className="min-w-0">
						<p className="text-xs font-medium text-neutral-500">
							GET /api/health
						</p>
						<p className="mt-1 text-sm font-medium" data-testid="health-status">
							{health.status === 'loading' && (
								<span className="text-neutral-500">確認中...</span>
							)}
							{health.status === 'ok' && health.ok && (
								<span className="text-emerald-700">OK (ok: true)</span>
							)}
							{health.status === 'ok' && !health.ok && (
								<span className="text-amber-700">Degraded (ok: false)</span>
							)}
							{health.status === 'error' && (
								<span className="text-red-700">Error: {health.message}</span>
							)}
						</p>
					</div>
					<button
						type="button"
						onClick={() => void checkHealth()}
						disabled={health.status === 'loading'}
						className="min-h-11 rounded-md border border-neutral-300 px-4 py-2 text-sm font-medium text-neutral-700 transition hover:bg-neutral-50 disabled:opacity-50"
					>
						再確認
					</button>
				</div>
			</section>
		</main>
	);
}
