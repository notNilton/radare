import React, { useState } from 'react';
import {
  AlertTriangle,
  Bot,
  CheckCircle2,
  ClipboardList,
  Loader2,
  Send,
  Sparkles,
  X,
} from 'lucide-react';
import { apiClient, getErrorMessage } from '../../../../lib/api-client';

export interface CopilotContext {
  streamNames: string[];
  measured: number[];
  reconciled: number[];
  corrections: number[];
  chiSquare: number;
  criticalValue: number;
  outlierTag: string;
  streamConnections?: Record<string, string>;
}

export interface CopilotDiagnosis {
  summary: string;
  rootCauses: string[];
  recommendedActions: string[];
  confidence: string;
  source: 'deterministic' | 'llm' | string;
}

export interface ProcessCopilotDrawerProps {
  open: boolean;
  onClose: () => void;
  context?: CopilotContext;
  endpoint?: string;
}

const QUICK_QUESTIONS = [
  'Por que o balanço abriu?',
  'Ação imediata no turno?',
] as const;

const DEFAULT_CONTEXT: CopilotContext = {
  streamNames: [],
  measured: [],
  reconciled: [],
  corrections: [],
  chiSquare: 0,
  criticalValue: 0,
  outlierTag: '',
  streamConnections: {},
};

export const ProcessCopilotDrawer: React.FC<ProcessCopilotDrawerProps> = ({
  open,
  onClose,
  context = DEFAULT_CONTEXT,
  endpoint = '/reconcile/copilot',
}) => {
  const [question, setQuestion] = useState('');
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [diagnosis, setDiagnosis] = useState<CopilotDiagnosis | null>(null);

  if (!open) {
    return null;
  }

  async function submitQuestion(text: string) {
    const trimmed = text.trim();
    if (!trimmed || loading) {
      return;
    }

    setQuestion(trimmed);
    setLoading(true);
    setError(null);

    try {
      const result = await apiClient.post<CopilotDiagnosis>(endpoint, {
        question: trimmed,
        streamNames: context.streamNames,
        measured: context.measured,
        reconciled: context.reconciled,
        corrections: context.corrections,
        chiSquare: context.chiSquare,
        criticalValue: context.criticalValue,
        outlierTag: context.outlierTag,
        streamConnections: context.streamConnections ?? {},
      });
      setDiagnosis(result);
    } catch (err) {
      setError(getErrorMessage(err, 'Falha ao consultar o copiloto de processo.'));
    } finally {
      setLoading(false);
    }
  }

  function handleFormSubmit(e: React.FormEvent) {
    e.preventDefault();
    void submitQuestion(question);
  }

  return (
    <aside
      aria-label="Process Copilot Drawer"
      style={{
        position: 'fixed',
        top: 0,
        right: 0,
        bottom: 0,
        width: 'min(440px, 100vw)',
        backgroundColor: 'var(--surface)',
        borderLeft: '1px solid var(--border-md)',
        color: 'var(--tx-1)',
        display: 'flex',
        flexDirection: 'column',
        zIndex: 50,
        boxShadow: '-8px 0 24px rgba(0, 0, 0, 0.35)',
      }}
    >
      {/* Header */}
      <header
        style={{
          display: 'flex',
          alignItems: 'center',
          justifyContent: 'space-between',
          padding: '14px 16px',
          borderBottom: '1px solid var(--border)',
        }}
      >
        <div style={{ display: 'flex', alignItems: 'center', gap: '8px' }}>
          <Bot size={18} style={{ color: 'var(--accent)' }} />
          <div>
            <h2 style={{ margin: 0, fontSize: '14px', fontWeight: 600 }}>
              Copiloto de Processo
            </h2>
            <p style={{ margin: 0, fontSize: '11px', color: 'var(--tx-2)' }}>
              Diagnóstico de reconciliação &amp; causa raiz
            </p>
          </div>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Fechar copiloto"
          style={{
            background: 'transparent',
            border: '1px solid var(--border)',
            borderRadius: '6px',
            padding: '5px',
            color: 'var(--tx-2)',
            cursor: 'pointer',
            display: 'flex',
            alignItems: 'center',
            justifyContent: 'center',
          }}
        >
          <X size={16} />
        </button>
      </header>

      {/* Quick-question chips & context bar */}
      <div
        style={{
          padding: '12px 16px',
          borderBottom: '1px solid var(--border)',
          display: 'flex',
          flexDirection: 'column',
          gap: '10px',
        }}
      >
        {context.outlierTag && (
          <div
            style={{
              fontSize: '11px',
              color: 'var(--tx-2)',
              display: 'flex',
              alignItems: 'center',
              justifyContent: 'space-between',
              backgroundColor: 'var(--panel)',
              padding: '6px 10px',
              borderRadius: '6px',
              border: '1px solid var(--border)',
            }}
          >
            <span>
              Outlier: <strong style={{ color: 'var(--tx-1)' }}>{context.outlierTag}</strong>
            </span>
            <span>
              χ² {context.chiSquare.toFixed(2)} / {context.criticalValue.toFixed(2)}
            </span>
          </div>
        )}

        <div style={{ display: 'flex', flexWrap: 'wrap', gap: '6px' }}>
          {QUICK_QUESTIONS.map((chip) => (
            <button
              key={chip}
              type="button"
              disabled={loading}
              onClick={() => void submitQuestion(chip)}
              style={{
                display: 'inline-flex',
                alignItems: 'center',
                gap: '5px',
                padding: '5px 10px',
                fontSize: '12px',
                fontWeight: 500,
                borderRadius: '9999px',
                border: '1px solid var(--accent-bd)',
                backgroundColor: 'var(--accent-bg)',
                color: 'var(--accent)',
                cursor: loading ? 'not-allowed' : 'pointer',
                opacity: loading ? 0.6 : 1,
              }}
            >
              <Sparkles size={12} />
              {chip}
            </button>
          ))}
        </div>
      </div>

      {/* Body: Diagnosis cards */}
      <div
        style={{
          flex: 1,
          overflowY: 'auto',
          padding: '16px',
          display: 'flex',
          flexDirection: 'column',
          gap: '12px',
        }}
      >
        {loading && (
          <div
            style={{
              display: 'flex',
              alignItems: 'center',
              gap: '8px',
              fontSize: '13px',
              color: 'var(--tx-2)',
              padding: '12px',
              borderRadius: '8px',
              backgroundColor: 'var(--panel)',
              border: '1px solid var(--border)',
            }}
          >
            <Loader2 size={16} className="animate-spin" style={{ color: 'var(--accent)' }} />
            Analisando desvios, testes globais e topologia do processo...
          </div>
        )}

        {error && (
          <div
            role="alert"
            style={{
              padding: '10px 12px',
              borderRadius: '8px',
              backgroundColor: 'var(--danger-bg)',
              border: '1px solid var(--danger)',
              color: 'var(--danger)',
              fontSize: '12px',
            }}
          >
            {error}
          </div>
        )}

        {!loading && !error && !diagnosis && (
          <div
            style={{
              padding: '16px',
              borderRadius: '8px',
              border: '1px dashed var(--border-md)',
              color: 'var(--tx-2)',
              fontSize: '12px',
              lineHeight: 1.5,
            }}
          >
            Selecione uma pergunta rápida acima ou digite sua dúvida sobre o balanço de massa/energia para obter causa raiz e ações recomendadas.
          </div>
        )}

        {diagnosis && (
          <>
            {/* Summary Card */}
            <section
              style={{
                padding: '12px 14px',
                borderRadius: '8px',
                backgroundColor: 'var(--panel)',
                border: '1px solid var(--border-md)',
                display: 'flex',
                flexDirection: 'column',
                gap: '8px',
              }}
            >
              <div
                style={{
                  display: 'flex',
                  alignItems: 'center',
                  justifyContent: 'space-between',
                  gap: '8px',
                }}
              >
                <span
                  style={{
                    display: 'inline-flex',
                    alignItems: 'center',
                    gap: '6px',
                    fontSize: '12px',
                    fontWeight: 600,
                    color: 'var(--accent)',
                  }}
                >
                  <CheckCircle2 size={14} />
                  Resumo Executivo
                </span>
                <div style={{ display: 'flex', gap: '6px', fontSize: '10px' }}>
                  <span
                    style={{
                      padding: '2px 6px',
                      borderRadius: '4px',
                      border: '1px solid var(--border-md)',
                      color: 'var(--tx-2)',
                      textTransform: 'uppercase',
                    }}
                  >
                    {diagnosis.source}
                  </span>
                  <span
                    style={{
                      padding: '2px 6px',
                      borderRadius: '4px',
                      border: '1px solid var(--accent-bd)',
                      backgroundColor: 'var(--accent-bg)',
                      color: 'var(--accent)',
                      textTransform: 'uppercase',
                    }}
                  >
                    confiança: {diagnosis.confidence}
                  </span>
                </div>
              </div>
              <p style={{ margin: 0, fontSize: '13px', lineHeight: 1.5, color: 'var(--tx-1)' }}>
                {diagnosis.summary}
              </p>
            </section>

            {/* Root Causes Card */}
            <section
              style={{
                padding: '12px 14px',
                borderRadius: '8px',
                backgroundColor: 'var(--panel)',
                border: '1px solid var(--border-md)',
                display: 'flex',
                flexDirection: 'column',
                gap: '8px',
              }}
            >
              <span
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: '6px',
                  fontSize: '12px',
                  fontWeight: 600,
                  color: 'var(--danger)',
                }}
              >
                <AlertTriangle size={14} />
                Causas Raiz Identificadas
              </span>
              <ul
                style={{
                  margin: 0,
                  paddingLeft: '18px',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '6px',
                  fontSize: '12px',
                  lineHeight: 1.45,
                  color: 'var(--tx-1)',
                }}
              >
                {diagnosis.rootCauses.map((cause, idx) => (
                  <li key={idx}>{cause}</li>
                ))}
              </ul>
            </section>

            {/* Recommended Actions Card */}
            <section
              style={{
                padding: '12px 14px',
                borderRadius: '8px',
                backgroundColor: 'var(--panel)',
                border: '1px solid var(--border-md)',
                display: 'flex',
                flexDirection: 'column',
                gap: '8px',
              }}
            >
              <span
                style={{
                  display: 'inline-flex',
                  alignItems: 'center',
                  gap: '6px',
                  fontSize: '12px',
                  fontWeight: 600,
                  color: 'var(--accent)',
                }}
              >
                <ClipboardList size={14} />
                Ações Recomendadas
              </span>
              <ul
                style={{
                  margin: 0,
                  paddingLeft: '18px',
                  display: 'flex',
                  flexDirection: 'column',
                  gap: '6px',
                  fontSize: '12px',
                  lineHeight: 1.45,
                  color: 'var(--tx-1)',
                }}
              >
                {diagnosis.recommendedActions.map((action, idx) => (
                  <li key={idx}>{action}</li>
                ))}
              </ul>
            </section>
          </>
        )}
      </div>

      {/* Question Input */}
      <form
        onSubmit={handleFormSubmit}
        style={{
          padding: '12px 16px',
          borderTop: '1px solid var(--border)',
          display: 'flex',
          gap: '8px',
          backgroundColor: 'var(--surface)',
        }}
      >
        <input
          type="text"
          value={question}
          onChange={(e) => setQuestion(e.target.value)}
          placeholder="Pergunte sobre o balanço ou tag..."
          disabled={loading}
          aria-label="Pergunta para o copiloto"
          style={{
            flex: 1,
            padding: '8px 10px',
            fontSize: '13px',
            borderRadius: '6px',
            border: '1px solid var(--border-md)',
            backgroundColor: 'var(--panel)',
            color: 'var(--tx-1)',
            outline: 'none',
          }}
        />
        <button
          type="submit"
          disabled={loading || !question.trim()}
          aria-label="Enviar pergunta"
          style={{
            display: 'inline-flex',
            alignItems: 'center',
            justifyContent: 'center',
            padding: '8px 12px',
            borderRadius: '6px',
            border: 'none',
            backgroundColor: 'var(--accent)',
            color: '#020617',
            fontWeight: 600,
            fontSize: '13px',
            cursor: loading || !question.trim() ? 'not-allowed' : 'pointer',
            opacity: loading || !question.trim() ? 0.5 : 1,
          }}
        >
          <Send size={14} />
        </button>
      </form>
    </aside>
  );
};
