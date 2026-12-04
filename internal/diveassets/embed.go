package diveassets

import _ "embed"

// EchartsLib is the pinned ECharts UMD build inlined into every Dive bundle
// so artifacts render identically offline and after sharing. Keep in sync
// with frontend/package.json (echarts dependency).
//
//go:embed echarts.min.js
var EchartsLib string
