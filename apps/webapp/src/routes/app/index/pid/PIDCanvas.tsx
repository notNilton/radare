import {
  forwardRef,
  useCallback,
  useEffect,
  useImperativeHandle,
  useMemo,
  useRef,
  useState,
} from 'react';
import { Maximize2, Minus, Plus } from 'lucide-react';
import type { Edge, Node, Viewport } from '@xyflow/react';
import type { FlowEdgeData, FlowNodeData } from '../types';
import { inferEquipmentSpec, PIDEquipment, type EquipmentRole } from './PIDEquipment';
import { PIDInstrument } from './PIDInstrument';
import { routePlantEdges, type EdgeInput, type NodeBox } from './orthogonalRouter';

export interface PIDCanvasHandle {
  fitView: () => void;
  setCenter: (x: number, y: number, zoom?: number) => void;
  getViewport: () => Viewport;
  setViewport: (viewport: Viewport) => void;
  exportSVG: (filename?: string) => void;
}

export interface PIDCanvasProps {
  nodes: Node<FlowNodeData>[];
  edges: Edge<FlowEdgeData>[];
  editMode: boolean;
  selectedEdgeId: string | null;
  onSelectEdge: (edgeId: string | null) => void;
  onEdgeDoubleClick: (edge: Edge<FlowEdgeData>) => void;
  onNodePositionChange: (nodeId: string, position: { x: number; y: number }) => void;
  onNodeDragStart?: () => void;
  onNodeDragStop?: () => void;
  onNodeDoubleClick?: (e: React.MouseEvent, nodeId: string) => void;
  onPaneContextMenu?: (e: React.MouseEvent, flowPos: { x: number; y: number }) => void;
  onConnectPorts?: (connection: {
    source: string;
    target: string;
    sourceHandle: string | null;
    targetHandle: string | null;
  }) => void;
}

const MIN_ZOOM = 0.2;
const MAX_ZOOM = 3;
const FIT_PADDING = 56;

function resolveNodeRole(inCount: number, outCount: number): EquipmentRole {
  if (inCount === 0 && outCount === 0) return 'isolado';
  if (inCount === 0) return 'entrada';
  if (outCount === 0) return 'saída';
  return 'processo';
}

function getEdgeStrokeColor(edge: Edge<FlowEdgeData>): string {
  const data = edge.data;
  if (data?.isOutlier) return 'var(--danger)';
  if (data?.correctionPercent !== undefined && Math.abs(data.correctionPercent) >= 5) {
    return '#f59e0b';
  }
  if (data?.correctionPercent !== undefined || data?.correction !== undefined) {
    return 'var(--accent)';
  }
  return 'var(--tx-3)';
}

export const PIDCanvas = forwardRef<PIDCanvasHandle, PIDCanvasProps>(function PIDCanvas(
  {
    nodes,
    edges,
    editMode,
    selectedEdgeId,
    onSelectEdge,
    onEdgeDoubleClick,
    onNodePositionChange,
    onNodeDragStart,
    onNodeDragStop,
    onNodeDoubleClick,
    onPaneContextMenu,
    onConnectPorts,
  },
  ref,
) {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const svgRef = useRef<SVGSVGElement | null>(null);

  const [viewport, setViewportState] = useState<Viewport>({ x: 40, y: 40, zoom: 1 });
  const viewportRef = useRef<Viewport>(viewport);
  useEffect(() => {
    viewportRef.current = viewport;
  }, [viewport]);

  const [selectedNodeId, setSelectedNodeId] = useState<string | null>(null);
  const [pendingPort, setPendingPort] = useState<{
    nodeId: string;
    portType: 'source' | 'target';
    portId: string;
  } | null>(null);
  const [isPanning, setIsPanning] = useState(false);

  const panStateRef = useRef<{
    startX: number;
    startY: number;
    originX: number;
    originY: number;
  } | null>(null);

  const dragNodeRef = useRef<{
    nodeId: string;
    startMouseX: number;
    startMouseY: number;
    originX: number;
    originY: number;
    moved: boolean;
  } | null>(null);

  // Compute node degree counts, roles, and bounding boxes for orthogonal routing
  const { nodeMeta, nodeBoxes } = useMemo(() => {
    const inCounts = new Map<string, number>();
    const outCounts = new Map<string, number>();

    for (const edge of edges) {
      inCounts.set(edge.target, (inCounts.get(edge.target) ?? 0) + 1);
      outCounts.set(edge.source, (outCounts.get(edge.source) ?? 0) + 1);
    }

    const meta = new Map<
      string,
      { role: EquipmentRole; inCount: number; outCount: number; width: number; height: number }
    >();
    const boxes: NodeBox[] = [];

    for (const node of nodes) {
      const inCount = inCounts.get(node.id) ?? 0;
      const outCount = outCounts.get(node.id) ?? 0;
      const role = resolveNodeRole(inCount, outCount);
      const spec = inferEquipmentSpec(node.data?.label ?? node.id, role);
      meta.set(node.id, {
        role,
        inCount,
        outCount,
        width: spec.width,
        height: spec.height,
      });
      boxes.push({
        id: node.id,
        x: node.position.x,
        y: node.position.y,
        width: spec.width,
        height: spec.height,
      });
    }

    return { nodeMeta: meta, nodeBoxes: boxes };
  }, [nodes, edges]);

  const routedEdges = useMemo(() => {
    const edgeInputs: EdgeInput[] = edges.map((edge) => ({
      id: edge.id,
      source: edge.source,
      target: edge.target,
      sourceHandle: edge.sourceHandle ?? null,
      targetHandle: edge.targetHandle ?? null,
    }));
    return routePlantEdges(nodeBoxes, edgeInputs);
  }, [nodeBoxes, edges]);

  const fitView = useCallback(() => {
    const el = containerRef.current;
    if (!el || nodeBoxes.length === 0) return;

    const rect = el.getBoundingClientRect();
    const width = rect.width || 800;
    const height = rect.height || 600;

    let minX = Infinity;
    let minY = Infinity;
    let maxX = -Infinity;
    let maxY = -Infinity;

    for (const box of nodeBoxes) {
      minX = Math.min(minX, box.x);
      minY = Math.min(minY, box.y);
      maxX = Math.max(maxX, box.x + box.width);
      maxY = Math.max(maxY, box.y + box.height);
    }

    const contentW = Math.max(1, maxX - minX);
    const contentH = Math.max(1, maxY - minY);
    const availW = Math.max(100, width - FIT_PADDING * 2);
    const availH = Math.max(100, height - FIT_PADDING * 2);

    const zoom = Math.max(MIN_ZOOM, Math.min(1.35, Math.min(availW / contentW, availH / contentH)));
    const centerX = (minX + maxX) / 2;
    const centerY = (minY + maxY) / 2;

    setViewportState({
      x: width / 2 - centerX * zoom,
      y: height / 2 - centerY * zoom,
      zoom,
    });
  }, [nodeBoxes]);

  const setCenter = useCallback((x: number, y: number, zoom?: number) => {
    const el = containerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const width = rect.width || 800;
    const height = rect.height || 600;
    const nextZoom = zoom ?? viewportRef.current.zoom;

    setViewportState({
      x: width / 2 - x * nextZoom,
      y: height / 2 - y * nextZoom,
      zoom: Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, nextZoom)),
    });
  }, []);

  const exportSVG = useCallback((filename = 'radare-pid.svg') => {
    const svg = svgRef.current;
    if (!svg) return;

    const clone = svg.cloneNode(true) as SVGSVGElement;
    clone.setAttribute('xmlns', 'http://www.w3.org/2000/svg');

    // Resolve CSS custom properties so the exported SVG renders standalone
    const computed = window.getComputedStyle(document.documentElement);
    let serialized = new XMLSerializer().serializeToString(clone);
    serialized = serialized.replace(/var\((--[a-zA-Z0-9-]+)\)/g, (match, varName: string) => {
      const value = computed.getPropertyValue(varName).trim();
      return value || match;
    });

    const blob = new Blob([serialized], { type: 'image/svg+xml;charset=utf-8' });
    const url = URL.createObjectURL(blob);
    const link = document.createElement('a');
    link.href = url;
    link.download = filename;
    link.click();
    URL.revokeObjectURL(url);
  }, []);

  useImperativeHandle(
    ref,
    () => ({
      fitView,
      setCenter,
      getViewport: () => viewportRef.current,
      setViewport: (next: Viewport) => setViewportState(next),
      exportSVG,
    }),
    [exportSVG, fitView, setCenter],
  );

  // Initial fit on mount
  const didInitialFit = useRef(false);
  useEffect(() => {
    if (didInitialFit.current || nodeBoxes.length === 0) return;
    didInitialFit.current = true;
    window.requestAnimationFrame(() => {
      fitView();
    });
  }, [fitView, nodeBoxes.length]);

  // Clear pending port connection when leaving editMode or pressing Escape
  useEffect(() => {
    if (!editMode) {
      setPendingPort(null);
    }
  }, [editMode]);

  useEffect(() => {
    if (!pendingPort) return;
    const onKeyDown = (e: KeyboardEvent) => {
      if (e.key === 'Escape') {
        setPendingPort(null);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [pendingPort]);

  // Non-passive wheel listener for cursor-anchored zoom
  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;

    const handleWheel = (e: WheelEvent) => {
      e.preventDefault();
      const rect = el.getBoundingClientRect();
      const mouseX = e.clientX - rect.left;
      const mouseY = e.clientY - rect.top;
      const factor = e.deltaY < 0 ? 1.12 : 1 / 1.12;

      setViewportState((prev) => {
        const nextZoom = Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, prev.zoom * factor));
        const scale = nextZoom / prev.zoom;
        return {
          x: mouseX - (mouseX - prev.x) * scale,
          y: mouseY - (mouseY - prev.y) * scale,
          zoom: nextZoom,
        };
      });
    };

    el.addEventListener('wheel', handleWheel, { passive: false });
    return () => el.removeEventListener('wheel', handleWheel);
  }, []);

  // Global mousemove / mouseup for background panning and node dragging
  useEffect(() => {
    const handleMouseMove = (e: MouseEvent) => {
      if (dragNodeRef.current) {
        const drag = dragNodeRef.current;
        const dx = (e.clientX - drag.startMouseX) / viewportRef.current.zoom;
        const dy = (e.clientY - drag.startMouseY) / viewportRef.current.zoom;
        if (!drag.moved && (Math.abs(dx) > 1.5 || Math.abs(dy) > 1.5)) {
          drag.moved = true;
          onNodeDragStart?.();
        }
        if (drag.moved) {
          onNodePositionChange(drag.nodeId, {
            x: Math.round(drag.originX + dx),
            y: Math.round(drag.originY + dy),
          });
        }
        return;
      }

      if (panStateRef.current) {
        const pan = panStateRef.current;
        const dx = e.clientX - pan.startX;
        const dy = e.clientY - pan.startY;
        setViewportState((prev) => ({
          ...prev,
          x: pan.originX + dx,
          y: pan.originY + dy,
        }));
      }
    };

    const handleMouseUp = () => {
      if (dragNodeRef.current) {
        const wasMoved = dragNodeRef.current.moved;
        dragNodeRef.current = null;
        if (wasMoved) {
          onNodeDragStop?.();
        }
      }
      if (panStateRef.current) {
        panStateRef.current = null;
        setIsPanning(false);
      }
    };

    window.addEventListener('mousemove', handleMouseMove);
    window.addEventListener('mouseup', handleMouseUp);
    return () => {
      window.removeEventListener('mousemove', handleMouseMove);
      window.removeEventListener('mouseup', handleMouseUp);
    };
  }, [onNodeDragStop, onNodePositionChange]);

  const handleBackgroundMouseDown = (e: React.MouseEvent<SVGSVGElement>) => {
    if (e.button !== 0) return;
    setSelectedNodeId(null);
    onSelectEdge(null);
    if (pendingPort) {
      setPendingPort(null);
    }
    panStateRef.current = {
      startX: e.clientX,
      startY: e.clientY,
      originX: viewportRef.current.x,
      originY: viewportRef.current.y,
    };
    setIsPanning(true);
  };

  const handleBackgroundContextMenu = (e: React.MouseEvent<SVGSVGElement>) => {
    if (!editMode || !onPaneContextMenu || !containerRef.current) return;
    e.preventDefault();
    const rect = containerRef.current.getBoundingClientRect();
    const vp = viewportRef.current;
    const flowX = (e.clientX - rect.left - vp.x) / vp.zoom;
    const flowY = (e.clientY - rect.top - vp.y) / vp.zoom;
    onPaneContextMenu(e, { x: flowX, y: flowY });
  };

  const handlePortClick = (
    nodeId: string,
    portType: 'source' | 'target',
    portId: string,
  ) => {
    if (!editMode) return;

    if (!pendingPort) {
      if (portType === 'source') {
        setPendingPort({ nodeId, portType, portId });
      }
      return;
    }

    if (pendingPort.nodeId === nodeId) {
      setPendingPort(null);
      return;
    }

    if (pendingPort.portType === 'source' && portType === 'target') {
      onConnectPorts?.({
        source: pendingPort.nodeId,
        target: nodeId,
        sourceHandle: pendingPort.portId,
        targetHandle: portId,
      });
      setPendingPort(null);
      return;
    }

    if (portType === 'source') {
      setPendingPort({ nodeId, portType, portId });
    }
  };

  const zoomBy = (factor: number) => {
    const el = containerRef.current;
    if (!el) return;
    const rect = el.getBoundingClientRect();
    const cx = rect.width / 2;
    const cy = rect.height / 2;
    setViewportState((prev) => {
      const nextZoom = Math.max(MIN_ZOOM, Math.min(MAX_ZOOM, prev.zoom * factor));
      const scale = nextZoom / prev.zoom;
      return {
        x: cx - (cx - prev.x) * scale,
        y: cy - (cy - prev.y) * scale,
        zoom: nextZoom,
      };
    });
  };

  const ctrlBtnStyle: React.CSSProperties = {
    display: 'inline-flex',
    alignItems: 'center',
    justifyContent: 'center',
    width: 26,
    height: 26,
    border: '1px solid var(--border-md)',
    borderRadius: 4,
    background: 'var(--surface)',
    color: 'var(--tx-2)',
    cursor: 'pointer',
  };

  return (
    <div
      ref={containerRef}
      className="relative h-full w-full overflow-hidden select-none"
      style={{ background: 'var(--canvas-bg)' }}
    >
      <svg
        ref={svgRef}
        width="100%"
        height="100%"
        onMouseDown={handleBackgroundMouseDown}
        onContextMenu={handleBackgroundContextMenu}
        style={{
          display: 'block',
          width: '100%',
          height: '100%',
          cursor: isPanning ? 'grabbing' : pendingPort ? 'crosshair' : 'grab',
          background: 'var(--canvas-bg)',
        }}
      >
        <defs>
          <pattern
            id="pid-grid"
            width={20}
            height={20}
            patternUnits="userSpaceOnUse"
            patternTransform={`translate(${viewport.x % (20 * viewport.zoom)}, ${viewport.y % (20 * viewport.zoom)}) scale(${viewport.zoom})`}
          >
            <circle cx={1} cy={1} r={1} fill="var(--canvas-dot)" />
          </pattern>

          <marker
            id="pid-arrow"
            viewBox="0 0 10 10"
            refX={8.5}
            refY={5}
            markerWidth={6}
            markerHeight={6}
            orient="auto-start-reverse"
          >
            <path d="M 1 1.5 L 8.5 5 L 1 8.5 z" fill="context-stroke" />
          </marker>
        </defs>

        <style>{`
          @keyframes pid-outlier-pulse {
            0%, 100% { stroke-opacity: 1; }
            50% { stroke-opacity: 0.35; }
          }
          .pid-pipe-outlier {
            animation: pid-outlier-pulse 1.2s ease-in-out infinite;
          }
        `}</style>

        {/* Subtle dot grid backdrop */}
        <rect x={0} y={0} width="100%" height="100%" fill="url(#pid-grid)" />

        <g transform={`translate(${viewport.x}, ${viewport.y}) scale(${viewport.zoom})`}>
          {/* Layer 1: Orthogonal process pipes */}
          <g data-layer="pipes">
            {edges.map((edge) => {
              const routed = routedEdges.get(edge.id);
              if (!routed) return null;

              const isSelected = selectedEdgeId === edge.id;
              const isOutlier = Boolean(edge.data?.isOutlier);
              const strokeColor = isSelected ? 'var(--accent)' : getEdgeStrokeColor(edge);

              return (
                <g key={edge.id} data-edge-id={edge.id}>
                  <path
                    d={routed.pathD}
                    fill="none"
                    stroke="transparent"
                    strokeWidth={14}
                    style={{ cursor: 'pointer' }}
                    onMouseDown={(e) => e.stopPropagation()}
                    onClick={(e) => {
                      e.stopPropagation();
                      onSelectEdge(edge.id);
                    }}
                    onDoubleClick={(e) => {
                      e.stopPropagation();
                      onEdgeDoubleClick(edge);
                    }}
                  />
                  <path
                    d={routed.pathD}
                    fill="none"
                    stroke={strokeColor}
                    strokeWidth={isSelected ? 2.75 : isOutlier ? 2.5 : 2}
                    strokeDasharray={routed.isRecycle ? '5 3' : undefined}
                    strokeLinejoin="round"
                    strokeLinecap="round"
                    markerEnd="url(#pid-arrow)"
                    className={isOutlier ? 'pid-pipe-outlier' : undefined}
                    style={{ pointerEvents: 'none' }}
                  />
                </g>
              );
            })}
          </g>

          {/* Layer 2: Vector P&ID equipment units */}
          <g data-layer="equipment">
            {nodes.map((node) => {
              const meta = nodeMeta.get(node.id);
              if (!meta) return null;

              return (
                <PIDEquipment
                  key={node.id}
                  id={node.id}
                  label={node.data?.label ?? node.id}
                  role={meta.role}
                  x={node.position.x}
                  y={node.position.y}
                  selected={selectedNodeId === node.id}
                  editMode={editMode}
                  inCount={meta.inCount}
                  outCount={meta.outCount}
                  onMouseDown={(e) => {
                    if (e.button !== 0) return;
                    e.stopPropagation();
                    setSelectedNodeId(node.id);
                    if (!editMode) return;
                    dragNodeRef.current = {
                      nodeId: node.id,
                      startMouseX: e.clientX,
                      startMouseY: e.clientY,
                      originX: node.position.x,
                      originY: node.position.y,
                      moved: false,
                    };
                  }}
                  onDoubleClick={() => {
                    if (!editMode || !onNodeDoubleClick) return;
                    const rect = svgRef.current?.getBoundingClientRect();
                    const cx = (rect?.left ?? 0) + viewportRef.current.x + (node.position.x + meta.width / 2) * viewportRef.current.zoom;
                    const cy = (rect?.top ?? 0) + viewportRef.current.y + (node.position.y + meta.height / 2) * viewportRef.current.zoom;
                    const syntheticEvent = {
                      preventDefault: () => {},
                      clientX: cx,
                      clientY: cy,
                    } as unknown as React.MouseEvent;
                    onNodeDoubleClick(syntheticEvent, node.id);
                  }}
                  onPortClick={(portType, portId) => handlePortClick(node.id, portType, portId)}
                />
              );
            })}
          </g>

          {/* Layer 3: ISA-5.1 inline instrument bubbles */}
          <g data-layer="instruments">
            {edges.map((edge) => {
              const routed = routedEdges.get(edge.id);
              if (!routed) return null;

              const value = edge.data?.value ?? 0;
              const correction = edge.data?.correction;
              const reconciledValue = correction !== undefined ? value + correction : undefined;

              return (
                <g key={edge.id} onMouseDown={(e) => e.stopPropagation()}>
                  <PIDInstrument
                    x={routed.labelPoint.x}
                    y={routed.labelPoint.y}
                    name={edge.data?.name ?? edge.id}
                    value={value}
                    reconciledValue={reconciledValue}
                    tolerance={edge.data?.tolerance ?? 0.05}
                    correctionPercent={edge.data?.correctionPercent}
                    isOutlier={Boolean(edge.data?.isOutlier)}
                    isRecycle={routed.isRecycle}
                    selected={selectedEdgeId === edge.id}
                    onClick={(e) => {
                      e.stopPropagation();
                      onSelectEdge(edge.id);
                    }}
                    onDoubleClick={(e) => {
                      e.stopPropagation();
                      onEdgeDoubleClick(edge);
                    }}
                  />
                </g>
              );
            })}
          </g>
        </g>
      </svg>

      {/* Pending port connection indicator */}
      {editMode && pendingPort && (
        <div
          style={{
            position: 'absolute',
            top: 10,
            left: '50%',
            transform: 'translateX(-50%)',
            padding: '4px 10px',
            borderRadius: 4,
            border: '1px solid var(--accent-bd)',
            background: 'var(--surface)',
            color: 'var(--accent)',
            fontSize: 11,
            fontWeight: 600,
            pointerEvents: 'none',
          }}
        >
          Clique em uma porta de entrada (esquerda) para conectar. Esc cancela.
        </div>
      )}

      {/* Floating Zoom & Fit View controls */}
      <div
        style={{
          position: 'absolute',
          left: 12,
          bottom: 12,
          display: 'flex',
          alignItems: 'center',
          gap: 4,
          padding: 4,
          borderRadius: 6,
          border: '1px solid var(--border)',
          background: 'var(--surface)',
          boxShadow: '0 2px 8px rgba(0,0,0,0.12)',
        }}
      >
        <button
          type="button"
          style={ctrlBtnStyle}
          onClick={() => zoomBy(1.18)}
          title="Aumentar zoom"
          aria-label="Aumentar zoom"
        >
          <Plus size={13} />
        </button>
        <button
          type="button"
          style={ctrlBtnStyle}
          onClick={() => zoomBy(1 / 1.18)}
          title="Diminuir zoom"
          aria-label="Diminuir zoom"
        >
          <Minus size={13} />
        </button>
        <button
          type="button"
          style={ctrlBtnStyle}
          onClick={fitView}
          title="Centralizar planta"
          aria-label="Centralizar planta"
        >
          <Maximize2 size={12} />
        </button>
        <span
          style={{
            fontSize: 10,
            fontWeight: 600,
            color: 'var(--tx-3)',
            padding: '0 4px',
            minWidth: 34,
            textAlign: 'center',
          }}
        >
          {Math.round(viewport.zoom * 100)}%
        </span>
      </div>
    </div>
  );
});
