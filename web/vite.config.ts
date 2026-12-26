import fs from 'node:fs';
import path from 'node:path';
import { defineConfig, type Plugin } from 'vite';
import react from '@vitejs/plugin-react';
import tailwindcss from '@tailwindcss/vite';

function copyExcalidrawFonts(): Plugin {
  const fontsSrc = path.resolve(
    import.meta.dirname,
    'node_modules/@excalidraw/excalidraw/dist/prod/fonts'
  );
  const fontsDest = path.resolve(import.meta.dirname, 'dist/excalidraw-assets/fonts');
  const MIME_BY_EXT: Record<string, string> = {
    '.woff2': 'font/woff2',
    '.woff': 'font/woff',
    '.ttf': 'font/ttf',
    '.otf': 'font/otf',
  };

  return {
    name: 'copy-excalidraw-fonts',
    configureServer(server) {
      server.middlewares.use('/excalidraw-assets/fonts', (req, res, next) => {
        if (!req.url || !fs.existsSync(fontsSrc)) return next();
        let decoded = '';
        try {
          decoded = decodeURIComponent(req.url.split('?')[0] ?? '');
        } catch {
          return next();
        }
        const relPath = decoded.replace(/^\/+/, '');
        const candidate = path.resolve(fontsSrc, relPath);
        if (!candidate.startsWith(fontsSrc + path.sep)) return next();
        if (!fs.existsSync(candidate) || !fs.statSync(candidate).isFile()) return next();
        const ext = path.extname(candidate).toLowerCase();
        res.setHeader('Content-Type', MIME_BY_EXT[ext] ?? 'application/octet-stream');
        fs.createReadStream(candidate).pipe(res);
      });
    },
    closeBundle() {
      if (!fs.existsSync(fontsSrc)) return;
      fs.mkdirSync(path.dirname(fontsDest), { recursive: true });
      fs.cpSync(fontsSrc, fontsDest, { recursive: true });
    },
  };
}

export default defineConfig({
  plugins: [react(), tailwindcss(), copyExcalidrawFonts()],
  server: {
    port: 5173,
    proxy: {
      '/api': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
      '/healthz': {
        target: 'http://127.0.0.1:8080',
        changeOrigin: false,
      },
    },
  },
  build: {
    target: ['chrome123', 'safari17.5', 'firefox120'],
    rollupOptions: {
      output: {
        // Strict lazy chunk boundaries keeping core shell well below 180 KiB gzip.
        manualChunks: (id) => {
          if (
            id.includes('vite/preload-helper') ||
            id.includes('node_modules/react/') ||
            id.includes('node_modules/react-dom/') ||
            id.includes('node_modules/scheduler/') ||
            id.includes('node_modules/use-sync-external-store')
          ) {
            return 'vendor-react';
          }
          if (
            id.includes('node_modules/@floating-ui/') ||
            id.includes('node_modules/@base-ui/utils/') ||
            id.includes('node_modules/@base-ui/react/floating-ui-react/') ||
            id.includes('node_modules/@base-ui/react/internals/') ||
            id.includes('node_modules/@base-ui/react/utils/') ||
            id.includes('node_modules/@base-ui/react/menu/') ||
            id.includes('node_modules/@base-ui/react/tooltip/') ||
            id.includes('node_modules/@base-ui/react/switch/')
          ) {
            return 'vendor-base-ui';
          }
          if (
            id.includes('node_modules/@tiptap') ||
            id.includes('node_modules/prosemirror') ||
            id.includes('node_modules/marked') ||
            id.includes('node_modules/dompurify')
          ) {
            return 'chunk-tiptap';
          }
          if (
            id.includes('node_modules/@codemirror') ||
            id.includes('node_modules/codemirror') ||
            id.includes('node_modules/@lezer')
          ) {
            return 'chunk-codemirror';
          }
          if (
            id.includes('node_modules/@excalidraw/') ||
            id.includes('node_modules/roughjs') ||
            id.includes('node_modules/perfect-freehand') ||
            id.includes('node_modules/points-on-curve') ||
            id.includes('node_modules/browser-fs-access') ||
            id.includes('node_modules/pako')
          ) {
            return 'chunk-heavy-excalidraw';
          }
          if (
            id.includes('node_modules/mermaid') ||
            id.includes('node_modules/@mermaid-js/') ||
            id.includes('node_modules/katex') ||
            id.includes('node_modules/d3') ||
            id.includes('node_modules/dagre') ||
            id.includes('node_modules/cytoscape') ||
            id.includes('node_modules/chevrotain') ||
            id.includes('node_modules/khroma') ||
            id.includes('node_modules/langium') ||
            id.includes('node_modules/cose-bilkent') ||
            id.includes('node_modules/layout-base') ||
            id.includes('node_modules/lodash-es') ||
            id.includes('node_modules/stylis') ||
            id.includes('node_modules/elkjs') ||
            id.includes('node_modules/dayjs')
          ) {
            return 'chunk-heavy-mermaid';
          }
          return undefined;
        },
      },
    },
  },
});
