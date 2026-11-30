import { expect, test } from '@playwright/test';

test('トップページが表示され /api/health の結果が表示される', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => {
		pageErrors.push(error);
	});

	await page.route('/api/health', async (route) => {
		await route.fulfill({
			status: 200,
			contentType: 'application/json; charset=utf-8',
			body: JSON.stringify({ ok: true }),
		});
	});

	await page.goto('/');

	await expect(page).toHaveTitle('btw-memo');

	const heading = page.getByRole('heading', { name: 'btw-memo' });
	await expect(heading).toBeVisible();
	await expect(heading).toHaveCSS('font-weight', '600');

	const status = page.getByTestId('health-status');
	await expect(status).toHaveText('OK (ok: true)');

	expect(pageErrors).toEqual([]);
});

test('/api/health がエラーを返してもクラッシュせずエラー表示になる', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => {
		pageErrors.push(error);
	});

	await page.route('/api/health', async (route) => {
		await route.fulfill({
			status: 503,
			contentType: 'application/json; charset=utf-8',
			body: JSON.stringify({ ok: false }),
		});
	});

	await page.goto('/');

	const status = page.getByTestId('health-status');
	await expect(status).toHaveText('Error: HTTP 503');

	expect(pageErrors).toEqual([]);
});
