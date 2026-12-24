interface Props {
  downHistory: number[]
  upHistory: number[]
  connected?: boolean
}

function smoothSeries(data: number[]): number[] {
  if (data.length < 3) return data
  return data.map((v, i) => {
    if (i === 0) return v * 0.7 + data[1] * 0.3
    if (i === data.length - 1) return data[i - 1] * 0.3 + v * 0.7
    return data[i - 1] * 0.22 + v * 0.56 + data[i + 1] * 0.22
  })
}

// Fritsch-Carlson monotone cubic spline: smooth rolling hills with zero overshoot spikes.
function buildMonotonePath(points: { x: number; y: number }[]): string {
  const n = points.length
  if (n === 0) return ''
  if (n === 1) return `M ${points[0].x.toFixed(1)} ${points[0].y.toFixed(1)}`

  const dx: number[] = []
  const dy: number[] = []
  const slope: number[] = []
  for (let i = 0; i < n - 1; i++) {
    const h = points[i + 1].x - points[i].x
    const d = points[i + 1].y - points[i].y
    dx.push(h)
    dy.push(d)
    slope.push(h !== 0 ? d / h : 0)
  }

  const m: number[] = new Array(n).fill(0)
  m[0] = slope[0]
  m[n - 1] = slope[n - 2]
  for (let i = 1; i < n - 1; i++) {
    if (slope[i - 1] * slope[i] <= 0) {
      m[i] = 0
    } else {
      m[i] = (slope[i - 1] + slope[i]) / 2
    }
  }

  for (let i = 0; i < n - 1; i++) {
    if (Math.abs(slope[i]) < 1e-6) {
      m[i] = 0
      m[i + 1] = 0
    } else {
      const a = m[i] / slope[i]
      const b = m[i + 1] / slope[i]
      const h = Math.hypot(a, b)
      if (h > 3) {
        const t = 3 / h
        m[i] = t * a * slope[i]
        m[i + 1] = t * b * slope[i]
      }
    }
  }

  let d = `M ${points[0].x.toFixed(1)} ${points[0].y.toFixed(1)}`
  for (let i = 0; i < n - 1; i++) {
    const p1 = points[i]
    const p2 = points[i + 1]
    const h = dx[i]
    const cp1x = p1.x + h / 3
    const cp1y = p1.y + (m[i] * h) / 3
    const cp2x = p2.x - h / 3
    const cp2y = p2.y - (m[i + 1] * h) / 3
    d += ` C ${cp1x.toFixed(1)} ${cp1y.toFixed(1)}, ${cp2x.toFixed(1)} ${cp2y.toFixed(1)}, ${p2.x.toFixed(1)} ${p2.y.toFixed(1)}`
  }
  return d
}

export function TrafficSparkline({ downHistory, upHistory, connected = true }: Props) {
  const width = 440
  const height = 136
  const padTop = 22 // ~16% top breathing room
  const padBottom = 22 // ~16% bottom breathing room
  const plotHeight = height - padTop - padBottom

  const smoothDown = smoothSeries(downHistory)
  const smoothUp = smoothSeries(upHistory)
  const peak = Math.max(...smoothDown, ...smoothUp, 0)
  const maxVal = Math.max(1024 * 128, peak * 1.38)
  const hasTraffic = connected || downHistory.some((v) => v > 0) || upHistory.some((v) => v > 0)

  const toPoints = (data: number[]) => {
    const step = width / Math.max(1, data.length - 1)
    return data.map((val, i) => ({
      x: i * step,
      y: height - padBottom - Math.min(1, Math.max(0, val / maxVal)) * plotHeight,
    }))
  }

  const downPoints = toPoints(smoothDown)
  const upPoints = toPoints(smoothUp)
  const downLine = buildMonotonePath(downPoints)
  const upLine = buildMonotonePath(upPoints)
  const baselineY = height - padBottom
  const downArea = downLine ? `${downLine} L ${width} ${baselineY} L 0 ${baselineY} Z` : ''

  const guideY1 = padTop + plotHeight * 0.33
  const guideY2 = padTop + plotHeight * 0.67

  return (
    <svg
      viewBox={`0 0 ${width} ${height}`}
      preserveAspectRatio="none"
      className="h-[136px] min-h-[126px] w-full flex-1 overflow-visible"
      aria-hidden="true"
    >
      <defs>
        <linearGradient id="ebDownGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="var(--eb-wave-down)" stopOpacity="var(--eb-down-fill)" />
          <stop offset="100%" stopColor="var(--eb-wave-down)" stopOpacity="0" />
        </linearGradient>
      </defs>

      {/* Two subtle horizontal reference guide lines */}
      <line
        x1={0}
        x2={width}
        y1={guideY1}
        y2={guideY1}
        stroke="var(--eb-border-strong)"
        strokeOpacity={0.35}
        strokeWidth={1}
        strokeDasharray="3 4"
        vectorEffect="non-scaling-stroke"
      />
      <line
        x1={0}
        x2={width}
        y1={guideY2}
        y2={guideY2}
        stroke="var(--eb-border-strong)"
        strokeOpacity={0.35}
        strokeWidth={1}
        strokeDasharray="3 4"
        vectorEffect="non-scaling-stroke"
      />

      {!hasTraffic ? (
        <line
          x1={0}
          x2={width}
          y1={baselineY}
          y2={baselineY}
          stroke="var(--eb-border-strong)"
          strokeOpacity={0.65}
          strokeWidth={1.35}
          vectorEffect="non-scaling-stroke"
        />
      ) : (
        <g>
          {downArea && <path d={downArea} fill="url(#ebDownGrad)" />}
          {downLine && (
            <path
              d={downLine}
              fill="none"
              stroke="var(--eb-wave-down)"
              strokeWidth={1.75}
              strokeLinecap="round"
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
          )}
          {upLine && (
            <path
              d={upLine}
              fill="none"
              stroke="var(--eb-wave-up)"
              strokeWidth={1.35}
              strokeDasharray="4 4"
              strokeLinecap="round"
              strokeLinejoin="round"
              vectorEffect="non-scaling-stroke"
            />
          )}
        </g>
      )}
    </svg>
  )
}
