import { defineConfig } from 'vite';
import solid from '@solidjs/vite-plugin';
import { fileURLToPath } from 'node:url';

export default defineConfig({
    plugins: [solid()],
    build: {
        lib: { entry: fileURLToPath(new URL('./src/index.tsx', import.meta.url)), name: 'AlmaChat', formats: ['iife'], fileName: () => 'chat.js' },
        outDir: '../media',
        emptyOutDir: true,
        minify: true,
        sourcemap: false,
    },
});
