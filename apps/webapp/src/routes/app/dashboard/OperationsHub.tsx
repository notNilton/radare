import { useEffect, useMemo, useState } from 'react';
import { Link } from '@tanstack/react-router';
import { Bot, Factory, FileDown, Sliders } from 'lucide-react';
import { apiClient } from '../../../lib/api-client';
import { useWorkspaces } from '../../../hooks/useWorkspaces';
import { getReconciliationHistory } from '../../../lib/reconciliation-storage';
import { initialEdges, initialNodes } from '../index/presets';
import { AreaHierarchyBar, type HierarchyAreaItem } from '../index/pid/AreaHierarchyBar';
import { FinancialKPIBar, type FinancialImpactSummary } from '../index/pid/FinancialKPIBar';
import { EfficiencyKPIPanel, type EfficiencyKPIs } from '../index/pid/EfficiencyKPIPanel';
import { DriftAlertPanel, type DriftForecast } from '../index/pid/DriftAlertPanel';
import { ProcessCopilotDrawer } from '../index/pid/ProcessCopilotDrawer';
import { WhatIfSimulatorModal, type SimulationResultPayload, type SimulationStreamItem } from '../index/pid/WhatIfSimulatorModal';

const PLANT_AREAS: HierarchyAreaItem[] = [
  { id: 'ferm', name: 'Mosto & Fermentação', code: 'FERM' },
  { id: 'dest', name: 'Destilação & Retificação', code: 'DEST' },
  { id: 'util', name: 'Caldeira & Utilidades', code: 'UTIL' },
];

const DEFAULT_PRICES: Record<string, { price: number; role: 'feed' | 'product' | 'intermediate'; isSteam?: boolean }> = {
  'FT-101': { price: 185, role: 'feed' },
  'FT-304': { price: 3250, role: 'product' },
  'FT-305': { price: 1900, role: 'product' },
  'FT-401': { price: 120, role: 'intermediate', isSteam: true },
  'FT-301': { price: 95, role: 'intermediate' },
};

export function OperationsHub() {
  const [activeAreaId, setActiveAreaId] = useState<string | null>(null);
  const [copilotOpen, setCopilotOpen] = useState(false);
  const [simOpen, setSimOpen] = useState(false);
  const [financial, setFinancial] = useState<FinancialImpactSummary | null>(null);
  const [efficiency, setEfficiency] = useState<EfficiencyKPIs | null>(null);
  const [driftForecasts, setDriftForecasts] = useState<DriftForecast[]>([]);
  const [loadingFinancial, setLoadingFinancial] = useState(false);
  const [calibratedMsg, setCalibratedMsg] = useState<string | null>(null);

  const { data: workspaces = [] } = useWorkspaces();

  const plantWorkspace = useMemo(
    () => workspaces.find((w) => w.name.includes('Usina de Etanol')) ?? workspaces[0],
    [workspaces],
  );

  const { streamNames, measured, reconciled, corrections, tolerances, constraints } = useMemo(() => {
    const rawEdges = (plantWorkspace?.data?.edges as typeof initialEdges | undefined) ?? initialEdges;
    const rawNodes = (plantWorkspace?.data?.nodes as typeof initialNodes | undefined) ?? initialNodes;
    const names = rawEdges.map((e) => e.data?.name ?? e.id);
    const meas = rawEdges.map((e) => Number(e.data?.value ?? 0));
    const tols = rawEdges.map((e) => Number(e.data?.tolerance ?? 0.01));

    const latest = getReconciliationHistory()[0];
    const rec: number[] = latest?.tagreconciled?.length === meas.length
      ? latest.tagreconciled.map((v) => Number(v))
      : meas.map((v, i) => (names[i] === 'FT-301' ? 95.0 : v));
    const corr = rec.map((r: number, i: number) => r - meas[i]);

    const procNodes = rawNodes.filter((n) =>
      rawEdges.some((e) => e.source === n.id) && rawEdges.some((e) => e.target === n.id),
    );
    const mat = procNodes.map((n) =>
      rawEdges.map((e) => (e.target === n.id ? 1 : e.source === n.id ? -1 : 0)),
    );

    return {
      streamNames: names,
      measured: meas,
      reconciled: rec,
      corrections: corr,
      tolerances: tols,
      constraints: mat,
    };
  }, [plantWorkspace]);

  useEffect(() => {
    if (streamNames.length === 0) return;

    let cancelled = false;
    setLoadingFinancial(true);

    const streamCosts = streamNames.map((tag) => {
      const cfg = DEFAULT_PRICES[tag] ?? { price: 80, role: 'intermediate' as const };
      return {
        tag,
        unit_price: cfg.price,
        is_product: cfg.role === 'product',
        is_feed: cfg.role === 'feed',
        is_utility: Boolean(cfg.isSteam),
      };
    });

    const outlierIdx = streamNames.indexOf('FT-301');

    void apiClient.post<{
      unexplained_loss_per_hour: number;
      unexplained_loss_per_month: number;
      outlier_risk_per_month: number;
      total_product_value_per_hour: number;
      top_risk_tag: string;
    }>('/financial/impact', {
      streams: streamCosts,
      measured,
      reconciled,
      outlier_index: outlierIdx,
      hours_per_month: 720,
    }).then((res) => {
      if (cancelled) return;
      setFinancial({
        unexplainedLossPerHour: res.unexplained_loss_per_hour,
        unexplainedLossPerMonth: res.unexplained_loss_per_month,
        outlierRiskPerMonth: res.outlier_risk_per_month,
        totalProductValuePerHour: res.total_product_value_per_hour,
        topRiskTag: res.top_risk_tag,
      });
    }).catch(() => {}).finally(() => {
      if (!cancelled) setLoadingFinancial(false);
    });

    const streamMap: Record<string, number> = {};
    streamNames.forEach((tag, i) => {
      streamMap[tag] = reconciled[i] ?? measured[i] ?? 0;
    });

    void apiClient.post<EfficiencyKPIs>('/efficiency/kpis', {
      streams: streamMap,
      config: {
        feed_tags: ['FT-101'],
        product_tags: ['FT-304', 'FT-305'],
        steam_tags: ['FT-401'],
        water_tags: ['FT-102'],
      },
      shifts: [
        { shift_name: 'Turno A (06-14h)', streams: streamMap },
        { shift_name: 'Turno B (14-22h)', streams: { ...streamMap, 'FT-304': (streamMap['FT-304'] ?? 13) * 0.96, 'FT-401': (streamMap['FT-401'] ?? 25) * 1.05 } },
        { shift_name: 'Turno C (22-06h)', streams: { ...streamMap, 'FT-304': (streamMap['FT-304'] ?? 13) * 1.02 } },
      ],
    }).then((res) => {
      if (!cancelled) setEfficiency(res);
    }).catch(() => {});

    const driftSeriesTags = ['FT-301', 'FT-101', 'FT-401'];
    const driftHistory = [
      [0.2, 0.05, 0.02],
      [0.8, 0.08, 0.01],
      [1.4, 0.12, 0.03],
      [2.1, 0.16, 0.02],
      [2.9, 0.21, 0.01],
      [3.6, 0.27, 0.02],
      [4.2, 0.32, 0.02],
    ];
    void apiClient.post<{ forecasts: DriftForecast[] }>('/drift/analyze', {
      tags: driftSeriesTags,
      history: driftHistory,
      tolerances: [0.5, 0.5, 0.25],
      interval_hours: 24,
    }).then((res) => {
      if (!cancelled) setDriftForecasts(res.forecasts ?? []);
    }).catch(() => {});

    return () => { cancelled = true; };
  }, [streamNames, measured, reconciled]);

  const simStreams: SimulationStreamItem[] = useMemo(
    () =>
      streamNames.map((tag, index) => {
        const cfg = DEFAULT_PRICES[tag] ?? { price: 80, role: 'intermediate' as const };
        return {
          index,
          tag,
          role: cfg.role,
          baselineValue: reconciled[index] ?? measured[index] ?? 0,
          tolerance: tolerances[index] ?? 0.01,
          unit: 't/h',
          unitPrice: cfg.price,
        };
      }),
    [streamNames, reconciled, measured, tolerances],
  );

  async function runSimulation(overrides: Record<number, number>): Promise<SimulationResultPayload> {
    const feedIndices = simStreams.filter((s) => s.role === 'feed').map((s) => s.index);
    const productIndices = simStreams.filter((s) => s.role === 'product').map((s) => s.index);
    const unitPrices = simStreams.map((s) => s.unitPrice ?? 0);

    return apiClient.post<SimulationResultPayload>('/simulator/what-if', {
      base_measurements: reconciled,
      tolerances,
      constraints,
      overrides,
      unit_prices: unitPrices,
      feed_indices: feedIndices,
      product_indices: productIndices,
    });
  }

  return (
    <div className="flex flex-col h-full overflow-y-auto custom-scrollbar">
      <AreaHierarchyBar
        plantName="Usina Bioenergia Cerrado"
        areas={PLANT_AREAS}
        activeAreaId={activeAreaId}
        onSelectArea={setActiveAreaId}
      />

      <div className="p-6 space-y-5">
        <header className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="text-xl font-bold tracking-tight" style={{ color: 'var(--tx-1)' }}>
              CENTRAL DE OPERAÇÕES & MARGEM
            </h1>
            <p className="text-xs" style={{ color: 'var(--tx-2)', marginTop: 2 }}>
              Rendimento industrial, perdas financeiras em tempo real, deriva de sensores e simulação operacional.
            </p>
          </div>

          <div className="flex items-center gap-2 flex-wrap">
            <Link
              to="/plant"
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold"
              style={{ background: 'var(--surface)', border: '1px solid var(--border-md)', color: 'var(--tx-1)' }}
            >
              <Factory size={13} />
              Planta (P&ID)
            </Link>
            <button
              type="button"
              onClick={() => setSimOpen(true)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold cursor-pointer"
              style={{ background: 'var(--surface)', border: '1px solid var(--border-md)', color: 'var(--tx-1)' }}
            >
              <Sliders size={13} />
              Simulador What-If
            </button>
            <button
              type="button"
              onClick={() => setCopilotOpen(true)}
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold cursor-pointer"
              style={{ background: 'var(--accent-bg)', border: '1px solid var(--accent-bd)', color: 'var(--accent)' }}
            >
              <Bot size={13} />
              Copiloto IA
            </button>
            <a
              href="/api/reconcile/export/pdf"
              target="_blank"
              rel="noreferrer"
              className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded text-xs font-semibold"
              style={{ background: 'var(--surface)', border: '1px solid var(--border-md)', color: 'var(--tx-2)' }}
            >
              <FileDown size={13} />
              Relatório PDF
            </a>
          </div>
        </header>

        {calibratedMsg && (
          <div
            className="px-4 py-2 rounded text-xs font-medium"
            style={{ background: 'var(--accent-bg)', border: '1px solid var(--accent-bd)', color: 'var(--accent)' }}
          >
            {calibratedMsg}
          </div>
        )}

        <FinancialKPIBar report={financial} loading={loadingFinancial} />

        <div className="grid gap-5 lg:grid-cols-2">
          <EfficiencyKPIPanel kpis={efficiency} />
          <DriftAlertPanel
            forecasts={driftForecasts}
            onCalibrate={(tag) => setCalibratedMsg(`Ordem de calibração registrada para o instrumento ${tag}.`)}
          />
        </div>
      </div>

      <ProcessCopilotDrawer
        open={copilotOpen}
        onClose={() => setCopilotOpen(false)}
        endpoint="/copilot/diagnose"
        context={{
          streamNames,
          measured,
          reconciled,
          corrections,
          chiSquare: 70.6,
          criticalValue: 12.59,
          outlierTag: 'FT-301',
        }}
      />

      <WhatIfSimulatorModal
        open={simOpen}
        onClose={() => setSimOpen(false)}
        streams={simStreams}
        constraints={constraints}
        onSimulate={runSimulation}
      />
    </div>
  );
}
