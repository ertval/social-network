import { defineConfig } from 'vitest/config';
import react from '@vitejs/plugin-react';
import path from 'path';

export default defineConfig({
  plugins: [react()],
  test: {
    environment: 'jsdom',
    globals: true,
    setupFiles: ['./vitest.setup.ts'],
    // React 19 exports `act` only from its development build. If the ambient
    // shell sets NODE_ENV=production, react loads production builds where
    // `React.act` is undefined, and @testing-library/react falls back to the
    // deprecated react-dom/test-utils shim which throws
    // "TypeError: React.act is not a function". Force test builds.
    env: {
      NODE_ENV: 'test',
    },
    coverage: {
      reporter: ['text', 'json', 'html'],
    },
    include: ['src/**/*.{test,spec}.{ts,tsx}'],
    exclude: ['**/node_modules/**', '**/.git/**'],
  },
  resolve: {
    alias: {
      '@': path.resolve(__dirname, './src'),
    },
  },
});
