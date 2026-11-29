import { expect, test } from '@playwright/test';

test('トップページが表示され Tailwind CSS が適用されている', async ({
	page,
}) => {
	const pageErrors: Error[] = [];
	page.on('pageerror', (error) => {
		pageErrors.push(error);
	});

	await page.goto('/');

	await expect(page).toHaveTitle('btw-memo');

	const heading = page.getByRole('heading', { name: 'btw-memo' });
	await expect(heading).toBeVisible();
	await expect(heading).toHaveCSS('font-weight', '600');

	expect(pageErrors).toEqual([]);
});
