<template>
  <div class="data-chart">
    <div ref="chartEl" class="data-chart__canvas" role="img" :aria-label="data.title" />
    <p v-if="data.truncated" class="data-chart__note">{{ $t('dataConnections.truncated') }}</p>
  </div>
</template>

<script setup lang="ts">
import { onMounted, onBeforeUnmount, ref, watch } from 'vue'
import * as echarts from 'echarts/core'
import { BarChart, LineChart, PieChart } from 'echarts/charts'
import {
  GridComponent,
  LegendComponent,
  TitleComponent,
  TooltipComponent,
} from 'echarts/components'
import { CanvasRenderer } from 'echarts/renderers'
import type { DataChartData } from '@/types/tool-results'

echarts.use([
  BarChart,
  LineChart,
  PieChart,
  GridComponent,
  LegendComponent,
  TitleComponent,
  TooltipComponent,
  CanvasRenderer,
])

const props = defineProps<{ data: DataChartData }>()

const chartEl = ref<HTMLElement | null>(null)
let chart: echarts.ECharts | null = null

function render() {
  if (!chartEl.value) return
  if (!chart) {
    chart = echarts.init(chartEl.value)
    const onResize = () => chart?.resize()
    window.addEventListener('resize', onResize)
  }
  chart.setOption(props.data.option as echarts.EChartsCoreOption, true)
}

onMounted(render)

watch(
  () => props.data.option,
  () => render(),
  { deep: true },
)

onBeforeUnmount(() => {
  chart?.dispose()
  chart = null
})
</script>

<style scoped lang="less">
.data-chart__canvas {
  width: 100%;
  height: 360px;
}

.data-chart__note {
  color: var(--td-text-color-secondary);
  font-size: var(--app-text-sm);
  margin: 8px 0 0;
}
</style>
