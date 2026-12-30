import { expect, type Page, test } from '@playwright/test';

interface MockBlock {
	id: string;
	position: number;
	text: string;
	created_at: string;
	updated_at: string;
}

interface MockPage {
	id: string;
	pinned: boolean;
	created_at: string;
	updated_at: string;
	blocks: MockBlock[];
	btw_links: unknown[];
	ancestors: unknown[];
}

class InMemoryPagesAPI {
	private pages = new Map<string, MockPage>();
	private counter = 1;
	private clockMs = Date.parse('2026-12-30T05:00:00.000Z');
	public failNextPut = false;
	public putPayloads: {
		pageId: string;
		blocks: { id?: string | null; position?: number; text: string }[];
	}[] = [];

	private nextUUID(): string {
		const seq = String(this.counter).padStart(12, '0');
		this.counter += 1;
		return `01900000-0000-7000-8000-${seq}`;
	}

	private nextTimestamp(): string {
		this.clockMs += 1000;
		return new Date(this.clockMs).toISOString();
	}

	seedPage(lines: string[]): MockPage {
		const now = this.nextTimestamp();
		const id = this.nextUUID();
		const page: MockPage = {
			id,
			pinned: false,
			created_at: now,
			updated_at: now,
			blocks: lines.map((text, position) => ({
				id: this.nextUUID(),
				position,
				text,
				created_at: now,
				updated_at: now,
			})),
			btw_links: [],
			ancestors: [],
		};
		this.pages.set(id, page);
		return page;
	}

	getPage(pageId: string): MockPage | undefined {
		return this.pages.get(pageId);
	}

	async attach(page: Page): Promise<void> {
		await page.route('**/api/pages**', async (route) => {
			const req = route.request();
			const url = new URL(req.url());
			const method = req.method();
			const pathname = url.pathname;

			if (pathname === '/api/pages' && method === 'GET') {
				const list = Array.from(this.pages.values())
					.sort((a, b) => {
						if (a.pinned !== b.pinned) return a.pinned ? -1 : 1;
						const diff = Date.parse(b.updated_at) - Date.parse(a.updated_at);
						return diff !== 0 ? diff : b.id.localeCompare(a.id);
					})
					.map((p) => ({
						id: p.id,
						pinned: p.pinned,
						title_line: (p.blocks[0]?.text ?? '')
							.split('\n', 1)[0]
							.slice(0, 200),
						created_at: p.created_at,
						updated_at: p.updated_at,
					}));
				await route.fulfill({
					status: 200,
					contentType: 'application/json; charset=utf-8',
					body: JSON.stringify({ pages: list }),
				});
				return;
			}

			if (pathname === '/api/pages' && method === 'POST') {
				const created = this.seedPage(['']);
				await route.fulfill({
					status: 201,
					contentType: 'application/json; charset=utf-8',
					body: JSON.stringify(created),
				});
				return;
			}

			const detailMatch = pathname.match(/^\/api\/pages\/([^/]+)$/);
			if (detailMatch && method === 'GET') {
				const pageId = detailMatch[1];
				const found = this.pages.get(pageId);
				if (!found) {
					await route.fulfill({
						status: 404,
						contentType: 'application/json; charset=utf-8',
						body: JSON.stringify({ error: 'page not found' }),
					});
					return;
				}
				await route.fulfill({
					status: 200,
					contentType: 'application/json; charset=utf-8',
					body: JSON.stringify(found),
				});
				return;
			}

			const blocksMatch = pathname.match(/^\/api\/pages\/([^/]+)\/blocks$/);
			if (blocksMatch && method === 'PUT') {
				const pageId = blocksMatch[1];
				if (this.failNextPut) {
					this.failNextPut = false;
					await route.fulfill({
						status: 500,
						contentType: 'application/json; charset=utf-8',
						body: JSON.stringify({ error: 'temporary failure' }),
					});
					return;
				}

				const found = this.pages.get(pageId);
				if (!found) {
					await route.fulfill({
						status: 404,
						contentType: 'application/json; charset=utf-8',
						body: JSON.stringify({ error: 'page not found' }),
					});
					return;
				}

				const body = req.postDataJSON() as {
					blocks: { id?: string | null; position?: number; text: string }[];
				};
				this.putPayloads.push({ pageId, blocks: body.blocks });

				if (!Array.isArray(body.blocks) || body.blocks.length === 0) {
					await route.fulfill({
						status: 400,
						contentType: 'application/json; charset=utf-8',
						body: JSON.stringify({ error: 'blocks must not be empty' }),
					});
					return;
				}

				const existingById = new Map(found.blocks.map((b) => [b.id, b]));
				const now = this.nextTimestamp();
				const nextBlocks: MockBlock[] = [];

				for (const [index, item] of body.blocks.entries()) {
					const position = item.position ?? index;
					if (item.id != null) {
						const prev = existingById.get(item.id);
						if (!prev) {
							await route.fulfill({
								status: 400,
								contentType: 'application/json; charset=utf-8',
								body: JSON.stringify({ error: 'unknown block id' }),
							});
							return;
						}
						nextBlocks.push({
							id: prev.id,
							position,
							text: item.text,
							created_at: prev.created_at,
							updated_at:
								prev.text === item.text && prev.position === position
									? prev.updated_at
									: now,
						});
					} else {
						nextBlocks.push({
							id: this.nextUUID(),
							position,
							text: item.text,
							created_at: now,
							updated_at: now,
						});
					}
				}

				found.blocks = nextBlocks;
				found.updated_at = now;
				await route.fulfill({
					status: 200,
					contentType: 'application/json; charset=utf-8',
					body: JSON.stringify(found),
				});
				return;
			}

			await route.fallback();
		});
	}
}

test('0件の空状態からメモを作成し、自動保存・タイトル反映・リロード復元できる', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => pageErrors.push(error));

	const api = new InMemoryPagesAPI();
	await api.attach(page);
	await page.setViewportSize({ width: 1280, height: 800 });

	await page.goto('/');
	await expect(page.getByTestId('empty-state')).toBeVisible();

	await page.getByTestId('empty-create-page-button').click();
	await expect(page).toHaveURL(/\/pages\/01900000-/);

	const editor = page.getByTestId('memo-editor');
	await expect(editor).toBeVisible();

	await editor.fill('買い物メモ\n牛乳\n\nコーヒー豆');
	await expect(page.getByTestId('save-status')).toContainText('保存済み', {
		timeout: 3000,
	});
	await expect(page.getByTestId('topbar-title')).toHaveText('買い物メモ');

	const pageId = new URL(page.url()).pathname.split('/').pop() ?? '';
	await expect(page.getByTestId(`page-item-${pageId}`)).toContainText(
		'買い物メモ',
	);

	// Reload restores the exact multiline content including empty lines.
	await page.reload();
	await expect(page.getByTestId('memo-editor')).toHaveValue(
		'買い物メモ\n牛乳\n\nコーヒー豆',
	);
	expect(pageErrors).toEqual([]);
});

test('複数ページを行き来しても未保存分が即時保存され、既存ブロック ID が維持される', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => pageErrors.push(error));

	const api = new InMemoryPagesAPI();
	const pageA = api.seedPage(['メモA', '既存の2行目']);
	const pageB = api.seedPage(['メモB', 'Bの本文']);
	const originalBlockA1 = pageA.blocks[0].id;
	const originalBlockA2 = pageA.blocks[1].id;

	await api.attach(page);
	await page.setViewportSize({ width: 1280, height: 800 });

	// `/` redirects to the latest updated page (pageB).
	await page.goto('/');
	await expect(page).toHaveURL(`/pages/${pageB.id}`);
	await expect(page.getByTestId('memo-editor')).toHaveValue('メモB\nBの本文');

	// Switch to pageA, edit without waiting for debounce, and immediately switch back to pageB.
	await page.getByTestId(`page-item-${pageA.id}`).click();
	await expect(page).toHaveURL(`/pages/${pageA.id}`);
	await expect(page.getByTestId('memo-editor')).toHaveValue(
		'メモA\n既存の2行目',
	);

	await page
		.getByTestId('memo-editor')
		.fill('メモA更新\n既存の2行目\n追加の3行目');
	await page.getByTestId(`page-item-${pageB.id}`).click();
	await expect(page).toHaveURL(`/pages/${pageB.id}`);

	// Verify pageA was flushed immediately on leave with preserved block IDs.
	await expect
		.poll(() => api.getPage(pageA.id)?.blocks.map((b) => b.text))
		.toEqual(['メモA更新', '既存の2行目', '追加の3行目']);

	const updatedA = api.getPage(pageA.id);
	expect(updatedA?.blocks[0].id).toBe(originalBlockA1);
	expect(updatedA?.blocks[1].id).toBe(originalBlockA2);
	expect(updatedA?.blocks[2].id).not.toBe(originalBlockA1);
	expect(updatedA?.blocks[2].id).not.toBe(originalBlockA2);

	// Navigate back to pageA and reload to confirm persistence.
	await page.getByTestId(`page-item-${pageA.id}`).click();
	await page.reload();
	await expect(page.getByTestId('memo-editor')).toHaveValue(
		'メモA更新\n既存の2行目\n追加の3行目',
	);
	expect(pageErrors).toEqual([]);
});

test('存在しないページ ID（404）と保存エラー時の再試行が正しく動作する', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => pageErrors.push(error));

	const api = new InMemoryPagesAPI();
	const seeded = api.seedPage(['テストページ']);
	await api.attach(page);
	await page.setViewportSize({ width: 1280, height: 800 });

	// 404 route
	await page.goto('/pages/01900000-0000-7000-8000-999999999999');
	await expect(page.getByTestId('page-not-found')).toBeVisible();

	// Navigate to valid page and force a transient save failure, then retry.
	await page.getByTestId(`page-item-${seeded.id}`).click();
	await expect(page).toHaveURL(`/pages/${seeded.id}`);

	api.failNextPut = true;
	await page.getByTestId('memo-editor').fill('テストページ\n失敗後に再試行');
	await expect(page.getByTestId('save-status')).toContainText('再試行', {
		timeout: 3000,
	});

	await page.getByRole('button', { name: '再試行' }).click();
	await expect(page.getByTestId('save-status')).toContainText('保存済み', {
		timeout: 3000,
	});
	expect(api.getPage(seeded.id)?.blocks.map((b) => b.text)).toEqual([
		'テストページ',
		'失敗後に再試行',
	]);
	expect(pageErrors).toEqual([]);
});

test('Mobile / Desktop / Wide の 3 画面幅で崩れ・横はみ出しがなく主要操作が完結する', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => pageErrors.push(error));

	const api = new InMemoryPagesAPI();
	const page1 = api.seedPage(['レスポンシブ確認メモ1', '本文サンプル']);
	const page2 = api.seedPage(['レスポンシブ確認メモ2']);
	await api.attach(page);

	const assertNoHorizontalOverflow = async () => {
		const overflow = await page.evaluate(
			() =>
				document.documentElement.scrollWidth -
				document.documentElement.clientWidth,
		);
		expect(overflow).toBeLessThanOrEqual(0);
	};

	// 1. Mobile (375px minimum + 390x844)
	await page.setViewportSize({ width: 375, height: 667 });
	await page.goto(`/pages/${page1.id}`);
	await expect(page.getByTestId('memo-editor')).toBeVisible();
	await expect(page.getByTestId('desktop-sidebar')).toBeHidden();
	await assertNoHorizontalOverflow();

	// Ensure textarea font-size is >= 16px on mobile to prevent iOS Safari zoom.
	const fontSize = await page
		.getByTestId('memo-editor')
		.evaluate((el) => Number.parseFloat(getComputedStyle(el).fontSize));
	expect(fontSize).toBeGreaterThanOrEqual(16);

	await page.setViewportSize({ width: 390, height: 844 });
	await assertNoHorizontalOverflow();
	await page.getByTestId('mobile-sidebar-toggle').click();
	const mobileDrawer = page.getByTestId('mobile-sidebar-drawer');
	await expect(mobileDrawer).toBeVisible();
	await mobileDrawer.getByTestId(`page-item-${page2.id}`).click();
	await expect(page).toHaveURL(`/pages/${page2.id}`);
	await expect(mobileDrawer).toBeHidden();

	// 2. Desktop (1024x768): overlay drawer, no persistent sidebar
	await page.setViewportSize({ width: 1024, height: 768 });
	await assertNoHorizontalOverflow();
	await expect(page.getByTestId('desktop-sidebar')).toBeHidden();
	await page.getByTestId('mobile-sidebar-toggle').click();
	await expect(page.getByTestId('mobile-sidebar-drawer')).toBeVisible();
	await page.keyboard.press('Escape');
	await expect(page.getByTestId('mobile-sidebar-drawer')).toBeHidden();

	// 3. Wide (1280x800): persistent push sidebar with toggle
	await page.setViewportSize({ width: 1280, height: 800 });
	await assertNoHorizontalOverflow();
	await expect(page.getByTestId('desktop-sidebar')).toBeVisible();
	await page.getByTestId('desktop-sidebar-toggle').click();
	await expect(page.getByTestId('desktop-sidebar')).toBeHidden();
	await page.getByTestId('desktop-sidebar-toggle').click();
	await expect(page.getByTestId('desktop-sidebar')).toBeVisible();

	expect(pageErrors).toEqual([]);
});
