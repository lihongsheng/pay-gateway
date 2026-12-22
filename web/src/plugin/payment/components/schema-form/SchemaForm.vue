<script setup>
import { computed, watch } from 'vue'
import { defaults, update, compile } from './core'
import SchemaField from './SchemaField.vue'

const props = defineProps({
  schema: { type: Object, required: true },
  modelValue: { type: Object, default: () => ({}) },
  disabled: Boolean,
  errors: { type: Object, default: () => ({}) }
})
const emit = defineEmits(['update:modelValue'])
const validator = computed(() => compile(props.schema))
const validate = () => validator.value(props.modelValue)
defineExpose({ validate })
watch(() => props.schema, schema => {
  emit('update:modelValue', defaults(schema, props.modelValue))
}, { immediate: true })
function change(path, value) {
  if (!props.disabled) emit('update:modelValue', update(props.modelValue, path, value))
}
</script>

<template>
  <SchemaField :schema="schema" :root="modelValue" :path="[]" :errors="errors"
    :disabled="disabled" :change="change" />
</template>
