import React from 'react';
import { AlertTriangle, Calendar, DollarSign, Flame } from 'lucide-react';

export interface FinancialImpactSummary {
  unexplainedLossPerHour: number;
  unexplainedLossPerMonth: number;
  outlierRiskPerMonth?: number;
  totalProductValuePerHour: number;
  topRiskTag: string;
}

export interface FinancialKPIBarProps {
  report?: FinancialImpactSummary | null;
  loading?: boolean;
  className?: string;
}

const brlFormatter = new Intl.NumberFormat('pt-BR', {
  style: 'currency',
  currency: 'BRL',
  maximumFractionDigits: 2,
});

function formatCurrency(value: number | undefined): string {
  if (value === undefined || !Number.isFinite(value)) {
    return '—';
  }
  return brlFormatter.format(value);
}

export const FinancialKPIBar: React.FC<FinancialKPIBarProps> = ({
  report,
  loading = false,
  className = '',
}) => {
  const hasLoss = (report?.unexplainedLossPerHour ?? 0) > 0;
  const topRisk = report?.topRiskTag?.trim() ? report.topRiskTag : 'Nenhum';

  return (
    <section
      aria-label="Indicadores Financeiros"
      className={className}
      style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fit, minmax(170px, 1fr))',
        gap: '10px',
        padding: '10px 14px',
        backgroundColor: 'var(--surface)',
        borderBottom: '1px solid var(--border)',
        color: 'var(--tx-1)',
      }}
    >
      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '4px',
          padding: '8px 10px',
          borderRadius: '6px',
          border: '1px solid var(--border)',
          backgroundColor: 'var(--surface)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11px', opacity: 0.8 }}>
          <AlertTriangle size={13} style={{ color: hasLoss ? 'var(--danger)' : 'var(--accent)', flexShrink: 0 }} />
          <span>Desvio/Risco (R$/h)</span>
        </div>
        <strong
          style={{
            fontSize: '15px',
            fontWeight: 600,
            color: hasLoss ? 'var(--danger)' : 'var(--tx-1)',
            fontVariantNumeric: 'tabular-nums',
          }}
        >
          {loading ? '...' : formatCurrency(report?.unexplainedLossPerHour)}
        </strong>
      </div>

      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '4px',
          padding: '8px 10px',
          borderRadius: '6px',
          border: '1px solid var(--border)',
          backgroundColor: 'var(--surface)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11px', opacity: 0.8 }}>
          <Calendar size={13} style={{ color: hasLoss ? 'var(--danger)' : 'var(--accent)', flexShrink: 0 }} />
          <span>Projeção Mensal (R$/mês)</span>
        </div>
        <strong
          style={{
            fontSize: '15px',
            fontWeight: 600,
            color: hasLoss ? 'var(--danger)' : 'var(--tx-1)',
            fontVariantNumeric: 'tabular-nums',
          }}
        >
          {loading ? '...' : formatCurrency(report?.unexplainedLossPerMonth)}
        </strong>
      </div>

      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '4px',
          padding: '8px 10px',
          borderRadius: '6px',
          border: '1px solid var(--border)',
          backgroundColor: 'var(--surface)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11px', opacity: 0.8 }}>
          <DollarSign size={13} style={{ color: 'var(--accent)', flexShrink: 0 }} />
          <span>Valor Produzido (R$/h)</span>
        </div>
        <strong
          style={{
            fontSize: '15px',
            fontWeight: 600,
            color: 'var(--accent)',
            fontVariantNumeric: 'tabular-nums',
          }}
        >
          {loading ? '...' : formatCurrency(report?.totalProductValuePerHour)}
        </strong>
      </div>

      <div
        style={{
          display: 'flex',
          flexDirection: 'column',
          gap: '4px',
          padding: '8px 10px',
          borderRadius: '6px',
          border: '1px solid var(--border)',
          backgroundColor: 'var(--surface)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', fontSize: '11px', opacity: 0.8 }}>
          <Flame size={13} style={{ color: report?.topRiskTag ? 'var(--danger)' : 'var(--accent)', flexShrink: 0 }} />
          <span>Maior Risco</span>
        </div>
        <strong
          style={{
            fontSize: '15px',
            fontWeight: 600,
            color: report?.topRiskTag ? 'var(--danger)' : 'var(--tx-1)',
            whiteSpace: 'nowrap',
            overflow: 'hidden',
            textOverflow: 'ellipsis',
          }}
          title={topRisk}
        >
          {loading ? '...' : topRisk}
        </strong>
      </div>
    </section>
  );
};

export default FinancialKPIBar;
