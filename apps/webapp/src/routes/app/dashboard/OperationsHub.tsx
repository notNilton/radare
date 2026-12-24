import { useMemo, useState } from 'react';
import { keepPreviousData, useQuery } from '@tanstack/react-query';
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

const AREA_TAGS: Record<string, Set<string>> = {
  ferm: new Set(['FT-101', 'FT-102', 'FT-201', 'FT-202', 'FT-203', 'FT-204', 'FT-205']),
  dest: new Set(['FT-301', 'FT-302', 'FT-303', 'FT-304', 'FT-305', 'FT-402', 'FT-403']),
  util: new Set(['FT-401', 'FT-402', 'FT-403', 'FT-102']),
};

const DRIFT_SERIES: Record<string, { tolerance: number; history: number[] }> = {
  'FT-301': { tolerance: 0.5, history: [0.2, 0.8, 1.4, 2.1, 2.9, 3.6, 4.2] },
  'FT-101': { tolerance: 0.5, history: [0.05, 0.08, 0.12, 0.16, 0.21, 0.27, 0.32] },
  'FT-401': { tolerance: 0.25, history: [0.02, 0.01, 0.03, 0.02, 0.01, 0.02, 0.02] },
};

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

  const scopedIndices = useMemo(() => {
    const areaSet = activeAreaId ? AREA_TAGS[activeAreaId] : null;
    if (!areaSet) return streamNames.map((_, idx) => idx);
    const filtered = streamNames
      .map((tag, idx) => (areaSet.has(tag) ? idx : -1))
      .filter((idx) => idx >= 0);
    return filtered.length > 0 ? filtered : streamNames.map((_, idx) => idx);
  }, [activeAreaId, streamNames]);

  const {
    data: hubData,
    isFetching: loadingHub,
    error: hubError,
  } = useQuery({
    queryKey: ['operations-hub', activeAreaId ?? 'global', streamNames, measured, reconciled],
    enabled: streamNames.length > 0,
    staleTime: 30_000,
    placeholderData: keepPreviousData,
    queryFn: async () => {
      const scopedNames = scopedIndices.map((idx) => streamNames[idx]);
      const scopedMeasured = scopedIndices.map((idx) => measured[idx]);
      const scopedReconciled = scopedIndices.map((idx) => reconciled[idx]);

      const streamCosts = scopedNames.map((tag) => {
        const cfg = DEFAULT_PRICES[tag] ?? { price: 80, role: 'intermediate' as const };
        return {
          tag,
          unitPrice: cfg.price,
          isProduct: cfg.role === 'product',
          isFeed: cfg.role === 'feed',
          isUtility: Boolean(cfg.isSteam),
        };
      });

      const outlierIdx = scopedNames.indexOf('FT-301');

      const streamMap: Record<string, number> = {};
      streamNames.forEach((tag, i) => {
        streamMap[tag] = reconciled[i] ?? measured[i] ?? 0;
      });

      const areaTags = activeAreaId ? AREA_TAGS[activeAreaId] : null;
      const driftTags = Object.keys(DRIFT_SERIES).filter((t) => !areaTags || areaTags.has(t));
      const selectedDriftTags = driftTags.length > 0 ? driftTags : Object.keys(DRIFT_SERIES);

      const [financial, efficiency, driftRes] = await Promise.all([
        apiClient.post<FinancialImpactSummary>('/financial/impact', {
          streams: streamCosts,
          measured: scopedMeasured,
          reconciled: scopedReconciled,
          outlierIdx,
          hoursPerMonth: 720,
        }),
        apiClient.post<EfficiencyKPIs>('/efficiency/kpis', {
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
        }),
        apiClient.post<{ forecasts: DriftForecast[] }>('/drift/analyze', {
          tags: selectedDriftTags,
          history: selectedDriftTags.map((t) => DRIFT_SERIES[t].history),
          tolerances: selectedDriftTags.map((t) => DRIFT_SERIES[t].tolerance),
          interval_hours: 24,
        }),
      ]);

      return {
        financial,
        efficiency,
        driftForecasts: driftRes.forecasts ?? [],
      };
    },
  });

  const financial = hubData?.financial ?? null;
  const efficiency = hubData?.efficiency ?? null;
  const driftForecasts = hubData?.driftForecasts ?? [];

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

        {hubError && (
          <div
            className="px-4 py-2 rounded text-xs font-medium"
            style={{ background: 'var(--red-bg)', border: '1px solid var(--red-bd)', color: 'var(--red)' }}
          >
            Erro ao carregar indicadores operacionais: {hubError instanceof Error ? hubError.message : 'Falha na API'}
          </div>
        )}

        {calibratedMsg && (
          <div
            className="px-4 py-2 rounded text-xs font-medium"
            style={{ background: 'var(--accent-bg)', border: '1px solid var(--accent-bd)', color: 'var(--accent)' }}
          >
            {calibratedMsg}
          </div>
        )}

        <FinancialKPIBar report={financial} loading={loadingHub} />

        <div className="grid gap-5 lg:grid-cols-2">
          <EfficiencyKPIPanel kpis={efficiency} loading={loadingHub} />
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
