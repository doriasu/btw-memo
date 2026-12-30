import { useEffect } from 'react';
import type { PageSummary } from '#/lib/api/client';

type PagesQueryStatus = 'pending' | 'error' | 'success';

interface PageSidebarProps {
	pages: PageSummary[];
	status: PagesQueryStatus;
	activePageId: string | null;
	isCreating: boolean;
	desktopOpen: boolean;
	mobileOpen: boolean;
	onCloseMobile: () => void;
	onSelectPage: (pageId: string) => void;
	onCreatePage: () => void;
	onRetryLoad: () => void;
}

function formatUpdatedAt(iso: string): string {
	const date = new Date(iso);
	if (Number.isNaN(date.getTime())) {
		return '';
	}
	const now = new Date();
	const isSameDay =
		date.getFullYear() === now.getFullYear() &&
		date.getMonth() === now.getMonth() &&
		date.getDate() === now.getDate();

	if (isSameDay) {
		return date.toLocaleTimeString('ja-JP', {
			hour: '2-digit',
			minute: '2-digit',
		});
	}
	return date.toLocaleDateString('ja-JP', {
		month: 'numeric',
		day: 'numeric',
	});
}

function SidebarPageList({
	pages,
	status,
	activePageId,
	onSelectPage,
	onRetryLoad,
}: Pick<
	PageSidebarProps,
	'pages' | 'status' | 'activePageId' | 'onSelectPage' | 'onRetryLoad'
>) {
	switch (status) {
		case 'pending':
			return (
				<div className="space-y-2 px-2 py-2" data-testid="sidebar-loading">
					<div className="h-9 animate-pulse rounded-md bg-neutral-200/70" />
					<div className="h-9 animate-pulse rounded-md bg-neutral-200/70" />
					<div className="h-9 animate-pulse rounded-md bg-neutral-200/70" />
				</div>
			);
		case 'error':
			return (
				<div className="rounded-md border border-red-200 bg-red-50 p-3 text-xs text-red-700">
					<p>一覧の読み込みに失敗しました</p>
					<button
						type="button"
						onClick={onRetryLoad}
						className="mt-2 inline-flex min-h-9 items-center rounded border border-red-300 bg-white px-2.5 py-1 font-medium text-red-700 hover:bg-red-50"
					>
						再読み込み
					</button>
				</div>
			);
		case 'success':
			if (pages.length === 0) {
				return (
					<p className="px-2 py-6 text-center text-xs text-neutral-500">
						メモはまだありません
					</p>
				);
			}
			return (
				<ul className="space-y-0.5" data-testid="page-list">
					{pages.map((page) => {
						const isActive = page.id === activePageId;
						const displayTitle = page.title_line.trim() || '無題のメモ';
						return (
							<li key={page.id}>
								<button
									type="button"
									onClick={() => onSelectPage(page.id)}
									aria-current={isActive ? 'page' : undefined}
									data-testid={`page-item-${page.id}`}
									className={`flex min-h-11 w-full items-center justify-between gap-2 rounded-md px-3 py-2 text-left text-sm transition ${
										isActive
											? 'bg-neutral-200/80 font-medium text-neutral-950'
											: 'text-neutral-700 hover:bg-neutral-200/45'
									}`}
								>
									<span className="min-w-0 truncate">{displayTitle}</span>
									<span className="shrink-0 text-[11px] text-neutral-400">
										{formatUpdatedAt(page.updated_at)}
									</span>
								</button>
							</li>
						);
					})}
				</ul>
			);
	}
}

function SidebarContent({
	pages,
	status,
	activePageId,
	isCreating,
	onSelectPage,
	onCreatePage,
	onRetryLoad,
}: Omit<PageSidebarProps, 'desktopOpen' | 'mobileOpen' | 'onCloseMobile'>) {
	return (
		<div className="flex h-full flex-col bg-neutral-50">
			<div className="flex items-center justify-between border-b border-neutral-200 px-3 py-2.5">
				<span className="text-xs font-semibold tracking-wide text-neutral-500">
					ページ一覧
				</span>
				<button
					type="button"
					onClick={onCreatePage}
					disabled={isCreating}
					data-testid="new-page-button"
					className="inline-flex min-h-11 items-center gap-1 rounded-md bg-neutral-900 px-3 text-xs font-medium text-white transition hover:bg-neutral-800 disabled:opacity-50"
				>
					<span aria-hidden="true">＋</span>
					<span>{isCreating ? '作成中…' : '新しいメモ'}</span>
				</button>
			</div>

			<nav
				aria-label="ページ一覧"
				className="flex-1 overflow-y-auto px-2 py-2 pb-[max(0.5rem,env(safe-area-inset-bottom))]"
			>
				<SidebarPageList
					pages={pages}
					status={status}
					activePageId={activePageId}
					onSelectPage={onSelectPage}
					onRetryLoad={onRetryLoad}
				/>
			</nav>
		</div>
	);
}

export function PageSidebar({
	desktopOpen,
	mobileOpen,
	onCloseMobile,
	...contentProps
}: PageSidebarProps) {
	const { onSelectPage, onCreatePage } = contentProps;

	useEffect(() => {
		if (!mobileOpen) {
			return;
		}
		const handleKeyDown = (event: KeyboardEvent) => {
			if (event.key === 'Escape') {
				onCloseMobile();
			}
		};
		window.addEventListener('keydown', handleKeyDown);
		return () => window.removeEventListener('keydown', handleKeyDown);
	}, [mobileOpen, onCloseMobile]);

	const handleSelectFromMobile = (pageId: string) => {
		onSelectPage(pageId);
		onCloseMobile();
	};

	const handleCreateFromMobile = () => {
		onCreatePage();
		onCloseMobile();
	};

	return (
		<>
			{/* Wide (>= xl): persistent push sidebar */}
			{desktopOpen && (
				<aside
					aria-label="ページサイドバー"
					data-testid="desktop-sidebar"
					className="hidden h-full w-64 shrink-0 border-r border-neutral-200 xl:block"
				>
					<SidebarContent {...contentProps} />
				</aside>
			)}

			{/* Narrow & Desktop (< xl): overlay drawer */}
			{mobileOpen && (
				<div
					className="fixed inset-0 z-40 flex xl:hidden"
					data-testid="mobile-sidebar-drawer"
					role="dialog"
					aria-modal="true"
					aria-label="ページ一覧"
				>
					<button
						type="button"
						aria-label="サイドバーを閉じる"
						onClick={onCloseMobile}
						className="fixed inset-0 bg-neutral-950/30"
					/>
					<aside className="relative z-10 h-full w-72 max-w-[85vw] border-r border-neutral-200 bg-neutral-50 shadow-xl">
						<SidebarContent
							{...contentProps}
							onSelectPage={handleSelectFromMobile}
							onCreatePage={handleCreateFromMobile}
						/>
					</aside>
				</div>
			)}
		</>
	);
}
