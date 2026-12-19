<template>
  <router-view />
</template>

<script setup>
import { useDarkMode } from '@/composables/useDarkMode'
import './styles/ui.css'
useDarkMode()
</script>
