<script setup lang="ts">
import { computed } from 'vue'
import type { Quote } from './types'
import type { SortKey } from './quotes'
import { direction, format, signed } from './quotes'
import { t } from './strings'
const props = defineProps<{ rows: Quote[]; watchlist: string[]; sortKey: SortKey; desc: boolean; compact?: boolean }>()
defineEmits<{ select: [code: string]; toggle: [code: string]; sort: [key: SortKey] }>()
const columns: SortKey[] = ['code', 'name', 'close', 'change', 'percent', 'volume', 'value', 'pe', 'yield', 'pb']
const watched = computed(() => new Set(props.watchlist))
</script>

<template>
  <div class="table-scroll quote-table" tabindex="0" role="region" :aria-label="t.stocks">
    <table>
      <thead><tr>
        <th scope="col"><span class="sr-only">{{ t.watch }}</span></th>
        <th v-for="key of (compact ? columns.slice(0, 7) : columns)" :key="key" scope="col"
          :aria-sort="sortKey === key ? (desc ? 'descending' : 'ascending') : undefined">
          <button type="button" class="table-sort" @click="$emit('sort', key)">
            {{ t[key] }}<span v-if="sortKey === key" aria-hidden="true">{{ desc ? '↓' : '↑' }}</span>
          </button>
        </th>
      </tr></thead>
      <tbody>
        <tr v-for="q of rows" :key="q.code">
          <td><button type="button" class="star" :class="{ selected: watched.has(q.code) }" :aria-pressed="watched.has(q.code)"
            :aria-label="(watched.has(q.code) ? t.watchRemove : t.watchAdd) + ' ' + q.code" @click="$emit('toggle', q.code)">
            <svg aria-hidden="true" viewBox="0 0 24 24" width="16" height="16" :fill="watched.has(q.code) ? 'currentColor' : 'none'" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round"><path d="m12 3 2.8 5.7 6.2.9-4.5 4.4 1.1 6.2-5.6-3-5.6 3 1.1-6.2L3 9.6l6.2-.9z" /></svg>
          </button></td>
          <td><button class="code-link" type="button" @click="$emit('select', q.code)">{{ q.code }}</button></td>
          <td><button class="name-link" type="button" @click="$emit('select', q.code)">{{ q.name }}</button><small v-if="!compact" class="exchange">{{ q.exchange === 'otc' ? '上櫃' : '上市' }}</small></td>
          <td>{{ format(q.close) }}</td><td :class="direction(q.change)">{{ signed(q.change) }}</td>
          <td :class="direction(q.percent)">{{ signed(q.percent, '%') }}</td><td>{{ format(q.volume) }}</td><td>{{ format(q.value) }}</td>
          <template v-if="!compact"><td>{{ format(q.pe) }}</td><td>{{ format(q.yield, '%') }}</td><td>{{ format(q.pb) }}</td></template>
        </tr>
      </tbody>
    </table>
  </div>
</template>
