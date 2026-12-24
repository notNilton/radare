import React from 'react';
import { AlertTriangle, CheckCircle2, Clock, Wrench } from 'lucide-react';

export type DriftSeverity = 'OK' | 'WATCH' | 'MAINTENANCE_REQUIRED';

export interface DriftForecast {
  tag: string;
  drift_per_day: number;
  r_squared: number;
  current_correction: number;
  tolerance_abs: number;
  days_until_breach: number;
  severity: DriftSeverity;
  recommended_action: string;
}

export interface DriftAlertPanelProps {
  forecasts: DriftForecast[];
  onCalibrate?: (tag: string) => void;
  className?: string;
}

const SEVERITY_CONFIG: Record<
  DriftSeverity,
  { label: string; color: string; bg: string; border: string }
> = {
  MAINTENANCE_REQUIRED: {
    label: 'Calibração Urgente',
    color: '#ef4444',
    bg: 'rgba(239, 68, 68, 0.12)',
    border: 'rgba(239, 68, 68, 0.35)',
  },
  WATCH: {
    label: 'Monitorar',
    color: '#f59e0b',
    bg: 'rgba(245, 158, 11, 0.12)',
    border: 'rgba(245, 158, 11, 0.35)',
  },
  OK: {
    label: 'Estável',
    color: '#10b981',
    bg: 'rgba(16, 185, 129, 0.12)',
    border: 'rgba(16, 185, 129, 0.35)',
  },
};

function renderSeverityIcon(severity: DriftSeverity) {
  switch (severity) {
    case 'MAINTENANCE_REQUIRED':
      return <AlertTriangle size={14} />;
    case 'WATCH':
      return <Clock size={14} />;
    default:
      return <CheckCircle2 size={14} />;
  }
}

export const DriftAlertPanel: React.FC<DriftAlertPanelProps> = ({
  forecasts,
  onCalibrate,
  className = '',
}) => {
  if (forecasts.length === 0) {
    return (
      <div
        className={className}
        style={{
          padding: '16px',
          backgroundColor: 'var(--surface)',
          border: '1px solid var(--border)',
          borderRadius: '8px',
          color: 'var(--tx-2)',
          fontSize: '13px',
        }}
      >
        Nenhuma previsão de deriva disponível.
      </div>
    );
  }

  return (
    <section
      aria-label="Manutenção Preditiva de Sensores"
      className={className}
      style={{
        display: 'grid',
        gridTemplateColumns: 'repeat(auto-fill, minmax(280px, 1fr))',
        gap: '12px',
      }}
    >
      {forecasts.map((item) => {
        const cfg = SEVERITY_CONFIG[item.severity];
        const breachLabel =
          item.days_until_breach < 0
            ? 'Sem tendência de violação'
            : item.days_until_breach === 0
              ? 'Limite excedido'
              : `${item.days_until_breach.toFixed(1)} dias`;

        return (
          <article
            key={item.tag}
            style={{
              display: 'flex',
              flexDirection: 'column',
              gap: '10px',
              padding: '12px 14px',
              backgroundColor: 'var(--surface)',
              border: `1px solid ${cfg.border}`,
              borderRadius: '8px',
              color: 'var(--tx-1)',
              fontSize: '13px',
            }}
          >
            <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: '8px' }}>
              <strong style={{ fontSize: '14px', fontWeight: 600 }}>{item.tag}</strong>
              <span
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: '5px',
                  padding: '2px 8px',
                  borderRadius: '999px',
                  fontSize: '11px',
                  fontWeight: 600,
                  color: cfg.color,
                  backgroundColor: cfg.bg,
                  border: `1px solid ${cfg.border}`,
                }}
              >
                {renderSeverityIcon(item.severity)}
                {cfg.label}
              </span>
            </div>

            <div
              style={{
                display: 'grid',
                gridTemplateColumns: '1fr 1fr',
                gap: '8px',
                fontSize: '12px',
                color: 'var(--tx-2)',
              }}
            >
              <div>
                <div>Deriva / dia</div>
                <div style={{ color: 'var(--tx-1)', fontWeight: 600 }}>
                  {item.drift_per_day >= 0 ? '+' : ''}
                  {item.drift_per_day.toFixed(4)} / dia
                </div>
              </div>
              <div>
                <div>Tempo até violação</div>
                <div style={{ color: 'var(--tx-1)', fontWeight: 600 }}>{breachLabel}</div>
              </div>
            </div>

            <div style={{ fontSize: '12px', color: 'var(--tx-2)', lineHeight: 1.4 }}>
              {item.recommended_action}
            </div>

            {item.severity !== 'OK' && (
              <button
                type="button"
                onClick={() => onCalibrate?.(item.tag)}
                style={{
                  marginTop: 'auto',
                  display: 'inline-flex',
                  alignItems: 'center',
                  justifyContent: 'center',
                  gap: '6px',
                  padding: '6px 10px',
                  borderRadius: '6px',
                  border: `1px solid ${cfg.border}`,
                  backgroundColor: cfg.bg,
                  color: cfg.color,
                  fontSize: '12px',
                  fontWeight: 600,
                  cursor: 'pointer',
                }}
              >
                <Wrench size={13} />
                Calibrar {item.tag}
              </button>
            )}
          </article>
        );
      })}
    </section>
  );
};

export default DriftAlertPanel;
