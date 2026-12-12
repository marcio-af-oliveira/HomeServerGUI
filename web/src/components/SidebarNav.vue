<template>
  <nav aria-label="Main navigation" class="flex-1 overflow-y-auto p-2">
    <ul class="space-y-1">
      <li v-for="item in items" :key="item.label">
        <router-link
          v-if="item.to"
          :to="item.to"
          :title="item.label"
          :aria-label="item.label"
          class="nav-item"
          :class="collapsed ? 'justify-center' : 'gap-3'"
          active-class=""
          exact-active-class="nav-item-active"
          @click="emit('navigate')"
        >
          <div class="relative inline-flex items-center justify-center">
            <Icon :name="item.icon" :size="20" />
            <span
              v-if="collapsed && item.badgeCount"
              class="absolute -right-1 -top-1 inline-block h-2.5 w-2.5 rounded-full bg-amber-500"
              aria-hidden="true"
            ></span>
          </div>
          <span v-if="!collapsed" class="truncate">{{ item.label }}</span>
          <span
            v-if="!collapsed && item.badgeCount"
            class="ml-auto inline-flex items-center gap-1 rounded-full bg-amber-500/15 px-2 py-0.5 text-xs font-semibold text-amber-700 dark:text-amber-300"
          >
            <Icon name="triangle-alert" :size="12" />
            {{ item.badgeCount }}
          </span>
        </router-link>

        <button
          v-else
          type="button"
          aria-disabled="true"
          :title="`${item.label} - coming soon`"
          :aria-label="`${item.label} (coming soon)`"
          class="nav-item nav-item-disabled"
          :class="collapsed ? 'justify-center' : 'gap-3'"
        >
          <Icon :name="item.icon" :size="20" />
          <template v-if="!collapsed">
            <span class="flex-1 truncate text-left">{{ item.label }}</span>
            <span class="rounded bg-muted px-1.5 py-0.5 text-[10px] uppercase tracking-wide">Soon</span>
          </template>
        </button>
      </li>
    </ul>
  </nav>
</template>

<script setup>
import Icon from './Icon.vue'

defineProps({
  items: { type: Array, required: true },
  collapsed: { type: Boolean, default: false },
})

const emit = defineEmits(['navigate'])
</script>
