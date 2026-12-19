import { computed, ref } from 'vue'

// 只用于已加载完整数据的列表。分页接口由页面把搜索条件传给后端。
export function useListSearch(rows, fields, { tree = false } = {}) {
  const keyword = ref('')
  const search = value => { keyword.value = value.toLowerCase() }
  const matches = row => fields.some(field => String(row[field] ?? '').toLowerCase().includes(keyword.value))

  function filterTree(nodes) {
    const result = []
    for (const node of nodes) {
      if (matches(node)) {
        result.push(node)
      } else if (node.children?.length) {
        const children = filterTree(node.children)
        if (children.length) result.push({ ...node, children })
      }
    }
    return result
  }

  const filteredList = computed(() => {
    if (!keyword.value) return rows.value
    return tree ? filterTree(rows.value) : rows.value.filter(matches)
  })
  return { filteredList, search }
}
