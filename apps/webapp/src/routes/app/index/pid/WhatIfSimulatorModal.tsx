import React, { useMemo, useState } from 'react';
import { Play, RotateCcw, Sliders, TrendingDown, TrendingUp, X } from 'lucide-react';

export interface SimulationStreamItem {
  index: number;
  tag: string;
  label?: string;
  role: 'feed' | 'product' | 'intermediate';
  baselineValue: number;
  tolerance: number;
  unit?: string;
  unitPrice?: number;
}

export interface SimulationResultPayload {
  baseline_values: number[];
  simulated_values: number[];
  delta_values: number[];
  product_yield_delta_pct: number;
  margin_delta_per_hour: number;
  margin_delta_per_day: number;
}

export interface WhatIfSimulatorModalProps {
  open: boolean;
  onClose: () => void;
  streams: SimulationStreamItem[];
  constraints?: number[][];
  endpointUrl?: string;
  onSimulate?: (overrides: Record<number, number>) => Promise<SimulationResultPayload>;
}

const PRESET_PCTS = [-5, 0, 10] as const;

const formatCurrencyBRL = (value: number): string =>
  new Intl.NumberFormat('pt-BR', {
    style: 'currency',
    currency: 'BRL',
    maximumFractionDigits: 2,
  }).format(value);

const formatNumber = (value: number, decimals = 2): string =>
  Number.isFinite(value) ? value.toFixed(decimals) : '0.00';

export const WhatIfSimulatorModal: React.FC<WhatIfSimulatorModalProps> = ({
  open,
  onClose,
  streams,
  constraints,
  endpointUrl = '/api/reconciliation/simulate',
  onSimulate,
}) => {
  const [perturbationsPct, setPerturbationsPct] = useState<Record<number, number>>({});
  const [result, setResult] = useState<SimulationResultPayload | null>(null);
  const [isLoading, setIsLoading] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);

  const overrides = useMemo(() => {
    const map: Record<number, number> = {};
    for (const s of streams) {
      const pct = perturbationsPct[s.index] ?? 0;
      if (pct !== 0) {
        map[s.index] = s.baselineValue * (1 + pct / 100);
      }
    }
    return map;
  }, [streams, perturbationsPct]);

  // Local instant preview when no backend result has been fetched yet or while adjusting sliders
  const preview = useMemo<SimulationResultPayload>(() => {
    if (result) return result;

    const baselineValues = streams.map((s) => s.baselineValue);
    const simulatedValues = streams.map((s) => {
      const pct = perturbationsPct[s.index] ?? 0;
      return s.baselineValue * (1 + pct / 100);
    });
    const deltaValues = simulatedValues.map((sim, idx) => sim - baselineValues[idx]);

    let baseProd = 0;
    let simProd = 0;
    let marginDeltaPerHour = 0;

    streams.forEach((s, idx) => {
      if (s.role === 'product') {
        baseProd += baselineValues[idx];
        simProd += simulatedValues[idx];
        marginDeltaPerHour += deltaValues[idx] * (s.unitPrice ?? 0);
      } else if (s.role === 'feed') {
        marginDeltaPerHour -= deltaValues[idx] * (s.unitPrice ?? 0);
      }
    });

    const productYieldDeltaPct =
      baseProd !== 0 ? ((simProd - baseProd) / Math.abs(baseProd)) * 100 : 0;

    return {
      baseline_values: baselineValues,
      simulated_values: simulatedValues,
      delta_values: deltaValues,
      product_yield_delta_pct: productYieldDeltaPct,
      margin_delta_per_hour: marginDeltaPerHour,
      margin_delta_per_day: marginDeltaPerHour * 24,
    };
  }, [result, streams, perturbationsPct]);

  if (!open) return null;

  const handleSetPct = (index: number, pct: number) => {
    setResult(null);
    setErrorMsg(null);
    setPerturbationsPct((prev) => ({ ...prev, [index]: pct }));
  };

  const handleSetTargetValue = (stream: SimulationStreamItem, target: number) => {
    if (!Number.isFinite(target) || stream.baselineValue === 0) return;
    const pct = ((target - stream.baselineValue) / stream.baselineValue) * 100;
    handleSetPct(stream.index, Number(pct.toFixed(2)));
  };

  const handleReset = () => {
    setPerturbationsPct({});
    setResult(null);
    setErrorMsg(null);
  };

  const handleRunSimulation = async () => {
    setErrorMsg(null);
    if (onSimulate) {
      setIsLoading(true);
      try {
        const res = await onSimulate(overrides);
        setResult(res);
      } catch (err) {
        setErrorMsg(err instanceof Error ? err.message : 'Erro ao executar simulação');
      } finally {
        setIsLoading(false);
      }
      return;
    }

    if (!constraints || constraints.length === 0) {
      return;
    }

    setIsLoading(true);
    try {
      const response = await fetch(endpointUrl, {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({
          measurements: streams.map((s) => s.baselineValue),
          tolerances: streams.map((s) => s.tolerance),
          constraints,
          overrides,
          unit_prices: streams.map((s) => s.unitPrice ?? 0),
          feed_indices: streams.filter((s) => s.role === 'feed').map((s) => s.index),
          product_indices: streams.filter((s) => s.role === 'product').map((s) => s.index),
        }),
      });
      if (!response.ok) {
        const errBody = await response.json().catch(() => ({}));
        throw new Error(errBody.message || `HTTP ${response.status}`);
      }
      const data: SimulationResultPayload = await response.json();
      setResult(data);
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Erro ao executar simulação');
    } finally {
      setIsLoading(false);
    }
  };

  const marginPositive = preview.margin_delta_per_day >= 0;

  return (
    <div
      role="dialog"
      aria-modal="true"
      aria-label="Simulador What-If"
      style={{
        position: 'fixed',
        inset: 0,
        zIndex: 50,
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'center',
        backgroundColor: 'rgba(0, 0, 0, 0.55)',
        padding: '16px',
      }}
    >
      <div
        style={{
          width: '100%',
          maxWidth: '920px',
          maxHeight: '90vh',
          display: 'flex',
          flexDirection: 'column',
          backgroundColor: 'var(--surface)',
          border: '1px solid var(--border)',
          borderRadius: '10px',
          color: 'var(--tx-1)',
          overflow: 'hidden',
        }}
      >
        {/* Header */}
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: '14px 18px',
            borderBottom: '1px solid var(--border)',
          }}
        >
          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <Sliders size={18} style={{ color: 'var(--accent)' }} />
            <div>
              <h2 style={{ margin: 0, fontSize: '15px', fontWeight: 600 }}>
                Simulador What-If (Propagação KKT)
              </h2>
              <p style={{ margin: 0, fontSize: '12px', color: 'var(--tx-2)' }}>
                Aplique perturbações nas correntes e avalie o impacto no balanço de massa e margem
              </p>
            </div>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Fechar simulador"
            style={{
              background: 'transparent',
              border: 'none',
              color: 'var(--tx-2)',
              cursor: 'pointer',
              padding: '4px',
            }}
          >
            <X size={18} />
          </button>
        </div>

        {/* Summary KPI Strip */}
        <div
          style={{
            display: 'grid',
            gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
            gap: '12px',
            padding: '14px 18px',
            borderBottom: '1px solid var(--border)',
          }}
        >
          <div
            style={{
              padding: '10px 12px',
              borderRadius: '8px',
              border: '1px solid var(--border)',
            }}
          >
            <div style={{ fontSize: '11px', color: 'var(--tx-2)', marginBottom: '4px' }}>
              Impacto na Margem (R$/dia)
            </div>
            <div
              style={{
                display: 'flex',
                alignItems: 'center',
                gap: '6px',
                fontSize: '18px',
                fontWeight: 700,
                color: marginPositive ? '#10b981' : '#ef4444',
              }}
            >
              {marginPositive ? <TrendingUp size={16} /> : <TrendingDown size={16} />}
              <span>
                {marginPositive ? '+' : ''}
                {formatCurrencyBRL(preview.margin_delta_per_day)}/dia
              </span>
            </div>
          </div>

          <div
            style={{
              padding: '10px 12px',
              borderRadius: '8px',
              border: '1px solid var(--border)',
            }}
          >
            <div style={{ fontSize: '11px', color: 'var(--tx-2)', marginBottom: '4px' }}>
              Impacto Horário (R$/h)
            </div>
            <div style={{ fontSize: '18px', fontWeight: 700 }}>
              {preview.margin_delta_per_hour >= 0 ? '+' : ''}
              {formatCurrencyBRL(preview.margin_delta_per_hour)}/h
            </div>
          </div>

          <div
            style={{
              padding: '10px 12px',
              borderRadius: '8px',
              border: '1px solid var(--border)',
            }}
          >
            <div style={{ fontSize: '11px', color: 'var(--tx-2)', marginBottom: '4px' }}>
              Variação de Produção
            </div>
            <div style={{ fontSize: '18px', fontWeight: 700 }}>
              {preview.product_yield_delta_pct >= 0 ? '+' : ''}
              {formatNumber(preview.product_yield_delta_pct)}%
            </div>
          </div>
        </div>

        {/* Body */}
        <div style={{ padding: '14px 18px', overflowY: 'auto', flex: 1 }}>
          {errorMsg && (
            <div
              style={{
                marginBottom: '12px',
                padding: '8px 12px',
                borderRadius: '6px',
                backgroundColor: 'rgba(239, 68, 68, 0.12)',
                color: '#ef4444',
                fontSize: '12px',
              }}
            >
              {errorMsg}
            </div>
          )}

          <table style={{ width: '100%', borderCollapse: 'collapse', fontSize: '13px' }}>
            <thead>
              <tr style={{ borderBottom: '1px solid var(--border)', color: 'var(--tx-2)', textAlign: 'left' }}>
                <th style={{ padding: '8px 6px' }}>Corrente</th>
                <th style={{ padding: '8px 6px' }}>Perturbação (%)</th>
                <th style={{ padding: '8px 6px', textAlign: 'right' }}>Antes</th>
                <th style={{ padding: '8px 6px', textAlign: 'right' }}>Depois</th>
                <th style={{ padding: '8px 6px', textAlign: 'right' }}>Delta</th>
              </tr>
            </thead>
            <tbody>
              {streams.map((stream, i) => {
                const pct = perturbationsPct[stream.index] ?? 0;
                const beforeVal = preview.baseline_values[i] ?? stream.baselineValue;
                const afterVal = preview.simulated_values[i] ?? beforeVal;
                const deltaVal = preview.delta_values[i] ?? afterVal - beforeVal;
                const unit = stream.unit ?? 't/h';

                return (
                  <tr key={stream.index} style={{ borderBottom: '1px solid var(--border)' }}>
                    <td style={{ padding: '10px 6px' }}>
                      <div style={{ fontWeight: 600 }}>{stream.tag}</div>
                      {stream.label && (
                        <div style={{ fontSize: '11px', color: 'var(--tx-2)' }}>{stream.label}</div>
                      )}
                    </td>
                    <td style={{ padding: '10px 6px', minWidth: '240px' }}>
                      <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
                        <input
                          type="range"
                          min={-50}
                          max={50}
                          step={1}
                          value={pct}
                          aria-label={`Perturbação percentual para ${stream.tag}`}
                          onChange={(e) => handleSetPct(stream.index, Number(e.target.value))}
                          style={{ flex: 1 }}
                        />
                        <input
                          type="number"
                          value={Number(afterVal.toFixed(2))}
                          step="0.1"
                          aria-label={`Valor alvo para ${stream.tag}`}
                          onChange={(e) => handleSetTargetValue(stream, Number(e.target.value))}
                          style={{
                            width: '74px',
                            padding: '3px 6px',
                            borderRadius: '4px',
                            border: '1px solid var(--border)',
                            backgroundColor: 'transparent',
                            color: 'var(--tx-1)',
                            fontSize: '12px',
                            textAlign: 'right',
                          }}
                        />
                      </div>
                      <div style={{ display: 'flex', gap: '4px', marginTop: '6px' }}>
                        {PRESET_PCTS.map((preset) => (
                          <button
                            key={preset}
                            type="button"
                            onClick={() => handleSetPct(stream.index, preset)}
                            style={{
                              padding: '2px 7px',
                              fontSize: '11px',
                              borderRadius: '4px',
                              cursor: 'pointer',
                              border: `1px solid ${pct === preset ? 'var(--accent)' : 'var(--border)'}`,
                              backgroundColor: pct === preset ? 'var(--accent)' : 'transparent',
                              color: pct === preset ? '#ffffff' : 'var(--tx-2)',
                            }}
                          >
                            {preset > 0 ? `+${preset}%` : `${preset}%`}
                          </button>
                        ))}
                      </div>
                    </td>
                    <td style={{ padding: '10px 6px', textAlign: 'right', fontVariantNumeric: 'tabular-nums' }}>
                      {formatNumber(beforeVal)} {unit}
                    </td>
                    <td
                      style={{
                        padding: '10px 6px',
                        textAlign: 'right',
                        fontWeight: 600,
                        fontVariantNumeric: 'tabular-nums',
                      }}
                    >
                      {formatNumber(afterVal)} {unit}
                    </td>
                    <td
                      style={{
                        padding: '10px 6px',
                        textAlign: 'right',
                        fontWeight: 600,
                        fontVariantNumeric: 'tabular-nums',
                        color:
                          Math.abs(deltaVal) < 1e-4
                            ? 'var(--tx-2)'
                            : deltaVal > 0
                              ? '#10b981'
                              : '#ef4444',
                      }}
                    >
                      {deltaVal > 0 ? '+' : ''}
                      {formatNumber(deltaVal)} {unit}
                    </td>
                  </tr>
                );
              })}
            </tbody>
          </table>
        </div>

        {/* Footer */}
        <div
          style={{
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'space-between',
            padding: '12px 18px',
            borderTop: '1px solid var(--border)',
          }}
        >
          <button
            type="button"
            onClick={handleReset}
            style={{
              display: 'inline-flex',
              alignItems: 'center',
              gap: '6px',
              padding: '7px 12px',
              borderRadius: '6px',
              border: '1px solid var(--border)',
              backgroundColor: 'transparent',
              color: 'var(--tx-1)',
              cursor: 'pointer',
              fontSize: '13px',
            }}
          >
            <RotateCcw size={14} />
            Resetar
          </button>

          <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
            <button
              type="button"
              onClick={onClose}
              style={{
                padding: '7px 14px',
                borderRadius: '6px',
                border: '1px solid var(--border)',
                backgroundColor: 'transparent',
                color: 'var(--tx-1)',
                cursor: 'pointer',
                fontSize: '13px',
              }}
            >
              Fechar
            </button>
            <button
              type="button"
              onClick={handleRunSimulation}
              disabled={isLoading || (!onSimulate && (!constraints || constraints.length === 0))}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '6px',
                padding: '7px 14px',
                borderRadius: '6px',
                border: 'none',
                backgroundColor: 'var(--accent)',
                color: '#ffffff',
                cursor: isLoading ? 'wait' : 'pointer',
                fontSize: '13px',
                fontWeight: 600,
                opacity: isLoading ? 0.7 : 1,
              }}
            >
              <Play size={14} />
              {isLoading ? 'Simulando...' : 'Simular Cenário'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

export default WhatIfSimulatorModal;
