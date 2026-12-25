<script setup>
defineProps({ brand: { type: String, required: true } })
</script>

<template>
  <header>
    <strong>
      <svg viewBox="0 0 32 32" class="brand" aria-hidden="true">
        <rect width="32" height="32" rx="10" fill="var(--brand-color)" />
        <path d="M9 24V9h10a5 5 0 0 1 0 10h-5" stroke="white" stroke-width="4" fill="none" />
        <circle cx="21" cy="24" r="2" fill="#80eddd" />
      </svg>
      {{ brand }}
    </strong>
    <span>
      <svg viewBox="0 0 24 24"><path d="M12 2 4 5v6q0 7 8 11 8-4 8-11V5zM8 11l3 3 5-5" /></svg>
      安全收银台
    </span>
  </header>
</template>

<style scoped>
header strong { min-width: 0 }
header span { flex-shrink: 0 }
</style>
