import tailwindcss from '@tailwindcss/vite';
import { tanstackStart } from '@tanstack/react-start/plugin/vite';
import viteReact from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

const apiProxyTarget =
	process.env.API_PROXY_TARGET ??
	`http://127.0.0.1:${process.env.PORT || '8080'}`;

const config = defineConfig({
	resolve: { tsconfigPaths: true },
	plugins: [
		tailwindcss(),
		tanstackStart(),
		viteReact({
			compiler: {
				reportDiagnostics: true,
			},
		}),
	],
	server: {
		proxy: {
			'/api': {
				target: apiProxyTarget,
				changeOrigin: true,
			},
		},
	},
});

export default config;
