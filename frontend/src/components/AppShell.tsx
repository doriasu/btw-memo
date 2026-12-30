import { useNavigate } from '@tanstack/react-router';
import { type ReactNode, useCallback, useState } from 'react';
import { useCreatePageMutation, usePagesQuery } from '#/lib/query/pages';
import { EditorHeaderProvider, useEditorHeader } from './EditorHeaderContext';
import { PageSidebar } from './PageSidebar';
import { SaveStatusIndicator } from './SaveStatusIndicator';

function AppShellInner({ children }: { children: ReactNode }) {
	const navigate = useNavigate();
	const { header } = useEditorHeader();
	const pagesQuery = usePagesQuery();
	const createPageMutation = useCreatePageMutation();

	const [desktopSidebarOpen, setDesktopSidebarOpen] = useState(true);
	const [mobileDrawerOpen, setMobileDrawerOpen] = useState(false);

	const handleSelectPage = useCallback(
		(pageId: string) => {
			void navigate({
				to: '/pages/$pageId',
				params: { pageId },
			});
		},
		[navigate],
	);

	const handleCreatePage = useCallback(() => {
		if (createPageMutation.isPending) {
			return;
		}
		createPageMutation.mutate(undefined, {
			onSuccess(detail) {
				void navigate({
					to: '/pages/$pageId',
					params: { pageId: detail.id },
				});
			},
		});
	}, [createPageMutation, navigate]);

	const handleCloseMobile = useCallback(() => {
		setMobileDrawerOpen(false);
	}, []);

	return (
		<div className="flex h-dvh w-full flex-col overflow-hidden bg-white text-neutral-900">
			<header className="flex h-13 shrink-0 items-center justify-between gap-2 border-b border-neutral-200 bg-white px-2 sm:px-4">
				<div className="flex min-w-0 items-center gap-1.5 sm:gap-2">
					{/* < xl: overlay drawer toggle */}
					<button
						type="button"
						onClick={() => setMobileDrawerOpen((prev) => !prev)}
						aria-label="ページ一覧を開く"
						aria-expanded={mobileDrawerOpen}
						data-testid="mobile-sidebar-toggle"
						className="inline-flex min-h-11 min-w-11 shrink-0 items-center justify-center rounded-md text-neutral-600 transition hover:bg-neutral-100 hover:text-neutral-900 xl:hidden"
					>
						<svg
							className="h-5 w-5"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							strokeWidth="2"
							strokeLinecap="round"
							strokeLinejoin="round"
							aria-hidden="true"
						>
							<line x1="3" y1="6" x2="21" y2="6" />
							<line x1="3" y1="12" x2="21" y2="12" />
							<line x1="3" y1="18" x2="21" y2="18" />
						</svg>
					</button>

					{/* >= xl: persistent sidebar collapse toggle */}
					<button
						type="button"
						onClick={() => setDesktopSidebarOpen((prev) => !prev)}
						aria-label={
							desktopSidebarOpen ? 'サイドバーを閉じる' : 'サイドバーを開く'
						}
						aria-expanded={desktopSidebarOpen}
						data-testid="desktop-sidebar-toggle"
						className="hidden min-h-11 min-w-11 shrink-0 items-center justify-center rounded-md text-neutral-600 transition hover:bg-neutral-100 hover:text-neutral-900 xl:inline-flex"
					>
						<svg
							className="h-5 w-5"
							viewBox="0 0 24 24"
							fill="none"
							stroke="currentColor"
							strokeWidth="2"
							strokeLinecap="round"
							strokeLinejoin="round"
							aria-hidden="true"
						>
							<rect x="3" y="4" width="18" height="16" rx="2" />
							<line x1="9" y1="4" x2="9" y2="20" />
						</svg>
					</button>

					<span
						className="min-w-0 truncate text-sm font-medium text-neutral-800"
						data-testid="topbar-title"
					>
						{header.title}
					</span>
				</div>

				<div className="flex shrink-0 items-center gap-2">
					<SaveStatusIndicator
						status={header.saveStatus}
						errorMessage={header.errorMessage}
						onRetry={header.onRetry}
					/>
				</div>
			</header>

			<div className="flex min-h-0 flex-1 overflow-hidden">
				<PageSidebar
					pages={pagesQuery.data ?? []}
					isLoading={pagesQuery.isPending}
					isError={pagesQuery.isError}
					activePageId={header.pageId}
					isCreating={createPageMutation.isPending}
					desktopOpen={desktopSidebarOpen}
					mobileOpen={mobileDrawerOpen}
					onCloseMobile={handleCloseMobile}
					onSelectPage={handleSelectPage}
					onCreatePage={handleCreatePage}
					onRetryLoad={() => void pagesQuery.refetch()}
				/>

				<main className="flex min-h-0 min-w-0 flex-1 flex-col overflow-hidden">
					{children}
				</main>
			</div>
		</div>
	);
}

export function AppShell({ children }: { children: ReactNode }) {
	return (
		<EditorHeaderProvider>
			<AppShellInner>{children}</AppShellInner>
		</EditorHeaderProvider>
	);
}
