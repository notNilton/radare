import { BaseEdge, EdgeLabelRenderer, getSmoothStepPath, type EdgeProps, type Edge } from '@xyflow/react';
import type { FlowEdgeData } from '../types';

/**
 * Custom process edge that delegates normal forward streams to smoothstep,
 * and routes backward recycle/loop streams (sourceX > targetX) through a
 * dedicated lower U-channel so they never overlap forward pipes or equipment.
 */
export function ProcessEdge(props: EdgeProps<Edge<FlowEdgeData>>) {
  const {
    id,
    sourceX,
    sourceY,
    targetX,
    targetY,
    sourcePosition,
    targetPosition,
    label,
    markerEnd,
    style,
    selected,
    data,
  } = props;

  const isRecycle = sourceX > targetX + 12;

  let edgePath = '';
  let labelX = 0;
  let labelY = 0;

  if (isRecycle) {
    const exitStub = 28;
    const entryStub = 28;
    // Route cleanly below both equipment boxes so the loop is unmistakable
    const channelY = Math.max(sourceY, targetY) + 92;
    const x1 = sourceX + exitStub;
    const x2 = targetX - entryStub;
    const r = 10;

    edgePath = [
      `M ${sourceX} ${sourceY}`,
      `L ${x1 - r} ${sourceY}`,
      `Q ${x1} ${sourceY} ${x1} ${sourceY + r}`,
      `L ${x1} ${channelY - r}`,
      `Q ${x1} ${channelY} ${x1 - r} ${channelY}`,
      `L ${x2 + r} ${channelY}`,
      `Q ${x2} ${channelY} ${x2} ${channelY - r}`,
      `L ${x2} ${targetY + r}`,
      `Q ${x2} ${targetY} ${x2 + r} ${targetY}`,
      `L ${targetX} ${targetY}`,
    ].join(' ');

    labelX = (x1 + x2) / 2;
    labelY = channelY;
  } else {
    const [path, lx, ly] = getSmoothStepPath({
      sourceX,
      sourceY,
      sourcePosition,
      targetX,
      targetY,
      targetPosition,
      borderRadius: 8,
    });
    edgePath = path;
    labelX = lx;
    labelY = ly;
  }

  const isOutlier = data?.isOutlier;
  const edgeStyle = {
    ...style,
    ...(isRecycle && !selected && !isOutlier ? { strokeDasharray: '5 3' } : {}),
  };

  return (
    <>
      <BaseEdge id={id} path={edgePath} markerEnd={markerEnd} style={edgeStyle} />
      {label && (
        <EdgeLabelRenderer>
          <div
            style={{
              position: 'absolute',
              transform: `translate(-50%, -50%) translate(${labelX}px,${labelY}px)`,
              pointerEvents: 'all',
              fontSize: 10,
              fontWeight: 600,
              color: isOutlier ? 'var(--danger)' : selected ? 'var(--accent)' : 'var(--tx-2)',
              background: 'var(--canvas-bg)',
              border: `1px solid ${isOutlier ? 'var(--danger)' : selected ? 'var(--accent)' : 'var(--border)'}`,
              borderRadius: 4,
              padding: '2px 7px',
              whiteSpace: 'nowrap',
              boxShadow: '0 1px 4px rgba(0,0,0,0.06)',
            }}
            className="nodrag nopan"
          >
            {isRecycle ? `↺ ${String(label)}` : label}
          </div>
        </EdgeLabelRenderer>
      )}
    </>
  );
}

export const edgeTypes = { smoothstep: ProcessEdge };
