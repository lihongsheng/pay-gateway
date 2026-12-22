<script setup>
import { computed, useId } from 'vue'
import { choices, control, get, keys, newItem, placeholder, pointer } from './core'

const props = defineProps({
  schema: Object, root: Object, path: Array, change: Function,
  required: Boolean, disabled: Boolean, errors: Object
})
const id = useId()
const val = computed(() => get(props.root, props.path))
const list = computed(() => Array.isArray(val.value) ? val.value : [])
const input = computed(() => control(props.schema))
const error = computed(() => props.errors[pointer(props.path)])
const title = computed(() => props.schema.title ?? props.path.at(-1))
const set = value => props.change(props.path, value)
</script>

<template>
  <div class="sf-field">
    <template v-if="schema.type === 'object'">
      <h4 v-if="title">{{ title }}</h4>
      <SchemaField v-for="key in keys(schema)" :key="key" :path="[...path, key]"
        :schema="schema.properties[key]" :root="root" :errors="errors" :disabled="disabled"
        :required="schema.required?.includes(key)" :change="change" />
    </template>
    <template v-else-if="schema.type === 'array' && input !== 'checkbox' && schema.items">
      <h4>{{ title }}</h4>
      <div v-for="(_, i) in list" :key="i" class="sf-item">
        <SchemaField :schema="schema.items" :path="[...path, i]" :root="root"
          :errors="errors" :disabled="disabled" :change="change" />
        <el-button :disabled="disabled" link type="danger" @click="set(list.filter((_, j) => i !== j))">删除</el-button>
      </div>
      <el-button :disabled="disabled" @click="set([...list, newItem(schema.items)])">新增一项</el-button>
    </template>
    <template v-else>
      <label :for="id"><span v-if="required" class="sf-error">* </span>{{ title }}</label>
      <el-select v-if="input === 'select'" :id="id" :model-value="val" :disabled="disabled"
        :placeholder="placeholder(schema) || '请选择'" clearable @update:model-value="set">
        <el-option v-for="(opt, i) in choices(schema)" :key="i" v-bind="opt" />
      </el-select>
      <el-radio-group v-else-if="input === 'radio'" :model-value="val" :disabled="disabled" @update:model-value="set">
        <el-radio v-for="(opt, i) in choices(schema)" :key="i" :value="opt.value">{{ opt.label }}</el-radio>
      </el-radio-group>
      <el-checkbox-group v-else-if="input === 'checkbox' && schema.type === 'array'"
        :model-value="list" :disabled="disabled" @update:model-value="set">
        <el-checkbox v-for="(opt, i) in choices(schema)" :key="i" :value="opt.value">{{ opt.label }}</el-checkbox>
      </el-checkbox-group>
      <el-switch v-else-if="input === 'switch' || input === 'checkbox'" :id="id"
        :model-value="val" :disabled="disabled" @update:model-value="set" />
      <el-input-number v-else-if="input === 'number'" :id="id" :model-value="val" :disabled="disabled"
        @update:model-value="v => set(v ?? undefined)" />
      <el-input v-else :id="id" :type="input" :model-value="val" :disabled="disabled"
        :placeholder="placeholder(schema)" :show-password="input === 'password'"
        :rows="schema['x-ui']?.rows || 4" :autocomplete="schema.writeOnly ? 'new-password' : 'off'"
        :spellcheck="false" @update:model-value="set" />
    </template>
    <small v-if="error" role="alert" class="sf-error">{{ error }}</small>
    <small v-else-if="schema.description">{{ schema.description }}</small>
  </div>
</template>

<style scoped>
.sf-field { display: grid; gap: 6px; min-width: 0; width: 100%; line-height: 1.5; color: var(--el-text-color-regular); }
.sf-field .sf-field { margin-bottom: 8px; }
h4 { margin: 6px 0; color: var(--el-text-color-primary); }
.sf-field > .sf-field:has(> h4), .sf-item { background: var(--el-fill-color-blank); border: 1px solid var(--el-border-color-light); padding: 14px; border-radius: 8px; box-sizing: border-box; }
small { color: var(--el-text-color-secondary); overflow-wrap: anywhere; }
.sf-error { color: var(--el-color-danger); }
</style>
