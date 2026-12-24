import { useEffect, useMemo, useState } from 'react';
import type { Edge } from '@xyflow/react';
import { getReconciliationHistory } from '../../../../lib/reconciliation-storage';
import type { ReconciliationEntry, ReconcileResult } from '../../../../types';
import type { FlowEdgeData } from '../types';

type SidebarTab = 'correntes' | 'diagnostico';
type StreamFilter = 'all' | 'outliers' | 'delta1';

export function WorkspaceSidebar({
  edges,
  matrix,
  selectedEdgeId,
  status,
  summaryVisible,
  reconcileResult,
  onSelectEdge,
}: {
  edges: Edge<FlowEdgeData>[];
  matrix: number[][];
  selectedEdgeId: string | null;
  status: string | null;
  summaryVisible: boolean;
  reconcileResult: ReconcileResult | null;
  onSelectEdge?: (edgeId: string) => void;
}) {
  const [activeTab, setActiveTab] = useState<SidebarTab>('correntes');
  const [searchQuery, setSearchQuery] = useState('');
  const [filterMode, setFilterMode] = useState<StreamFilter>('all');
  const [matrixCopied, setMatrixCopied] = useState(false);
  const [history, setHistory] = useState<ReconciliationEntry[]>(() => getReconciliationHistory());

  const sec: React.CSSProperties = { padding: '12px 14px', borderBottom: '1px solid var(--border)' };
  const lbl: React.CSSProperties = { fontSize: 9, textTransform: 'uppercase', letterSpacing: '0.14em', color: 'var(--tx-3)', marginBottom: 8 };
  const matrixText = matrix.map((row) => row.join('\t')).join('\n');
  const pValue = reconcileResult?.confidence_score;
  const isSuspect = reconcileResult?.statistical_validity === false;
  const outlierName = reconcileResult?.outlier_tag || (
    reconcileResult?.outlier_index !== undefined && reconcileResult.outlier_index >= 0
      ? edges[reconcileResult.outlier_index]?.data?.name
      : undefined
  );
  const selectedEdge = selectedEdgeId ? edges.find((edge) => edge.id === selectedEdgeId) : undefined;
  const selectedEdgeIndex = selectedEdge ? edges.findIndex((edge) => edge.id === selectedEdge.id) : -1;

  const trendPoints = useMemo(() => {
    if (!selectedEdge) return [];

    return history.slice(0, 20).map((entry) => {
      const byName = entry.tagname.findIndex((name) => name === selectedEdge.data?.name);
      const index = byName >= 0 ? byName : selectedEdgeIndex;
      if (index < 0) return null;

      const reconciled = Number(entry.tagreconciled[index]);
      const correction = Number(entry.tagcorrection[index] ?? 0);
      const measured = entry.tagmeasured?.[index] !== undefined
        ? Number(entry.tagmeasured[index])
        : reconciled - correction;

      if (!Number.isFinite(measured) || !Number.isFinite(reconciled)) return null;
      return { measured, reconciled };
    }).filter((point): point is { measured: number; reconciled: number } => Boolean(point)).reverse();
  }, [history, selectedEdge, selectedEdgeIndex]);

  const visibleEdges = useMemo(() => {
    const query = searchQuery.trim().toLowerCase();
    const hasResults = Boolean(reconcileResult) || edges.some(
      (edge) => edge.data?.isOutlier || (edge.data?.correctionPercent !== undefined && Number.isFinite(edge.data.correctionPercent)),
    );

    const filtered = edges.filter((edge) => {
      if (query) {
        const name = (edge.data?.name ?? '').toLowerCase();
        if (!name.includes(query)) return false;
      }

      if (filterMode === 'outliers') {
        return Boolean(edge.data?.isOutlier);
      }

      if (filterMode === 'delta1') {
        const corr = edge.data?.correctionPercent;
        return corr !== undefined && Number.isFinite(corr) && Math.abs(corr) > 1;
      }

      return true;
    });

    if (!hasResults) return filtered;

    return [...filtered].sort((a, b) => {
      const outlierDiff = Number(Boolean(b.data?.isOutlier)) - Number(Boolean(a.data?.isOutlier));
      if (outlierDiff !== 0) return outlierDiff;

      const aCorr = a.data?.correctionPercent !== undefined && Number.isFinite(a.data.correctionPercent)
        ? Math.abs(a.data.correctionPercent)
        : -1;
      const bCorr = b.data?.correctionPercent !== undefined && Number.isFinite(b.data.correctionPercent)
        ? Math.abs(b.data.correctionPercent)
        : -1;
      return bCorr - aCorr;
    });
  }, [edges, filterMode, reconcileResult, searchQuery]);

  useEffect(() => {
    const refreshHistory = () => setHistory(getReconciliationHistory());
    window.addEventListener('localStorageUpdated', refreshHistory);
    window.addEventListener('storage', refreshHistory);
    return () => {
      window.removeEventListener('localStorageUpdated', refreshHistory);
      window.removeEventListener('storage', refreshHistory);
    };
  }, []);

  async function copyMatrix() {
    if (!matrixText) return;

    try {
      await navigator.clipboard.writeText(matrixText);
    } catch {
      const textarea = document.createElement('textarea');
      textarea.value = matrixText;
      textarea.style.position = 'fixed';
      textarea.style.opacity = '0';
      document.body.appendChild(textarea);
      textarea.select();
      document.execCommand('copy');
      document.body.removeChild(textarea);
    }

    setMatrixCopied(true);
    window.setTimeout(() => setMatrixCopied(false), 1400);
  }

  return (
    <aside
      className="flex w-72 shrink-0 flex-col overflow-hidden"
      style={{ borderLeft: '1px solid var(--border)', background: 'var(--surface)' }}
    >
      {pValue !== undefined && (
        <div
          className="shrink-0"
          style={{
            ...sec,
            background: isSuspect ? 'var(--danger-bg)' : 'var(--accent-bg)',
            borderBottom: `1px solid ${isSuspect ? 'var(--danger)' : 'var(--accent-bd)'}`,
          }}
        >
          <p style={lbl}>P-valor do teste global</p>
          <p style={{ fontSize: 18, fontWeight: 800, color: isSuspect ? 'var(--danger)' : 'var(--accent)', margin: 0 }}>
            {(pValue * 100).toFixed(1)}%
          </p>
          <p style={{ fontSize: 9, color: 'var(--tx-3)', marginTop: 4, textTransform: 'uppercase' }}>
            {isSuspect ? 'Suspeito a 95%' : 'Válido a 95%'}
          </p>
          {outlierName && (
            <p style={{ fontSize: 10, color: 'var(--tx-2)', margin: '6px 0 0' }}>
              Maior contribuição: <strong>{outlierName}</strong>
            </p>
          )}
          {reconcileResult?.chi_square !== undefined && reconcileResult?.critical_value !== undefined && (
            <p style={{ fontSize: 10, color: 'var(--tx-3)', margin: '4px 0 0' }}>
              h={reconcileResult.chi_square.toFixed(2)} / crítico={reconcileResult.critical_value.toFixed(2)}
            </p>
          )}
        </div>
      )}

      <div
        className="flex shrink-0"
        role="tablist"
        style={{ borderBottom: '1px solid var(--border)', background: 'var(--panel)' }}
      >
        {(
          [
            { id: 'correntes', label: `Correntes (${edges.length})` },
            { id: 'diagnostico', label: 'Diagnóstico' },
          ] as const
        ).map((tab) => {
          const isActive = activeTab === tab.id;
          return (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={isActive}
              onClick={() => setActiveTab(tab.id)}
              className="flex-1 cursor-pointer py-2 text-[10px] font-semibold uppercase tracking-wider transition-colors"
              style={{
                background: isActive ? 'var(--surface)' : 'transparent',
                color: isActive ? 'var(--accent)' : 'var(--tx-3)',
                borderBottom: isActive ? '2px solid var(--accent)' : '2px solid transparent',
              }}
            >
              {tab.label}
            </button>
          );
        })}
      </div>

      {activeTab === 'correntes' ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="shrink-0 space-y-2 px-3 py-2.5" style={{ borderBottom: '1px solid var(--border)' }}>
            <input
              type="search"
              value={searchQuery}
              onChange={(event) => setSearchQuery(event.target.value)}
              placeholder="Filtrar tag..."
              aria-label="Filtrar tag"
              className="w-full rounded px-2 py-1 text-[11px] outline-none"
              style={{
                border: '1px solid var(--border-md)',
                background: 'var(--panel)',
                color: 'var(--tx-1)',
              }}
            />
            <div className="flex items-center gap-1">
              {(
                [
                  { id: 'all', label: 'Todas' },
                  { id: 'outliers', label: 'Outliers' },
                  { id: 'delta1', label: 'Δ > 1%' },
                ] as const
              ).map((pill) => {
                const isSelected = filterMode === pill.id;
                return (
                  <button
                    key={pill.id}
                    type="button"
                    onClick={() => setFilterMode(pill.id)}
                    className="cursor-pointer rounded px-2 py-0.5 text-[10px] font-medium transition-colors"
                    style={{
                      border: `1px solid ${isSelected ? 'var(--accent-bd)' : 'var(--border)'}`,
                      background: isSelected ? 'var(--accent-bg)' : 'var(--panel)',
                      color: isSelected ? 'var(--accent)' : 'var(--tx-3)',
                    }}
                  >
                    {pill.label}
                  </button>
                );
              })}
            </div>
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto" style={{ borderBottom: '1px solid var(--border)' }}>
            {visibleEdges.length > 0 ? (
              <table className="w-full border-collapse text-left">
                <thead className="sticky top-0 z-10" style={{ background: 'var(--panel)', borderBottom: '1px solid var(--border)' }}>
                  <tr>
                    <th className="px-2.5 py-1.5 text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--tx-3)' }}>
                      Tag
                    </th>
                    <th className="px-2 py-1.5 text-right text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--tx-3)' }}>
                      Medido
                    </th>
                    <th className="px-2.5 py-1.5 text-right text-[9px] font-semibold uppercase tracking-wider" style={{ color: 'var(--tx-3)' }}>
                      Δ%
                    </th>
                  </tr>
                </thead>
                <tbody>
                  {visibleEdges.map((edge) => {
                    const isSelected = edge.id === selectedEdgeId;
                    const isOutlier = Boolean(edge.data?.isOutlier);
                    const corr = edge.data?.correctionPercent;
                    const hasCorr = corr !== undefined && Number.isFinite(corr);
                    const deltaColor = isOutlier || (hasCorr && Math.abs(corr) > 5)
                      ? 'var(--danger)'
                      : hasCorr && Math.abs(corr) > 1
                        ? 'var(--accent)'
                        : 'var(--tx-2)';

                    return (
                      <tr
                        key={edge.id}
                        onClick={() => onSelectEdge?.(edge.id)}
                        className="h-[30px] cursor-pointer transition-colors"
                        style={{
                          background: isSelected
                            ? 'var(--accent-bg)'
                            : isOutlier
                              ? 'var(--danger-bg)'
                              : 'transparent',
                          borderBottom: '1px solid var(--border)',
                          boxShadow: isSelected ? 'inset 2px 0 0 var(--accent)' : undefined,
                        }}
                      >
                        <td
                          className="max-w-[116px] truncate px-2.5 text-[11px] font-medium"
                          title={edge.data?.name}
                          style={{ color: isOutlier ? 'var(--danger)' : 'var(--tx-1)' }}
                        >
                          {edge.data?.name ?? edge.id}
                        </td>
                        <td
                          className="px-2 text-right font-mono text-[10px] tabular-nums"
                          style={{ color: 'var(--tx-2)' }}
                        >
                          {Number(edge.data?.value ?? 0).toFixed(2)}
                        </td>
                        <td
                          className="px-2.5 text-right font-mono text-[10px] font-semibold tabular-nums"
                          style={{ color: hasCorr ? deltaColor : 'var(--tx-3)' }}
                        >
                          {hasCorr ? `${corr.toFixed(2)}%` : '--'}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            ) : (
              <p className="px-3 py-4 text-[11px]" style={{ color: 'var(--tx-3)' }}>
                Nenhuma corrente encontrada.
              </p>
            )}
          </div>

          <div className="shrink-0">
            <TrendPanel edgeName={selectedEdge?.data?.name} points={trendPoints} />
          </div>
        </div>
      ) : (
        <div className="min-h-0 flex-1 overflow-y-auto">
          {status && (
            <div style={sec}>
              <p style={lbl}>Estado</p>
              <p
                style={{
                  color: status === 'Processando...' ? 'var(--accent)' : 'var(--tx-2)',
                  fontSize: 11,
                  fontWeight: 700,
                  margin: 0,
                }}
              >
                {status}
              </p>
            </div>
          )}
          <div style={sec}>
            <button
              type="button"
              onClick={() => void copyMatrix()}
              disabled={!matrixText}
              style={{
                width: '100%',
                padding: '7px 10px',
                border: '1px solid var(--border-md)',
                borderRadius: 3,
                background: 'transparent',
                color: matrixText ? 'var(--tx-2)' : 'var(--tx-3)',
                cursor: matrixText ? 'pointer' : 'not-allowed',
                fontSize: 11,
                fontWeight: 600,
              }}
            >
              {matrixCopied ? 'Matriz copiada' : 'Copiar matriz de incidência'}
            </button>
          </div>
          {summaryVisible && <WorkspaceSummary />}
        </div>
      )}
    </aside>
  );
}

function TrendPanel({ edgeName, points }: {
  edgeName?: string;
  points: { measured: number; reconciled: number }[];
}) {
  const sec: React.CSSProperties = { padding: '12px 14px', borderBottom: '1px solid var(--border)' };
  const lbl: React.CSSProperties = { fontSize: 9, textTransform: 'uppercase', letterSpacing: '0.14em', color: 'var(--tx-3)', marginBottom: 8 };

  return (
    <div style={sec}>
      <p style={lbl}>Tendência</p>
      {edgeName ? (
        <>
          <p style={{ fontSize: 11, fontWeight: 700, color: 'var(--tx-1)', margin: '0 0 8px' }}>{edgeName}</p>
          {points.length >= 2 ? (
            <>
              <Sparkline points={points} />
              <div style={{ display: 'flex', gap: 10, marginTop: 6, fontSize: 9, color: 'var(--tx-3)' }}>
                <span>Medido</span>
                <span style={{ color: 'var(--accent)' }}>Reconciliado</span>
              </div>
            </>
          ) : (
            <p style={{ fontSize: 11, color: 'var(--tx-3)', margin: 0 }}>Execute mais reconciliações para desenhar o histórico.</p>
          )}
        </>
      ) : (
        <p style={{ fontSize: 11, color: 'var(--tx-3)', margin: 0 }}>Selecione uma corrente para ver medido vs reconciliado.</p>
      )}
    </div>
  );
}

function Sparkline({ points }: { points: { measured: number; reconciled: number }[] }) {
  const width = 210;
  const height = 70;
  const padding = 6;
  const values = points.flatMap((point) => [point.measured, point.reconciled]);
  const min = Math.min(...values);
  const max = Math.max(...values);
  const range = max - min || 1;

  function makePath(key: 'measured' | 'reconciled') {
    return points.map((point, index) => {
      const x = padding + (index / Math.max(points.length - 1, 1)) * (width - padding * 2);
      const y = height - padding - ((point[key] - min) / range) * (height - padding * 2);
      return `${index === 0 ? 'M' : 'L'} ${x.toFixed(2)} ${y.toFixed(2)}`;
    }).join(' ');
  }

  const latest = points[points.length - 1];

  return (
    <div style={{ border: '1px solid var(--border)', borderRadius: 4, padding: 6, background: 'var(--panel)' }}>
      <svg viewBox={`0 0 ${width} ${height}`} role="img" aria-label="Tendência medido vs reconciliado" style={{ display: 'block', width: '100%', height }}>
        <path d={makePath('measured')} fill="none" stroke="var(--tx-3)" strokeWidth="2" />
        <path d={makePath('reconciled')} fill="none" stroke="var(--accent)" strokeWidth="2.5" />
      </svg>
      <p style={{ color: 'var(--tx-3)', fontSize: 9, margin: '4px 0 0' }}>
        Atual: {latest.measured.toFixed(2)} -&gt; {latest.reconciled.toFixed(2)}
      </p>
    </div>
  );
}

function WorkspaceSummary() {
  const [latest, setLatest] = useState<{ tagreconciled?: string[]; tagcorrection?: string[] } | undefined>();

  useEffect(() => {
    const read = () => {
      try {
        const data = JSON.parse(localStorage.getItem('reconciliationData') || '[]');
        setLatest(data[0]);
      } catch {
        setLatest(undefined);
      }
    };
    read();
    window.addEventListener('localStorageUpdated', read);
    window.addEventListener('storage', read);
    return () => {
      window.removeEventListener('localStorageUpdated', read);
      window.removeEventListener('storage', read);
    };
  }, []);

  const sec: React.CSSProperties = { padding: '12px 14px' };
  const lbl: React.CSSProperties = { fontSize: 9, textTransform: 'uppercase', letterSpacing: '0.14em', color: 'var(--tx-3)', marginBottom: 8 };
  const card: React.CSSProperties = { padding: '7px 10px', border: '1px solid var(--border)', borderRadius: 4, marginBottom: 4, background: 'var(--panel)' };
  return (
    <div style={sec}>
      <p style={lbl}>Correções</p>
      {latest?.tagcorrection?.length
        ? latest.tagcorrection.map((v, i) => (
            <div key={`${v}-${i}`} style={card}>
              <p style={{ fontSize: 9, color: 'var(--tx-3)', textTransform: 'uppercase', letterSpacing: '0.1em', margin: 0 }}>Corrente {i + 1}</p>
              <p style={{ fontSize: 12, fontWeight: 600, color: 'var(--tx-1)', margin: '2px 0 0' }}>{v}</p>
              <p style={{ fontSize: 10, color: 'var(--tx-3)', margin: '1px 0 0' }}>Rec: {latest.tagreconciled?.[i] ?? '--'}</p>
            </div>
          ))
        : <p style={{ fontSize: 11, color: 'var(--tx-3)' }}>Execute a reconciliação.</p>}
    </div>
  );
}
