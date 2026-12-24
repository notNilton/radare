import React from 'react';
import { Clock, Droplets, Flame, Gauge } from 'lucide-react';

export interface ShiftEfficiency {
  shift_name: string;
  total_feed: number;
  total_product: number;
  total_steam: number;
  total_water: number;
  industrial_yield_pct: number;
  specific_steam_ratio: number;
  specific_water_ratio: number;
}

export interface EfficiencyKPIs {
  total_feed: number;
  total_product: number;
  total_steam: number;
  total_water: number;
  industrial_yield_pct: number;
  specific_steam_ratio: number;
  specific_water_ratio: number;
  shift_comparison: ShiftEfficiency[];
}

export interface EfficiencyKPIPanelProps {
  kpis: EfficiencyKPIs | null;
  loading?: boolean;
  className?: string;
}

function formatNumber(value: number, decimals = 2): string {
  if (!Number.isFinite(value)) return '—';
  return value.toFixed(decimals);
}

export const EfficiencyKPIPanel: React.FC<EfficiencyKPIPanelProps> = ({
  kpis,
  loading = false,
  className = '',
}) => {
  return (
    <section
      aria-label="Plant Efficiency KPIs"
      className={className}
      style={{
        display: 'flex',
        flexDirection: 'column',
        gap: '12px',
        padding: '12px 14px',
        backgroundColor: 'var(--surface)',
        border: '1px solid var(--border)',
        borderRadius: '8px',
        color: 'var(--tx-1)',
        fontSize: '13px',
      }}
    >
      <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between' }}>
        <span style={{ fontWeight: 600, fontSize: '13px', color: 'var(--tx-1)' }}>
          Eficiência Industrial
        </span>
        {loading && (
          <span style={{ fontSize: '11px', color: 'var(--tx-2)' }}>Atualizando...</span>
        )}
      </div>

      {!kpis ? (
        <div style={{ color: 'var(--tx-2)', fontSize: '12px', padding: '8px 0' }}>
          Nenhum dado de eficiência disponível.
        </div>
      ) : (
        <>
          <div
            style={{
              display: 'grid',
              gridTemplateColumns: 'repeat(3, minmax(0, 1fr))',
              gap: '8px',
            }}
          >
            <div
              style={{
                padding: '8px 10px',
                borderRadius: '6px',
                border: '1px solid var(--border)',
                backgroundColor: 'var(--bg, transparent)',
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '5px',
                  color: 'var(--tx-2)',
                  fontSize: '11px',
                  marginBottom: '4px',
                }}
              >
                <Gauge size={13} style={{ color: 'var(--accent)' }} />
                <span>Rendimento</span>
              </div>
              <div style={{ fontSize: '16px', fontWeight: 700, color: 'var(--tx-1)' }}>
                {formatNumber(kpis.industrial_yield_pct, 2)}%
              </div>
            </div>

            <div
              style={{
                padding: '8px 10px',
                borderRadius: '6px',
                border: '1px solid var(--border)',
                backgroundColor: 'var(--bg, transparent)',
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '5px',
                  color: 'var(--tx-2)',
                  fontSize: '11px',
                  marginBottom: '4px',
                }}
              >
                <Flame size={13} style={{ color: 'var(--accent)' }} />
                <span>Vapor Específico</span>
              </div>
              <div style={{ fontSize: '16px', fontWeight: 700, color: 'var(--tx-1)' }}>
                {formatNumber(kpis.specific_steam_ratio, 2)}
                <span style={{ fontSize: '11px', fontWeight: 500, color: 'var(--tx-2)', marginLeft: '3px' }}>
                  t/t
                </span>
              </div>
            </div>

            <div
              style={{
                padding: '8px 10px',
                borderRadius: '6px',
                border: '1px solid var(--border)',
                backgroundColor: 'var(--bg, transparent)',
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '5px',
                  color: 'var(--tx-2)',
                  fontSize: '11px',
                  marginBottom: '4px',
                }}
              >
                <Droplets size={13} style={{ color: 'var(--accent)' }} />
                <span>Razão Água</span>
              </div>
              <div style={{ fontSize: '16px', fontWeight: 700, color: 'var(--tx-1)' }}>
                {formatNumber(kpis.specific_water_ratio, 2)}
                <span style={{ fontSize: '11px', fontWeight: 500, color: 'var(--tx-2)', marginLeft: '3px' }}>
                  t/t
                </span>
              </div>
            </div>
          </div>

          {kpis.shift_comparison.length > 0 && (
            <div>
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  gap: '5px',
                  fontSize: '11px',
                  fontWeight: 600,
                  color: 'var(--tx-2)',
                  marginBottom: '6px',
                }}
              >
                <Clock size={12} />
                <span>Comparativo por Turno</span>
              </div>
              <div style={{ overflowX: 'auto' }}>
                <table
                  style={{
                    width: '100%',
                    borderCollapse: 'collapse',
                    fontSize: '12px',
                  }}
                >
                  <thead>
                    <tr
                      style={{
                        borderBottom: '1px solid var(--border)',
                        color: 'var(--tx-2)',
                        textAlign: 'right',
                      }}
                    >
                      <th style={{ textAlign: 'left', padding: '5px 6px', fontWeight: 500 }}>Turno</th>
                      <th style={{ padding: '5px 6px', fontWeight: 500 }}>Rend. (%)</th>
                      <th style={{ padding: '5px 6px', fontWeight: 500 }}>Vapor (t/t)</th>
                      <th style={{ padding: '5px 6px', fontWeight: 500 }}>Água (t/t)</th>
                    </tr>
                  </thead>
                  <tbody>
                    {kpis.shift_comparison.map((shift) => (
                      <tr
                        key={shift.shift_name}
                        style={{ borderBottom: '1px solid var(--border)' }}
                      >
                        <td style={{ textAlign: 'left', padding: '5px 6px', fontWeight: 600 }}>
                          {shift.shift_name}
                        </td>
                        <td style={{ textAlign: 'right', padding: '5px 6px' }}>
                          {formatNumber(shift.industrial_yield_pct, 2)}%
                        </td>
                        <td style={{ textAlign: 'right', padding: '5px 6px' }}>
                          {formatNumber(shift.specific_steam_ratio, 2)}
                        </td>
                        <td style={{ textAlign: 'right', padding: '5px 6px' }}>
                          {formatNumber(shift.specific_water_ratio, 2)}
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>
          )}
        </>
      )}
    </section>
  );
};

export default EfficiencyKPIPanel;
