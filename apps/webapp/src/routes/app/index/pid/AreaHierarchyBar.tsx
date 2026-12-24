import React from 'react';
import { ChevronRight, Layers } from 'lucide-react';

export interface HierarchyAreaItem {
  id: string;
  code: string;
  name: string;
  parentId?: string | null;
}

export interface AreaHierarchyBarProps {
  plantName?: string;
  areas: HierarchyAreaItem[];
  activeAreaId: string | null;
  onSelectArea: (areaId: string | null) => void;
  className?: string;
}

export const AreaHierarchyBar: React.FC<AreaHierarchyBarProps> = ({
  plantName = 'Usina',
  areas,
  activeAreaId,
  onSelectArea,
  className = '',
}) => {
  const activeArea = areas.find((a) => a.id === activeAreaId) ?? null;

  return (
    <nav
      aria-label="Plant Breadcrumb"
      className={className}
      style={{
        display: 'flex',
        alignItems: 'center',
        justifyContent: 'space-between',
        gap: '12px',
        padding: '8px 14px',
        backgroundColor: 'var(--surface)',
        borderBottom: '1px solid var(--border)',
        color: 'var(--tx-1)',
        fontSize: '13px',
      }}
    >
      <div style={{ display: 'flex', alignItems: 'center', gap: '6px', minWidth: 0 }}>
        <Layers size={14} style={{ color: 'var(--accent)', flexShrink: 0 }} />
        <span style={{ color: 'var(--tx-2)', fontWeight: 500 }}>Plant Breadcrumb:</span>
        <button
          type="button"
          onClick={() => onSelectArea(null)}
          style={{
            background: 'transparent',
            border: 'none',
            padding: '2px 4px',
            cursor: 'pointer',
            color: activeArea === null ? 'var(--accent)' : 'var(--tx-1)',
            fontWeight: activeArea === null ? 600 : 500,
            borderRadius: '4px',
          }}
        >
          {plantName}
        </button>

        {activeArea && (
          <>
            <ChevronRight size={14} style={{ color: 'var(--tx-2)', flexShrink: 0 }} />
            <span
              style={{
                color: 'var(--accent)',
                fontWeight: 600,
                whiteSpace: 'nowrap',
                overflow: 'hidden',
                textOverflow: 'ellipsis',
              }}
            >
              {activeArea.name}
            </span>
          </>
        )}
      </div>

      {areas.length > 0 && (
        <div style={{ display: 'flex', alignItems: 'center', gap: '6px', flexWrap: 'wrap' }}>
          {areas.map((area) => {
            const isActive = area.id === activeAreaId;
            return (
              <button
                key={area.id}
                type="button"
                onClick={() => onSelectArea(area.id)}
                style={{
                  padding: '3px 9px',
                  fontSize: '12px',
                  fontWeight: isActive ? 600 : 500,
                  borderRadius: '4px',
                  cursor: 'pointer',
                  border: `1px solid ${isActive ? 'var(--accent)' : 'var(--border)'}`,
                  backgroundColor: isActive ? 'var(--accent)' : 'transparent',
                  color: isActive ? '#ffffff' : 'var(--tx-1)',
                }}
              >
                {area.code ? `${area.code} · ${area.name}` : area.name}
              </button>
            );
          })}
        </div>
      )}
    </nav>
  );
};

export default AreaHierarchyBar;
