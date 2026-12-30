import { build } from 'vite'
import { writeFile } from 'node:fs/promises'
import { join } from 'node:path'
const outDir = process.argv[2]
await build({
  configFile: false,
  build: {
    outDir, emptyOutDir: false, cssCodeSplit: false,
    rollupOptions: {
      input: 'src/extension-preview.tsx',
      output: { entryFileNames: 'preview.js', assetFileNames: '[name][extname]' },
    },
  },
})
await writeFile(join(outDir, 'index.html'), `<!doctype html>
<html lang="ru"><meta charset="utf-8"><title>WayPay · Стенд расширений</title>
<link rel="stylesheet" href="/style.css"><div id="root"></div><script type="module" src="/preview.js"></script></html>`)
