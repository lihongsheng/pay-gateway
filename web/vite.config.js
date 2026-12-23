import { defineConfig, loadEnv } from 'vite'
import vue from '@vitejs/plugin-vue'
import path from 'path'

export default defineConfig(({ mode }) => {
  const env = loadEnv(mode, __dirname, 'VITE_')

  const proxyPath  = env.VITE_API_BASE_URL || '/api'
  const proxyTarget = env.VITE_API_TARGET || 'http://127.0.0.1:8989'
  const outDir = "dist"
  const rollupOptions = {
    input: {
      admin: path.resolve(__dirname, 'index.html'),
      cashier: path.resolve(__dirname, 'payment/web/public/cashier.html')
    },
    output: {
      entryFileNames: 'assets/087AC4D233B64EB0[name].[hash].js',
      chunkFileNames: 'assets/087AC4D233B64EB0[name].[hash].js',
      assetFileNames: 'assets/087AC4D233B64EB0[name].[hash].[ext]'
    }
  }
  return {
    plugins: [vue()],
    experimental: {
      renderBuiltUrl(filename, { hostId }) {
        if (hostId.endsWith('cashier.html')) return '../../../' + filename
      }
    },
    resolve: {
      alias: { '@': path.resolve(__dirname, 'src') }
    },
    server: {
      port: 5173,
      proxy: {
        '/private/v1/': { target: proxyTarget, changeOrigin: true },
        '/public/v1/': { target: proxyTarget, changeOrigin: true },
        [proxyPath]: {
          target: proxyTarget,
          changeOrigin: true,
          rewrite: (p) => p.replace(new RegExp('^' + proxyPath), '')
        },
        '/uploads': {
          target: proxyTarget,
          changeOrigin: true,
        },
      }
    },
    css: {
      preprocessorOptions: {
        scss: {
          api: 'modern-compiler'
        }
      }
    },
    build: {
      minify: 'terser', // 是否进行压缩,boolean | 'terser' | 'esbuild',默认使用terser
      manifest: false, // 是否产出manifest.json
      sourcemap: false, // 是否产出sourcemap.json
      outDir: outDir, // 产出目录
      terserOptions: {
        compress: {
          //生产环境时移除console
          drop_console: true,
          drop_debugger: true
        }
      },
      rollupOptions
    }
  }
})
