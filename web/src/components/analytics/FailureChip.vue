<script setup lang="ts">
import { computed } from 'vue'
import type { BuildFailure } from '../../types/api'
import { failureCategory } from '../../utils/failure'

const props = defineProps<{ failure: BuildFailure }>()
const category = computed(() => failureCategory(props.failure))
</script>

<template>
  <span class="cause" :title="`${category.label} failure: ${failure.reason}`">
    <v-icon :icon="category.icon" :color="category.color" size="14" />
    {{ category.label }}
  </span>
</template>

<style scoped>
.cause {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  font-size: 0.75rem;
  color: var(--text-secondary);
  border: 1px solid var(--border-color);
  border-radius: 999px;
  white-space: nowrap;
}
</style>
