import { QueryClientProvider } from '@tanstack/react-query';
import { createRootRoute, HeadContent, Scripts } from '@tanstack/react-router';
import { type ReactNode, useState } from 'react';
import { createQueryClient } from '#/lib/query/client';

import appCss from '../styles.css?url';

export const Route = createRootRoute({
	head: () => ({
		meta: [
			{
				charSet: 'utf-8',
			},
			{
				name: 'viewport',
				content: 'width=device-width, initial-scale=1',
			},
			{
				title: 'btw-memo',
			},
		],
		links: [
			{
				rel: 'stylesheet',
				href: appCss,
			},
		],
	}),
	shellComponent: RootDocument,
});

function RootDocument({ children }: { children: ReactNode }) {
	const [queryClient] = useState(() => createQueryClient());

	return (
		<html lang="ja">
			<head>
				<HeadContent />
			</head>
			<body className="min-h-dvh bg-white text-neutral-900 antialiased">
				<QueryClientProvider client={queryClient}>
					{children}
				</QueryClientProvider>
				<Scripts />
			</body>
		</html>
	);
}
