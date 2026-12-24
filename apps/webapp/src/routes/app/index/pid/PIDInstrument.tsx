import type React from 'react';

export interface PIDInstrumentProps {
  x: number;
  y: number;
  name: string;
  value: number;
  reconciledValue?: number;
  tolerance: number;
  correctionPercent?: number;
  isOutlier?: boolean;
  isRecycle?: boolean;
  selected?: boolean;
  onClick?: (e: React.MouseEvent) => void;
  onDoubleClick?: (e: React.MouseEvent) => void;
}

function formatNumber(n: number): string {
  if (!Number.isFinite(n)) return '—';
  return Number.isInteger(n) ? String(n) : n.toFixed(1);
}

function parseIsaTag(name: string): { letters: string; loop: string } {
  const match = name.trim().match(/^([A-Za-z]+)-?(\d+.*)$/);
  if (match) {
    return { letters: match[1].toUpperCase(), loop: match[2] };
  }
  const clean = name.trim().toUpperCase();
  return { letters: clean.slice(0, 3), loop: clean.slice(3, 7) };
}

export function PIDInstrument({
  x,
  y,
  name,
  value,
  reconciledValue,
  tolerance,
  correctionPercent,
  isOutlier = false,
  isRecycle = false,
  selected = false,
  onClick,
  onDoubleClick,
}: PIDInstrumentProps) {
  const hasReconciliation = reconciledValue !== undefined || correctionPercent !== undefined;

  const deviationPct =
    correctionPercent !== undefined
      ? Math.abs(correctionPercent)
      : reconciledValue !== undefined && value !== 0
        ? Math.abs(((reconciledValue - value) / value) * 100)
        : 0;

  let statusColor = 'var(--border-md)';
  let textColor = 'var(--tx-2)';

  if (isOutlier) {
    statusColor = 'var(--danger)';
    textColor = 'var(--danger)';
  } else if (hasReconciliation) {
    if (deviationPct < 2) {
      statusColor = '#10b981';
      textColor = '#10b981';
    } else {
      statusColor = '#f59e0b';
      textColor = '#f59e0b';
    }
  } else if (selected) {
    statusColor = 'var(--accent)';
    textColor = 'var(--accent)';
  }

  const borderColor = selected ? 'var(--accent)' : statusColor;
  const tagText = isRecycle ? `↺ ${name}` : name;
  const valueText =
    reconciledValue !== undefined
      ? `${formatNumber(value)} → ${formatNumber(reconciledValue)}`
      : formatNumber(value);

  const maxTextChars = Math.max(tagText.length, valueText.length);
  const circleR = 13;
  const textAreaWidth = Math.max(48, maxTextChars * 6.2 + 10);
  const badgeWidth = circleR * 2 + textAreaWidth + 14;
  const badgeHeight = 32;
  const leftX = -badgeWidth / 2;
  const topY = -badgeHeight / 2;
  const circleCx = leftX + circleR + 4;
  const { letters, loop } = parseIsaTag(name);

  const tooltip = [
    `${name}: ${formatNumber(value)}`,
    reconciledValue !== undefined ? `Reconciliado: ${formatNumber(reconciledValue)}` : null,
    `Tol: ±${(tolerance * 100).toFixed(1)}%`,
    isOutlier ? 'Outlier / Erro grosseiro' : null,
  ]
    .filter(Boolean)
    .join(' · ');

  return (
    <g
      transform={`translate(${x}, ${y})`}
      data-instrument-name={name}
      onClick={onClick}
      onDoubleClick={onDoubleClick}
      style={{ cursor: 'pointer', userSelect: 'none' }}
    >
      <title>{tooltip}</title>

      {/* Pulsing alert ring for gross error / outlier */}
      {isOutlier && (
        <rect
          x={leftX - 3}
          y={topY - 3}
          width={badgeWidth + 6}
          height={badgeHeight + 6}
          rx={badgeHeight / 2 + 3}
          fill="none"
          stroke="var(--danger)"
          strokeWidth={2}
        >
          <animate
            attributeName="opacity"
            values="0.9;0.15;0.9"
            dur="1.2s"
            repeatCount="indefinite"
          />
          <animate
            attributeName="stroke-width"
            values="2.5;1;2.5"
            dur="1.2s"
            repeatCount="indefinite"
          />
        </rect>
      )}

      {/* Selection halo */}
      {selected && !isOutlier && (
        <rect
          x={leftX - 3}
          y={topY - 3}
          width={badgeWidth + 6}
          height={badgeHeight + 6}
          rx={badgeHeight / 2 + 3}
          fill="none"
          stroke="var(--accent)"
          strokeWidth={1.5}
          opacity={0.75}
        />
      )}

      {/* Compact ISA-5.1 badge container */}
      <rect
        x={leftX}
        y={topY}
        width={badgeWidth}
        height={badgeHeight}
        rx={badgeHeight / 2}
        fill="var(--canvas-bg)"
        stroke={borderColor}
        strokeWidth={selected || isOutlier || hasReconciliation ? 1.5 : 1.15}
      />

      {/* ISA-5.1 instrument circle with horizontal midline */}
      <circle
        cx={circleCx}
        cy={0}
        r={circleR}
        fill="var(--surface)"
        stroke={statusColor}
        strokeWidth={1.4}
      />
      <line
        x1={circleCx - circleR + 1.5}
        y1={0}
        x2={circleCx + circleR - 1.5}
        y2={0}
        stroke={statusColor}
        strokeWidth={0.9}
        opacity={0.85}
      />
      <text
        x={circleCx}
        y={-2.5}
        textAnchor="middle"
        fontSize={7}
        fontWeight={700}
        fill={textColor}
      >
        {letters}
      </text>
      <text
        x={circleCx}
        y={8}
        textAnchor="middle"
        fontSize={6.5}
        fontWeight={600}
        fill="var(--tx-2)"
      >
        {loop}
      </text>

      {/* Tag name & measured/reconciled value */}
      <text
        x={circleCx + circleR + 6}
        y={-2.5}
        fontSize={9}
        fontWeight={700}
        fill={selected ? 'var(--accent)' : 'var(--tx-1)'}
      >
        {tagText}
      </text>
      <text
        x={circleCx + circleR + 6}
        y={9.5}
        fontSize={9.5}
        fontWeight={600}
        fill={hasReconciliation || isOutlier ? textColor : 'var(--tx-2)'}
      >
        {valueText}
      </text>
    </g>
  );
}
