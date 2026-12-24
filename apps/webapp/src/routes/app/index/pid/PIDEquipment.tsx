import type React from 'react';

export type EquipmentKind =
  | 'column'
  | 'tank'
  | 'reactor'
  | 'separator'
  | 'boiler'
  | 'source'
  | 'sink'
  | 'process';

export type EquipmentRole = 'entrada' | 'saída' | 'processo' | 'isolado';

export interface EquipmentSpec {
  kind: EquipmentKind;
  tag: string;
  width: number;
  height: number;
}

export interface PIDEquipmentProps {
  id: string;
  label: string;
  role: EquipmentRole;
  x: number;
  y: number;
  selected?: boolean;
  editMode?: boolean;
  levelPercent?: number;
  inCount: number;
  outCount: number;
  onMouseDown?: (e: React.MouseEvent) => void;
  onDoubleClick?: () => void;
  onPortClick?: (portType: 'source' | 'target', portId: string) => void;
}

export function inferEquipmentSpec(label: string, role: EquipmentRole): EquipmentSpec {
  const l = label.toLowerCase();

  if (role === 'entrada') {
    return { kind: 'source', tag: 'ENTRADA', width: 156, height: 64 };
  }
  if (role === 'saída') {
    return { kind: 'sink', tag: 'SAÍDA', width: 156, height: 64 };
  }
  if (l.includes('coluna') || l.includes('destil') || l.includes('retif') || /\bc-\d+/i.test(label)) {
    return { kind: 'column', tag: 'COLUNA', width: 156, height: 108 };
  }
  if (l.includes('caldeira') || l.includes('vapor') || l.includes('trocador') || /\bk-\d+|\be-\d+/i.test(label)) {
    return { kind: 'boiler', tag: 'UTILIDADE / VAPOR', width: 164, height: 80 };
  }
  if (l.includes('centríf') || l.includes('centrif') || l.includes('separ') || l.includes('bomba') || /\bcf-\d+|\bp-\d+/i.test(label)) {
    return { kind: 'separator', tag: 'SEPARAÇÃO', width: 164, height: 80 };
  }
  if (l.includes('dorna') || l.includes('ferment') || l.includes('reator') || /\bf-\d+/i.test(label)) {
    return { kind: 'reactor', tag: 'REATOR / DORNA', width: 164, height: 80 };
  }
  if (l.includes('tanque') || l.includes('vaso') || l.includes('mosto') || /\bt-\d+|\bv-\d+/i.test(label)) {
    return { kind: 'tank', tag: 'TANQUE / VASO', width: 164, height: 80 };
  }

  return { kind: 'process', tag: role.toUpperCase(), width: 164, height: 80 };
}

function getRolePalette(role: EquipmentRole) {
  switch (role) {
    case 'entrada':
      return { fill: 'var(--node-src)', stroke: 'var(--node-src-b)' };
    case 'saída':
      return { fill: 'var(--node-snk)', stroke: 'var(--node-snk-b)' };
    case 'processo':
      return { fill: 'var(--node-mrg)', stroke: 'var(--node-mrg-b)' };
    case 'isolado':
    default:
      return { fill: 'var(--node-prc)', stroke: 'var(--node-prc-b)' };
  }
}

function splitLabel(label: string, maxCharsPerLine = 14): string[] {
  const words = label.trim().split(/\s+/);
  if (words.length === 0) return [''];

  const lines: string[] = [];
  let current = '';

  for (const word of words) {
    const candidate = current ? `${current} ${word}` : word;
    if (candidate.length <= maxCharsPerLine) {
      current = candidate;
    } else {
      if (current) lines.push(current);
      current = word.length > maxCharsPerLine ? `${word.slice(0, maxCharsPerLine - 1)}…` : word;
      if (lines.length === 1) {
        // Cap at 2 lines total
        break;
      }
    }
  }

  if (current && lines.length < 2) {
    lines.push(current);
  }

  return lines.slice(0, 2);
}

function portY(index: number, total: number, height: number): number {
  return ((index + 1) / (total + 1)) * height;
}

function EquipmentGraphic({
  id,
  kind,
  width,
  height,
  stroke,
  fill,
  levelPercent,
}: {
  id: string;
  kind: EquipmentKind;
  width: number;
  height: number;
  stroke: string;
  fill: string;
  levelPercent: number;
}) {
  const clampedLevel = Math.max(0, Math.min(100, levelPercent));
  const clipId = `pid-tank-clip-${id.replace(/[^a-zA-Z0-9_-]/g, '_')}`;

  switch (kind) {
    case 'column': {
      // Distillation column with rounded domes and dashed trays
      const vx = 12;
      const vy = 8;
      const vw = 38;
      const vh = height - 16;
      const rx = vw / 2;
      return (
        <g>
          <rect
            x={vx}
            y={vy}
            width={vw}
            height={vh}
            rx={rx}
            fill={fill}
            stroke={stroke}
            strokeWidth={1.75}
          />
          {/* Dome seam lines */}
          <line x1={vx + 3} y1={vy + 16} x2={vx + vw - 3} y2={vy + 16} stroke={stroke} strokeWidth={1} opacity={0.5} />
          <line x1={vx + 3} y1={vy + vh - 16} x2={vx + vw - 3} y2={vy + vh - 16} stroke={stroke} strokeWidth={1} opacity={0.5} />
          {/* Dashed trays */}
          {[0.32, 0.44, 0.56, 0.68].map((ratio) => {
            const ty = vy + vh * ratio;
            return (
              <line
                key={ratio}
                x1={vx + 4}
                y1={ty}
                x2={vx + vw - 4}
                y2={ty}
                stroke={stroke}
                strokeWidth={1.25}
                strokeDasharray="3 2"
                opacity={0.85}
              />
            );
          })}
          {/* Top & bottom nozzle stubs */}
          <line x1={vx + vw / 2} y1={vy - 4} x2={vx + vw / 2} y2={vy} stroke={stroke} strokeWidth={1.5} />
          <line x1={vx + vw / 2} y1={vy + vh} x2={vx + vw / 2} y2={vy + vh + 4} stroke={stroke} strokeWidth={1.5} />
        </g>
      );
    }

    case 'tank': {
      // Tank with animated/filled level bar
      const vx = 12;
      const vy = 11;
      const vw = 44;
      const vh = height - 22;
      const innerH = vh - 6;
      const fillH = (innerH * clampedLevel) / 100;
      const fillY = vy + 3 + (innerH - fillH);

      return (
        <g>
          <defs>
            <clipPath id={clipId}>
              <rect x={vx + 2} y={vy + 2} width={vw - 4} height={vh - 4} rx={8} />
            </clipPath>
          </defs>
          <rect
            x={vx}
            y={vy}
            width={vw}
            height={vh}
            rx={10}
            fill={fill}
            stroke={stroke}
            strokeWidth={1.75}
          />
          <g clipPath={`url(#${clipId})`}>
            <rect
              x={vx + 2}
              y={fillY}
              width={vw - 4}
              height={fillH}
              fill={stroke}
              opacity={0.28}
              style={{ transition: 'y 0.35s ease, height 0.35s ease' }}
            />
            <line
              x1={vx + 2}
              y1={fillY}
              x2={vx + vw - 2}
              y2={fillY}
              stroke={stroke}
              strokeWidth={1.4}
              opacity={0.85}
              style={{ transition: 'y 0.35s ease' }}
            />
          </g>
          {/* Top elliptical rim */}
          <ellipse cx={vx + vw / 2} cy={vy + 5} rx={vw / 2 - 2} ry={3} fill="none" stroke={stroke} strokeWidth={1} opacity={0.5} />
          <text
            x={vx + vw / 2}
            y={vy + vh / 2 + 3}
            textAnchor="middle"
            fontSize={8.5}
            fontWeight={700}
            fill="var(--tx-1)"
            opacity={0.9}
          >
            {Math.round(clampedLevel)}%
          </text>
        </g>
      );
    }

    case 'reactor': {
      // Reactor with internal agitator impeller
      const vx = 13;
      const vy = 13;
      const vw = 42;
      const vh = height - 22;
      const cx = vx + vw / 2;
      const shaftTop = vy - 6;
      const shaftBottom = vy + vh - 12;

      return (
        <g>
          {/* Motor drive cap */}
          <rect x={cx - 6} y={shaftTop - 2} width={12} height={6} rx={1.5} fill={stroke} opacity={0.85} />
          {/* Vessel body */}
          <path
            d={`M ${vx} ${vy + 8} Q ${cx} ${vy - 2} ${vx + vw} ${vy + 8} L ${vx + vw} ${vy + vh - 8} Q ${cx} ${vy + vh + 2} ${vx} ${vy + vh - 8} Z`}
            fill={fill}
            stroke={stroke}
            strokeWidth={1.75}
          />
          {/* Impeller shaft */}
          <line x1={cx} y1={shaftTop + 4} x2={cx} y2={shaftBottom} stroke={stroke} strokeWidth={1.5} />
          {/* Upper & lower impeller blades */}
          <path
            d={`M ${cx - 10} ${shaftBottom - 10} L ${cx + 10} ${shaftBottom - 6}`}
            stroke={stroke}
            strokeWidth={1.75}
            strokeLinecap="round"
          />
          <path
            d={`M ${cx - 12} ${shaftBottom} L ${cx + 12} ${shaftBottom - 3} M ${cx - 12} ${shaftBottom - 3} L ${cx + 12} ${shaftBottom}`}
            stroke={stroke}
            strokeWidth={1.6}
            strokeLinecap="round"
          />
          <circle cx={cx} cy={shaftBottom - 1.5} r={2.2} fill={stroke} />
        </g>
      );
    }

    case 'separator': {
      // Centrifuge / separator with rotor circle
      const cx = 34;
      const cy = height / 2;
      return (
        <g>
          <circle cx={cx} cy={cy} r={23} fill={fill} stroke={stroke} strokeWidth={1.75} />
          <circle cx={cx} cy={cy} r={14} fill="none" stroke={stroke} strokeWidth={1.3} strokeDasharray="4 2" />
          <line x1={cx - 13} y1={cy} x2={cx + 13} y2={cy} stroke={stroke} strokeWidth={1.4} />
          <line x1={cx} y1={cy - 13} x2={cx} y2={cy + 13} stroke={stroke} strokeWidth={1.4} />
          <circle cx={cx} cy={cy} r={3.5} fill={stroke} />
        </g>
      );
    }

    case 'boiler': {
      // Boiler / heat exchanger with steam coil
      const vx = 11;
      const vy = 14;
      const vw = 46;
      const vh = height - 28;
      const midY = vy + vh / 2;

      return (
        <g>
          <rect x={vx} y={vy} width={vw} height={vh} rx={7} fill={fill} stroke={stroke} strokeWidth={1.75} />
          {/* Serpentine steam coil */}
          <path
            d={`M ${vx - 3} ${midY + 6} L ${vx + 8} ${midY + 6} Q ${vx + 13} ${midY - 12} ${vx + 19} ${midY} T ${vx + 31} ${midY} T ${vx + 41} ${midY - 6} L ${vx + vw + 3} ${midY - 6}`}
            fill="none"
            stroke={stroke}
            strokeWidth={1.65}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>
      );
    }

    case 'source': {
      // Source terminal chevron shape
      return (
        <g>
          <path
            d={`M 8 10 L ${width - 20} 10 L ${width - 6} ${height / 2} L ${width - 20} ${height - 10} L 8 ${height - 10} Z`}
            fill={fill}
            stroke={stroke}
            strokeWidth={1.75}
            strokeLinejoin="round"
          />
          <line x1={14} y1={16} x2={14} y2={height - 16} stroke={stroke} strokeWidth={2.5} strokeLinecap="round" />
        </g>
      );
    }

    case 'sink': {
      // Sink terminal receiving shape
      return (
        <g>
          <path
            d={`M 6 ${height / 2} L 20 10 L ${width - 8} 10 L ${width - 8} ${height - 10} L 20 ${height - 10} Z`}
            fill={fill}
            stroke={stroke}
            strokeWidth={1.75}
            strokeLinejoin="round"
          />
          <circle cx={width - 20} cy={height / 2} r={7} fill="none" stroke={stroke} strokeWidth={1.4} />
          <path
            d={`M ${width - 23} ${height / 2} L ${width - 20.5} ${height / 2 + 2.5} L ${width - 16.5} ${height / 2 - 2.5}`}
            fill="none"
            stroke={stroke}
            strokeWidth={1.4}
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </g>
      );
    }

    case 'process':
    default: {
      const vx = 12;
      const vy = 14;
      const vw = 44;
      const vh = height - 28;
      return (
        <g>
          <rect x={vx} y={vy} width={vw} height={vh} rx={5} fill={fill} stroke={stroke} strokeWidth={1.75} />
          <rect x={vx + 6} y={vy + 6} width={vw - 12} height={vh - 12} rx={2} fill="none" stroke={stroke} strokeWidth={1} opacity={0.45} />
          <circle cx={vx + vw / 2} cy={vy + vh / 2} r={5} fill="none" stroke={stroke} strokeWidth={1.4} />
        </g>
      );
    }
  }
}

export function PIDEquipment({
  id,
  label,
  role,
  x,
  y,
  selected = false,
  editMode = false,
  levelPercent = 62,
  inCount,
  outCount,
  onMouseDown,
  onDoubleClick,
  onPortClick,
}: PIDEquipmentProps) {
  const spec = inferEquipmentSpec(label, role);
  const { kind, tag, width, height } = spec;
  const palette = getRolePalette(role);
  const frameStroke = selected ? 'var(--accent)' : palette.stroke;

  const isTerminal = kind === 'source' || kind === 'sink';
  const textX = kind === 'source' ? 24 : kind === 'sink' ? 26 : 64;
  const lines = splitLabel(label, isTerminal ? 15 : 13);
  const textCenterY = height / 2;

  const targetPorts = Math.max(1, inCount);
  const sourcePorts = Math.max(1, outCount);

  return (
    <g
      transform={`translate(${x}, ${y})`}
      data-equipment-id={id}
      onMouseDown={onMouseDown}
      onDoubleClick={onDoubleClick}
      style={{ cursor: onMouseDown ? 'grab' : 'pointer', userSelect: 'none' }}
    >
      <title>{`${label} (${tag})`}</title>

      {/* Outer selection halo */}
      {selected && (
        <rect
          x={-4}
          y={-4}
          width={width + 8}
          height={height + 8}
          rx={12}
          fill="none"
          stroke="var(--accent)"
          strokeWidth={1.5}
          strokeDasharray="4 2"
          opacity={0.85}
        />
      )}

      {/* Backing card for process units (source/sink use their own terminal silhouette) */}
      {!isTerminal && (
        <rect
          x={0}
          y={0}
          width={width}
          height={height}
          rx={kind === 'column' ? 12 : 8}
          fill="var(--surface)"
          stroke={frameStroke}
          strokeWidth={selected ? 2 : 1.25}
        />
      )}

      {/* Equipment schematic */}
      <EquipmentGraphic
        id={id}
        kind={kind}
        width={width}
        height={height}
        stroke={frameStroke}
        fill={palette.fill}
        levelPercent={levelPercent}
      />

      {/* Tag & label typography */}
      <text
        x={textX}
        y={textCenterY - (lines.length === 2 ? 12 : 6)}
        fontSize={8}
        fontWeight={700}
        letterSpacing="0.06em"
        fill={selected ? 'var(--accent)' : 'var(--tx-3)'}
      >
        {tag}
      </text>

      {lines.map((line, idx) => (
        <text
          key={idx}
          x={textX}
          y={textCenterY + (lines.length === 2 ? 2 + idx * 13 : 9)}
          fontSize={11}
          fontWeight={600}
          fill="var(--tx-1)"
        >
          {line}
        </text>
      ))}

      {/* Interactive port handles — shown only in editMode */}
      {editMode && (
        <g>
          {Array.from({ length: targetPorts }, (_, i) => {
            const py = portY(i, targetPorts, height);
            const portId = `t-${i}`;
            return (
              <g
                key={portId}
                transform={`translate(0, ${py})`}
                onMouseDown={(e) => e.stopPropagation()}
                onClick={(e) => {
                  e.stopPropagation();
                  onPortClick?.('target', portId);
                }}
                style={{ cursor: 'crosshair' }}
              >
                <circle r={8} fill="transparent" />
                <circle
                  r={4.5}
                  fill="var(--surface)"
                  stroke={frameStroke}
                  strokeWidth={1.75}
                />
              </g>
            );
          })}

          {Array.from({ length: sourcePorts }, (_, i) => {
            const py = portY(i, sourcePorts, height);
            const portId = `s-${i}`;
            return (
              <g
                key={portId}
                transform={`translate(${width}, ${py})`}
                onMouseDown={(e) => e.stopPropagation()}
                onClick={(e) => {
                  e.stopPropagation();
                  onPortClick?.('source', portId);
                }}
                style={{ cursor: 'crosshair' }}
              >
                <circle r={8} fill="transparent" />
                <circle
                  r={4.5}
                  fill="var(--accent)"
                  stroke="var(--surface)"
                  strokeWidth={1.5}
                />
              </g>
            );
          })}
        </g>
      )}
    </g>
  );
}
