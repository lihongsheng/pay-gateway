// 菜单选择器和动态路由共用同一组懒加载组件。
const modules = import.meta.glob(['/src/views/**/*.vue', '/src/plugin/*/view/**/*.vue'])

// 已安装系统的菜单记录可能仍指向迁移前的页面。选择器只展示新路径。
const legacyPaths = new Map([
  ['plugin/routing/index', 'plugin/routing/view/index'],
  ['plugin/example/index', 'plugin/example/view/index'],
  ['plugin/list/index', 'plugin/list/view/index']
])

export function resolveMenuPath(path) {
  return legacyPaths.get(path) ?? path
}

// 保持后台已保存的路径格式，例如 system/user/index 和 plugin/mch/view/index。
export const menuComponents = new Map()
for (const [file, load] of Object.entries(modules)) {
  const path = file.replace(/^\/src\/(views\/)?/, '').replace(/\.vue$/, '')
  menuComponents.set(path, load)
}

export function buildComponentTree() {
  const views = { label: 'views', value: 'views/', children: [] }
  const plugin = { label: 'plugin', value: 'plugin/', children: [] }

  for (const path of [...menuComponents.keys()].sort()) {
    const parts = path.split('/')
    let parent = views
    if (path.startsWith('plugin/')) {
      parent = plugin
      parts.shift()
    }
    const label = parts.pop()
    for (const part of parts) {
      const value = parent.value + part + '/'
      let dir = parent.children.find(node => node.value === value)
      if (!dir) {
        dir = { label: part, value, children: [] }
        parent.children.push(dir)
      }
      parent = dir
    }
    parent.children.push({ label, value: path })
  }

  return [{ label: 'Layout', value: 'Layout' }, views, plugin]
}
