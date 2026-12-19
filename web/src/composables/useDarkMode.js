import { ref, watchEffect } from 'vue'

const DARK_KEY = 'pay-gateway-dark'
const system = window.matchMedia('(prefers-color-scheme: dark)')
const saved = localStorage.getItem(DARK_KEY)
const isDark = ref(saved === null ? system.matches : saved === 'true')

watchEffect(() => {
  document.documentElement.classList.toggle('dark', isDark.value)
})

function followSystem(event) {
  isDark.value = event.matches
}
if (saved === null) system.addEventListener('change', followSystem)

export function useDarkMode() {
  function toggle() {
    system.removeEventListener('change', followSystem)
    isDark.value = !isDark.value
    localStorage.setItem(DARK_KEY, String(isDark.value))
  }
  return { isDark, toggle }
}
