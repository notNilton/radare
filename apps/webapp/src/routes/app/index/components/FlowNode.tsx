import { useCallback } from 'react';
import { Handle, Position, useStore, type NodeProps, type Node } from '@xyflow/react';
import type { FlowNodeData } from '../types';

function calcHandleTop(i: number, total: number): string {
  return `${((i + 1) / (total + 1)) * 100}%`;
}

type EquipmentKind = 'column' | 'tank' | 'reactor' | 'separator' | 'boiler' | 'source' | 'sink' | 'process';

function inferEquipment(label: string, role: string): { kind: EquipmentKind; tag: string } {
  const l = label.toLowerCase();
  if (role === 'entrada') return { kind: 'source', tag: 'ENTRADA' };
  if (role === 'saída') return { kind: 'sink', tag: 'SAÍDA' };
  if (l.includes('coluna') || l.includes('destil') || l.includes('retif') || /\bc-\d+/i.test(label)) {
    return { kind: 'column', tag: 'COLUNA' };
  }
  if (l.includes('caldeira') || l.includes('vapor') || l.includes('trocador') || /\bk-\d+|\be-\d+/i.test(label)) {
    return { kind: 'boiler', tag: 'UTILIDADE / VAPOR' };
  }
  if (l.includes('centríf') || l.includes('centrif') || l.includes('separ') || l.includes('bomba') || /\bcf-\d+|\bp-\d+/i.test(label)) {
    return { kind: 'separator', tag: 'SEPARAÇÃO' };
  }
  if (l.includes('dorna') || l.includes('ferment') || l.includes('reator') || /\bf-\d+/i.test(label)) {
    return { kind: 'reactor', tag: 'REATOR / DORNA' };
  }
  if (l.includes('tanque') || l.includes('vaso') || l.includes('mosto') || /\bt-\d+|\bv-\d+/i.test(label)) {
    return { kind: 'tank', tag: 'TANQUE / VASO' };
  }
  return { kind: 'process', tag: role.toUpperCase() };
}

function EquipmentSymbol({ kind }: { kind: EquipmentKind }) {
  const stroke = 'currentColor';
  switch (kind) {
    case 'column':
      return (
        <svg width="20" height="28" viewBox="0 0 20 28" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <rect x="4" y="2" width="12" height="24" rx="6" stroke={stroke} strokeWidth="1.5" />
          <line x1="5" y1="9" x2="15" y2="9" stroke={stroke} strokeWidth="1.2" strokeDasharray="2 1.5" />
          <line x1="5" y1="14" x2="15" y2="14" stroke={stroke} strokeWidth="1.2" strokeDasharray="2 1.5" />
          <line x1="5" y1="19" x2="15" y2="19" stroke={stroke} strokeWidth="1.2" strokeDasharray="2 1.5" />
        </svg>
      );
    case 'reactor':
    case 'tank':
      return (
        <svg width="22" height="24" viewBox="0 0 22 24" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <path d="M4 7C4 4.5 18 4.5 18 7V17C18 19.5 4 19.5 4 17V7Z" stroke={stroke} strokeWidth="1.5" />
          <ellipse cx="11" cy="7" rx="7" ry="2.2" stroke={stroke} strokeWidth="1.2" />
          {kind === 'reactor' && <line x1="11" y1="2" x2="11" y2="15" stroke={stroke} strokeWidth="1.2" />}
        </svg>
      );
    case 'separator':
      return (
        <svg width="22" height="22" viewBox="0 0 22 22" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <circle cx="11" cy="11" r="8" stroke={stroke} strokeWidth="1.5" />
          <path d="M6 11H16M11 6V16" stroke={stroke} strokeWidth="1.2" />
          <circle cx="11" cy="11" r="2.2" fill={stroke} />
        </svg>
      );
    case 'boiler':
      return (
        <svg width="22" height="22" viewBox="0 0 22 22" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <rect x="3" y="4" width="16" height="14" rx="3" stroke={stroke} strokeWidth="1.5" />
          <path d="M6 13C7.5 10 9 10 10.5 13C12 16 13.5 16 15 13" stroke={stroke} strokeWidth="1.4" strokeLinecap="round" />
        </svg>
      );
    case 'source':
      return (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <path d="M3 4H11L15 9L11 14H3V4Z" stroke={stroke} strokeWidth="1.5" strokeLinejoin="round" />
        </svg>
      );
    case 'sink':
      return (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" style={{ flexShrink: 0, opacity: 0.85 }}>
          <circle cx="9" cy="9" r="6" stroke={stroke} strokeWidth="1.5" />
          <path d="M7 9L9 11L12 7" stroke={stroke} strokeWidth="1.4" strokeLinecap="round" strokeLinejoin="round" />
        </svg>
      );
    default:
      return (
        <svg width="18" height="18" viewBox="0 0 18 18" fill="none" style={{ flexShrink: 0, opacity: 0.8 }}>
          <rect x="3" y="3" width="12" height="12" rx="2" stroke={stroke} strokeWidth="1.5" />
        </svg>
      );
  }
}

export function FlowNode({ id, data }: NodeProps<Node<FlowNodeData>>) {
  const inEdges = useStore(useCallback((s) => s.edges.filter((e) => e.target === id), [id]));
  const outEdges = useStore(useCallback((s) => s.edges.filter((e) => e.source === id), [id]));

  const inCount = inEdges.length;
  const outCount = outEdges.length;

  const role =
    inCount === 0 && outCount === 0 ? 'isolado'
    : inCount === 0                 ? 'entrada'
    : outCount === 0                ? 'saída'
    :                                 'processo';

  const color = {
    isolado:  { bg: 'var(--node-prc)', border: 'var(--node-prc-b)' },
    entrada:  { bg: 'var(--node-src)', border: 'var(--node-src-b)' },
    saída:    { bg: 'var(--node-snk)', border: 'var(--node-snk-b)' },
    processo: { bg: 'var(--node-mrg)', border: 'var(--node-mrg-b)' },
  }[role];

  const { kind, tag } = inferEquipment(data.label, role);

  const borderRadius =
    kind === 'column' ? '14px'
    : kind === 'source' ? '4px 16px 16px 4px'
    : kind === 'sink' ? '16px 4px 4px 16px'
    : kind === 'tank' || kind === 'reactor' ? '10px'
    : '6px';

  const minWidth = kind === 'column' ? 148 : 142;
  const padding = kind === 'column' ? '14px 14px' : '10px 14px';

  const dotStyle: React.CSSProperties = {
    width: 8, height: 8,
    border: '1px solid var(--border-md)',
    borderRadius: '50%',
  };

  const inSlots = Math.max(1, inCount);
  const outSlots = Math.max(1, outCount);

  return (
    <div
      style={{
        background: color.bg,
        border: `1.5px solid ${color.border}`,
        borderRadius,
        minWidth,
        padding,
        position: 'relative',
        display: 'flex',
        alignItems: 'center',
        gap: 10,
        textAlign: 'left',
        boxShadow: '0 2px 8px rgba(0,0,0,0.06)',
      }}
    >
      {Array.from({ length: inSlots }, (_, i) => {
        const edgeForSlot = inEdges[i];
        return (
          <Handle
            key={`t-${i}`}
            id={edgeForSlot?.targetHandle ?? `t-${i}`}
            type="target"
            position={Position.Left}
            style={{
              ...dotStyle,
              top: calcHandleTop(i, inSlots),
              background: inCount > 0 ? 'var(--tx-3)' : 'transparent',
              borderStyle: inCount === 0 ? 'dashed' : 'solid',
            }}
          />
        );
      })}

      <div style={{ color: color.border, display: 'flex', alignItems: 'center' }}>
        <EquipmentSymbol kind={kind} />
      </div>

      <div style={{ flex: 1, minWidth: 0 }}>
        <div style={{ fontSize: 8.5, color: 'var(--tx-3)', textTransform: 'uppercase', letterSpacing: '0.1em', fontWeight: 600 }}>
          {tag}
        </div>
        <div style={{ fontSize: 11.5, fontWeight: 600, marginTop: 2, color: 'var(--tx-1)', whiteSpace: 'nowrap' }}>
          {data.label}
        </div>
      </div>

      {Array.from({ length: outSlots }, (_, i) => {
        const edgeForSlot = outEdges[i];
        return (
          <Handle
            key={`s-${i}`}
            id={edgeForSlot?.sourceHandle ?? `s-${i}`}
            type="source"
            position={Position.Right}
            style={{
              ...dotStyle,
              top: calcHandleTop(i, outSlots),
              background: outCount > 0 ? 'var(--accent)' : 'transparent',
              borderStyle: outCount === 0 ? 'dashed' : 'solid',
              borderColor: outCount === 0 ? 'var(--accent)' : 'var(--border-md)',
            }}
          />
        );
      })}
    </div>
  );
}

export const nodeTypes = { node: FlowNode };
