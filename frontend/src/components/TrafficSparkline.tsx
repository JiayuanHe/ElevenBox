interface Props {
  downHistory: number[]
  upHistory: number[]
}

export function TrafficSparkline({ downHistory, upHistory }: Props) {
  const width = 460
  const height = 110
  const maxVal = Math.max(1024 * 64, ...downHistory, ...upHistory)

  const buildPath = (data: number[]) => {
    if (data.length === 0) return ''
    const step = width / Math.max(1, data.length - 1)
    return data
      .map((val, i) => {
        const x = i * step
        const y = height - 8 - (val / maxVal) * (height - 16)
        return `${i === 0 ? 'M' : 'L'} ${x.toFixed(1)} ${y.toFixed(1)}`
      })
      .join(' ')
  }

  const downLine = buildPath(downHistory)
  const upLine = buildPath(upHistory)
  const downArea = downLine ? `${downLine} L ${width} ${height} L 0 ${height} Z` : ''

  return (
    <svg viewBox={`0 0 ${width} ${height}`} className="h-28 w-full overflow-visible">
      <defs>
        <linearGradient id="downGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="var(--eb-down)" stopOpacity="var(--eb-down-fill)" />
          <stop offset="100%" stopColor="var(--eb-down)" stopOpacity="0.0" />
        </linearGradient>
        <linearGradient id="upGrad" x1="0" y1="0" x2="0" y2="1">
          <stop offset="0%" stopColor="var(--eb-up)" stopOpacity="var(--eb-up-fill)" />
          <stop offset="100%" stopColor="var(--eb-up)" stopOpacity="0" />
        </linearGradient>
      </defs>
      {[0.25, 0.5, 0.75].map((ratio) => (
        <line
          key={ratio}
          x1={0}
          x2={width}
          y1={height * ratio}
          y2={height * ratio}
          stroke="currentColor" strokeOpacity=".45"
          className="text-slate-200 dark:text-slate-800/80"
          strokeDasharray="3 4"
        />
      ))}
      <line x1="0" x2={width} y1={height - 8} y2={height - 8} stroke="#94a3b8" strokeOpacity=".18" />
      {downArea && <path d={downArea} fill="url(#downGrad)" />}
      {upLine && <path d={`${upLine} L ${width} ${height} L 0 ${height} Z`} fill="url(#upGrad)" />}
      {downLine && (
        <path
          d={downLine}
          fill="none"
          stroke="var(--eb-down)"
          strokeWidth="2.2"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}
      {upLine && (
        <path
          d={upLine}
          fill="none"
          stroke="var(--eb-up)"
          strokeWidth="1.8"
          strokeLinecap="round"
          strokeLinejoin="round"
        />
      )}
    </svg>
  )
}
