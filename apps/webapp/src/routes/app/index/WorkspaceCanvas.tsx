import { ChangeEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { CheckCircle2, Copy, Download, Eye, EyeOff, LayoutGrid, Maximize2, Plus, RotateCcw, Upload } from 'lucide-react';
import {
  addEdge,
  Background,
  BackgroundVariant,
  Connection,
  Controls,
  Edge,
  MarkerType,
  Node,
  ReactFlow,
  useEdgesState,
  useNodesState,
  type EdgeChange,
  type NodeChange,
  type ReactFlowInstance,
} from '@xyflow/react';
import '@xyflow/react/dist/style.css';
import { getErrorMessage } from '../../../lib/api-client';
import { queryClient } from '../../../lib/query-client';
import { saveReconciliationEntry } from '../../../lib/reconciliation-storage';
import { useReconcile } from '../../../hooks/useReconcile';
import { useWebSocket } from '../../../hooks/useWebSocket';
import { useDeleteWorkspace, useSaveWorkspace, useWorkspaces } from '../../../hooks/useWorkspaces';
import { GrossErrorPanel } from '../../../components/GrossErrorPanel';
import type { ReconcileResult, Workspace } from '../../../types';
import { EdgeModal } from './components/EdgeModal';
import { FlowNode, nodeTypes } from './components/FlowNode';
import { GhostWire } from './components/GhostWire';
import { NodeMenu, PaneMenu } from './components/ContextMenus';
import { WorkspaceSidebar } from './components/WorkspaceSidebar';
import { WorkspaceToolbar } from './components/WorkspaceToolbar';
import { WorkspaceLoadModal, WorkspaceSaveModal, WorkspaceVersionDiffModal } from './components/WorkspaceModals';
import { formatEdgeLabel, generateEdgeName, getCorrectionHeatmapStyle, makeNode, nextNodeId, syncNodeSeq } from './flowUtils';
import { initialEdges, initialNodes } from './presets';
import type { EdgeModalState, FlowEdgeData, FlowNodeData, PendingConn, WorkspaceDraft } from './types';
import { createWorkspaceFlowData, restoreWorkspaceFlowData } from './workspaceFlow';

export { FlowNode };

interface CanvasSnapshot {
  edges: Edge<FlowEdgeData>[];
  nodes: Node<FlowNodeData>[];
}

function cloneCanvas(nodes: Node<FlowNodeData>[], edges: Edge<FlowEdgeData>[]): CanvasSnapshot {
  return {
    edges: edges.map((edge) => ({
      ...edge,
      data: edge.data ? { ...edge.data } : edge.data,
      style: edge.style ? { ...edge.style } : edge.style,
    })),
    nodes: nodes.map((node) => ({
      ...node,
      data: { ...node.data },
      position: { ...node.position },
    })),
  };
}

function CanvasToolsPanel({
  hasReconcileResult,
  onAddNode,
  onAutoLayout,
  onClearReconciliation,
  onCopyMatrixCSV,
  onExportJSON,
  onFileUpload,
  onFitView,
  onToggleSidebar,
  onToggleSummary,
  onValidateTopology,
  pendingConnection,
  sidebarVisible,
  summaryVisible,
}: {
  hasReconcileResult: boolean;
  onAddNode: (kind: 'process' | 'boundary') => void;
  onAutoLayout: () => void;
  onClearReconciliation: () => void;
  onCopyMatrixCSV: () => void;
  onExportJSON: () => void;
  onFileUpload: (event: ChangeEvent<HTMLInputElement>) => void;
  onFitView: () => void;
  onToggleSidebar: () => void;
  onToggleSummary: () => void;
  onValidateTopology: () => void;
  pendingConnection: boolean;
  sidebarVisible: boolean;
  summaryVisible: boolean;
}) {
  const fileRef = useRef<HTMLInputElement>(null);
  const btn: React.CSSProperties = {
    display: 'inline-flex',
    alignItems: 'center',
    gap: 5,
    padding: '4px 8px',
    border: '1px solid var(--border-md)',
    borderRadius: 4,
    background: 'var(--bg)',
    color: 'var(--tx-2)',
    cursor: 'pointer',
    fontSize: 11,
    fontWeight: 600,
    whiteSpace: 'nowrap',
    flexShrink: 0,
  };
  const divider: React.CSSProperties = {
    width: 1,
    height: 18,
    background: 'var(--border)',
    margin: '0 4px',
    flexShrink: 0,
  };
  const groupLabel: React.CSSProperties = {
    fontSize: 9,
    textTransform: 'uppercase',
    letterSpacing: '0.1em',
    color: 'var(--tx-3)',
    marginRight: 2,
    userSelect: 'none',
    flexShrink: 0,
  };

  return (
    <div
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 4,
        padding: '5px 10px',
        borderBottom: '1px solid var(--border)',
        background: 'var(--surface)',
        overflowX: 'auto',
        flexShrink: 0,
      }}
    >
      <span style={groupLabel}>Modelagem</span>
      <button type="button" style={btn} onClick={() => onAddNode('process')} title="Adicionar unidade de processo">
        <Plus size={12} />+ Processo
      </button>
      <button type="button" style={btn} onClick={() => onAddNode('boundary')} title="Adicionar fronteira / fonte">
        <Plus size={12} />+ Fronteira
      </button>
      <button type="button" style={btn} onClick={onAutoLayout} title="Organizar planta">
        <LayoutGrid size={12} />Organizar
      </button>
      <button type="button" style={btn} onClick={onValidateTopology} title="Validar topologia">
        <CheckCircle2 size={12} />Validar
      </button>

      <span style={divider} aria-hidden="true" />

      <span style={groupLabel}>Análise</span>
      <button type="button" style={btn} onClick={onFitView} title="Centralizar planta">
        <Maximize2 size={12} />Centralizar
      </button>
      <button
        type="button"
        style={{ ...btn, opacity: hasReconcileResult ? 1 : 0.45, cursor: hasReconcileResult ? 'pointer' : 'not-allowed' }}
        disabled={!hasReconcileResult}
        onClick={onClearReconciliation}
        title="Limpar resultados da reconciliação"
      >
        <RotateCcw size={12} />Limpar
      </button>

      <span style={divider} aria-hidden="true" />

      <span style={groupLabel}>Dados</span>
      <button type="button" style={btn} onClick={() => fileRef.current?.click()} title="Importar JSON">
        <Download size={12} />Importar
      </button>
      <button type="button" style={btn} onClick={onExportJSON} title="Exportar JSON">
        <Upload size={12} />Exportar
      </button>
      <button type="button" style={btn} onClick={onCopyMatrixCSV} title="Copiar matriz de incidência (CSV)">
        <Copy size={12} />Matriz CSV
      </button>

      <span style={divider} aria-hidden="true" />

      <span style={groupLabel}>Painel</span>
      <button
        type="button"
        style={{
          ...btn,
          background: sidebarVisible ? 'var(--accent-bg)' : 'var(--bg)',
          color: sidebarVisible ? 'var(--accent)' : 'var(--tx-2)',
        }}
        onClick={onToggleSidebar}
        title={sidebarVisible ? 'Ocultar painel lateral' : 'Exibir painel lateral'}
      >
        {sidebarVisible ? <EyeOff size={12} /> : <Eye size={12} />}Painel
      </button>
      <button
        type="button"
        style={{
          ...btn,
          background: summaryVisible ? 'var(--accent-bg)' : 'var(--bg)',
          color: summaryVisible ? 'var(--accent)' : 'var(--tx-2)',
        }}
        onClick={onToggleSummary}
        title={summaryVisible ? 'Ocultar resumo' : 'Exibir resumo'}
      >
        {summaryVisible ? <EyeOff size={12} /> : <Eye size={12} />}Resumo
      </button>

      {pendingConnection && (
        <span style={{ marginLeft: 'auto', color: 'var(--accent)', fontSize: 11, fontWeight: 500, whiteSpace: 'nowrap' }}>
          Clique em um nó para conectar. Esc cancela.
        </span>
      )}

      <input ref={fileRef} type="file" accept=".json" onChange={onFileUpload} className="hidden" />
    </div>
  );
}

function useAdjacencyMatrix(nodes: Node<FlowNodeData>[], edges: Edge<FlowEdgeData>[]) {
  return useMemo(() => {
    const processNodes = nodes.filter((node) => {
      const inCount = edges.filter((edge) => edge.target === node.id).length;
      const outCount = edges.filter((edge) => edge.source === node.id).length;
      return inCount > 0 && outCount > 0;
    });

    const matrix = Array.from({ length: processNodes.length }, () => Array(edges.length).fill(0));
    edges.forEach((edge, edgeIndex) => {
      const sourceIndex = processNodes.findIndex((node) => node.id === edge.source);
      const targetIndex = processNodes.findIndex((node) => node.id === edge.target);
      if (sourceIndex !== -1) matrix[sourceIndex][edgeIndex] = -1;
      if (targetIndex !== -1) matrix[targetIndex][edgeIndex] = 1;
    });
    return matrix;
  }, [edges, nodes]);
}

export function WorkspaceCanvas() {
  const [nodes, setNodes, onNodesChange] = useNodesState<Node<FlowNodeData>>(initialNodes);
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge<FlowEdgeData>>(initialEdges);
  const [status, setStatus] = useState<string | null>(null);
  const [reconcileResult, setReconcileResult] = useState<ReconcileResult | null>(null);
  const [sidebarVisible, setSidebarVisible] = useState(true);
  const [summaryVisible, setSummaryVisible] = useState(true);
  const [edgeModal, setEdgeModal] = useState<EdgeModalState | null>(null);
  const [pendingConn, setPendingConn] = useState<PendingConn | null>(null);
  const [paneMenu, setPaneMenu] = useState<{ x: number; y: number; flowX: number; flowY: number } | null>(null);
  const [nodeMenu, setNodeMenu] = useState<{ x: number; y: number; nodeId: string } | null>(null);
  const [saveModalOpen, setSaveModalOpen] = useState(false);
  const [loadModalOpen, setLoadModalOpen] = useState(false);
  const [workspaceDraft, setWorkspaceDraft] = useState<WorkspaceDraft>({ description: '', name: '' });
  const [activeWorkspace, setActiveWorkspace] = useState<WorkspaceDraft | null>(null);
  const [selectedEdgeId, setSelectedEdgeId] = useState<string | null>(null);
  const [versionDiffOpen, setVersionDiffOpen] = useState(false);
  const [history, setHistory] = useState<{ past: CanvasSnapshot[]; future: CanvasSnapshot[] }>({ past: [], future: [] });

  const rfInstance = useRef<ReactFlowInstance<Node<FlowNodeData>, Edge<FlowEdgeData>> | null>(null);
  const wrapperRef = useRef<HTMLDivElement | null>(null);
  const hoveredNodeId = useRef<string | null>(null);
  const suppressNextCtx = useRef(false);
  const autoLoadDone = useRef(false);

  // Refs to keep track of current state without triggering re-renders in snapshots
  const nodesRef = useRef(nodes);
  const edgesRef = useRef(edges);
  useEffect(() => { nodesRef.current = nodes; }, [nodes]);
  useEffect(() => { edgesRef.current = edges; }, [edges]);

  const [grossErrorOpen, setGrossErrorOpen] = useState(false);
  const [lastMeasurements, setLastMeasurements] = useState<number[]>([]);

  const reconcileMutation = useReconcile();
  const { data: workspaces = [], isLoading: workspacesLoading } = useWorkspaces();
  const saveWorkspaceMutation = useSaveWorkspace();
  const deleteWorkspaceMutation = useDeleteWorkspace();

  // WebSocket connection for real-time updates
  const { status: wsStatus, lastMessage: wsLastMessage } = useWebSocket();

  // Invalidate history when a reconciliation completes via WebSocket
  useEffect(() => {
    if (!wsLastMessage) return;
    if (
      wsLastMessage.type === 'reconciliation.result' ||
      wsLastMessage.type === 'reconciliation_completed'
    ) {
      const msgWorkspaceId = wsLastMessage.payload.workspace_id;
      if (!msgWorkspaceId || msgWorkspaceId === activeWorkspace?.id) {
        void queryClient.invalidateQueries({ queryKey: ['history'] });
      }
    }
  // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [wsLastMessage]);

  // Auto-load the last active workspace on first mount.
  useEffect(() => {
    if (autoLoadDone.current || workspacesLoading || workspaces.length === 0) return;
    autoLoadDone.current = true;

    const storedId = localStorage.getItem('radare:active-workspace-id');
    if (!storedId) return;

    const id = Number(storedId);
    const found = workspaces.find((ws) => ws.ID === id);
    if (!found) return;

    const { edges: nextEdges, nodes: nextNodes, viewport } = restoreWorkspaceFlowData(found.data);
    setNodes(nextNodes);
    setEdges(nextEdges);
    syncNodeSeq(nextNodes);
    setActiveWorkspace({ description: found.description, id: found.ID, name: found.name });
    setWorkspaceDraft({ description: found.description, id: found.ID, name: found.name });

    if (viewport) {
      window.requestAnimationFrame(() => {
        void rfInstance.current?.setViewport(viewport);
      });
    }
  }, [workspaces, workspacesLoading, setNodes, setEdges]);

  const edgeNames = useMemo(() => edges.map((edge) => edge.data?.name ?? edge.id), [edges]);
  const adjacencyMatrix = useAdjacencyMatrix(nodes, edges);

  const recordCanvasSnapshot = useCallback(() => {
    const snapshot = cloneCanvas(nodesRef.current, edgesRef.current);
    setHistory((current) => {
      const last = current.past[current.past.length - 1];
      if (last && JSON.stringify(last) === JSON.stringify(snapshot)) return current;
      return { past: [...current.past, snapshot].slice(-50), future: [] };
    });
  }, []);

  const undoCanvas = useCallback(() => {
    const previous = history.past[history.past.length - 1];
    if (!previous) return;

    setHistory((current) => ({
      past: current.past.slice(0, -1),
      future: [cloneCanvas(nodesRef.current, edgesRef.current), ...current.future].slice(0, 50),
    }));
    setNodes(previous.nodes);
    setEdges(previous.edges);
    setSelectedEdgeId(null);
  }, [history.past, setEdges, setNodes]);

  const redoCanvas = useCallback(() => {
    const next = history.future[0];
    if (!next) return;

    setHistory((current) => ({
      past: [...current.past, cloneCanvas(nodesRef.current, edgesRef.current)].slice(-50),
      future: current.future.slice(1),
    }));
    setNodes(next.nodes);
    setEdges(next.edges);
    setSelectedEdgeId(null);
  }, [history.future, setEdges, setNodes]);

  const handleNodesChange = useCallback((changes: NodeChange<Node<FlowNodeData>>[]) => {
    onNodesChange(changes);
  }, [onNodesChange]);

  const handleEdgesChange = useCallback((changes: EdgeChange<Edge<FlowEdgeData>>[]) => {
    onEdgesChange(changes);
  }, [onEdgesChange]);

  const openEdgeModal = useCallback((params: Edge | Connection) => {
    const existing = 'id' in params ? edges.find((edge) => edge.id === (params as Edge).id) : undefined;
    setEdgeModal({
      params,
      name: existing?.data?.name ?? generateEdgeName(),
      value: String(existing?.data?.value ?? 100),
      tolerance: String(existing?.data?.tolerance ?? 0.05),
    });
  }, [edges]);

  useEffect(() => {
    const el = wrapperRef.current;
    if (!el) return;

    const down = (e: MouseEvent) => {
      if (e.button !== 2) return;
      const nodeEl = (e.target as HTMLElement).closest<HTMLElement>('.react-flow__node');
      if (!nodeEl) return;
      const nodeId = nodeEl.dataset.id;
      if (!nodeId || !rfInstance.current) return;
      e.preventDefault();

      const sourceHandles = Array.from(nodeEl.querySelectorAll<HTMLElement>('.react-flow__handle-source'));
      let sx: number;
      let sy: number;
      if (sourceHandles.length > 0) {
        const best = sourceHandles.reduce((a, b) => {
          const ra = a.getBoundingClientRect();
          const rb = b.getBoundingClientRect();
          const ca = ra.top + ra.height / 2;
          const cb = rb.top + rb.height / 2;
          return Math.abs(ca - e.clientY) < Math.abs(cb - e.clientY) ? a : b;
        });
        const r = best.getBoundingClientRect();
        sx = r.left + r.width / 2;
        sy = r.top + r.height / 2;
      } else {
        const r = nodeEl.getBoundingClientRect();
        sx = r.right;
        sy = r.top + r.height / 2;
      }

      setPendingConn({ sourceId: nodeId, sx, sy, mx: e.clientX, my: e.clientY });
    };

    el.addEventListener('mousedown', down);
    return () => el.removeEventListener('mousedown', down);
  }, []);

  useEffect(() => {
    if (!pendingConn) return;
    const move = (e: MouseEvent) => setPendingConn((p) => p ? { ...p, mx: e.clientX, my: e.clientY } : null);
    const up = (e: MouseEvent) => {
      if (e.button !== 2) return;
      suppressNextCtx.current = true;
      const targetId = hoveredNodeId.current;
      if (targetId && targetId !== pendingConn.sourceId) {
        openEdgeModal({ source: pendingConn.sourceId, target: targetId, sourceHandle: null, targetHandle: null });
      }
      setPendingConn(null);
    };
    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', up);
    return () => { window.removeEventListener('mousemove', move); window.removeEventListener('mouseup', up); };
  }, [openEdgeModal, pendingConn]);

  useEffect(() => {
    if (!pendingConn) return;
    const k = (e: KeyboardEvent) => { if (e.key === 'Escape') setPendingConn(null); };
    window.addEventListener('keydown', k);
    return () => window.removeEventListener('keydown', k);
  }, [pendingConn]);

  const confirmEdge = useCallback(() => {
    if (!edgeModal) return;
    const data: FlowEdgeData = {
      name: edgeModal.name || generateEdgeName(),
      value: Number(edgeModal.value) || 0,
      tolerance: Number(edgeModal.tolerance) || 0,
    };

    const isEdit = 'id' in edgeModal.params && edges.some((edge) => edge.id === (edgeModal.params as Edge).id);
    recordCanvasSnapshot();
    if (isEdit) {
      setEdges((cur) => cur.map((edge) =>
        edge.id === (edgeModal.params as Edge).id ? { ...edge, data, label: formatEdgeLabel(data) } : edge,
      ));
    } else {
      const params = edgeModal.params as Connection;
      const outIdx = edges.filter((edge) => edge.source === params.source).length;
      const inIdx = edges.filter((edge) => edge.target === params.target).length;
      setEdges((cur) =>
        addEdge({
          ...params,
          id: `edge-${Date.now()}`,
          type: 'smoothstep',
          markerEnd: { type: MarkerType.ArrowClosed },
          sourceHandle: params.sourceHandle ?? `s-${outIdx}`,
          targetHandle: params.targetHandle ?? `t-${inIdx}`,
          data,
          label: formatEdgeLabel(data),
        }, cur),
      );
    }
    setEdgeModal(null);
  }, [edgeModal, edges, recordCanvasSnapshot, setEdges]);

  const onConnect = useCallback((params: Edge | Connection) => openEdgeModal(params), [openEdgeModal]);
  const onNodeMouseEnter = useCallback((_: React.MouseEvent, node: Node<FlowNodeData>) => {
    hoveredNodeId.current = node.id;
  }, []);
  const onNodeMouseLeave = useCallback(() => { hoveredNodeId.current = null; }, []);
  const onNodeClick = useCallback((_: React.MouseEvent, node: Node<FlowNodeData>) => {
    if (!pendingConn || node.id === pendingConn.sourceId) return;
    openEdgeModal({ source: pendingConn.sourceId, target: node.id, sourceHandle: null, targetHandle: null });
    setPendingConn(null);
  }, [openEdgeModal, pendingConn]);
  const onNodeDoubleClick = useCallback((e: React.MouseEvent, node: Node<FlowNodeData>) => {
    e.preventDefault();
    setNodeMenu({ x: e.clientX, y: e.clientY, nodeId: node.id });
  }, []);
  const onNodeContextMenu = useCallback((e: React.MouseEvent) => {
    e.preventDefault();
    e.stopPropagation();
    suppressNextCtx.current = false;
  }, []);
  const onEdgeDoubleClick = useCallback((_: React.MouseEvent, edge: Edge<FlowEdgeData>) => {
    openEdgeModal(edge);
  }, [openEdgeModal]);
  const onPaneClick = useCallback(() => {
    if (pendingConn) setPendingConn(null);
  }, [pendingConn]);
  const onPaneContextMenu = useCallback((e: React.MouseEvent | MouseEvent) => {
    if (pendingConn) { setPendingConn(null); return; }
    if (suppressNextCtx.current) { suppressNextCtx.current = false; return; }
    e.preventDefault();
    if (!rfInstance.current || !wrapperRef.current) return;
    const bounds = wrapperRef.current.getBoundingClientRect();
    const flowPos = rfInstance.current.screenToFlowPosition({ x: e.clientX - bounds.left, y: e.clientY - bounds.top });
    setPaneMenu({ x: e.clientX, y: e.clientY, flowX: flowPos.x, flowY: flowPos.y });
  }, [pendingConn]);

  const addNodeAtPaneMenu = useCallback(() => {
    if (!paneMenu) return;
    const id = nextNodeId();
    recordCanvasSnapshot();
    setNodes((cur) => [...cur, makeNode(id, paneMenu.flowX, paneMenu.flowY)]);
  }, [paneMenu, recordCanvasSnapshot, setNodes]);

  const renameNode = useCallback((nodeId: string) => {
    const node = nodes.find((n) => n.id === nodeId);
    const next = window.prompt('Nome do nó:', node?.data.label ?? '');
    if (!next) return;
    recordCanvasSnapshot();
    setNodes((cur) => cur.map((node) => node.id === nodeId ? { ...node, data: { ...node.data, label: next } } : node));
  }, [nodes, recordCanvasSnapshot, setNodes]);

  const deleteNode = useCallback((nodeId: string) => {
    recordCanvasSnapshot();
    setNodes((cur) => cur.filter((node) => node.id !== nodeId));
    setEdges((cur) => cur.filter((edge) => edge.source !== nodeId && edge.target !== nodeId));
  }, [recordCanvasSnapshot, setNodes, setEdges]);

  function openSaveWorkspaceModal(mode: 'create' | 'update' = 'create') {
    const isUpdate = mode === 'update' && activeWorkspace;
    setWorkspaceDraft({
      description: isUpdate ? activeWorkspace.description : '',
      id: isUpdate ? activeWorkspace.id : undefined,
      name: isUpdate ? activeWorkspace.name : `Layout operacional ${workspaces.length + 1}`,
    });
    setSaveModalOpen(true);
  }

  async function saveWorkspace() {
    if (!rfInstance.current) {
      setStatus('Canvas ainda não está pronto.');
      return;
    }
    if (!workspaceDraft.name.trim()) {
      setStatus('Nome do layout é obrigatório.');
      return;
    }

    try {
      const saved = await saveWorkspaceMutation.mutateAsync({
        id: workspaceDraft.id,
        name: workspaceDraft.name.trim(),
        description: workspaceDraft.description.trim(),
        data: createWorkspaceFlowData(rfInstance.current.toObject() as {
          edges: Edge<FlowEdgeData>[];
          nodes: Node<FlowNodeData>[];
          viewport?: { x: number; y: number; zoom: number };
        }),
      });
      setWorkspaceDraft({ description: saved.description, id: saved.ID, name: saved.name });
      setActiveWorkspace({ description: saved.description, id: saved.ID, name: saved.name });
      localStorage.setItem('radare:active-workspace-id', String(saved.ID));
      setSaveModalOpen(false);
      setStatus(`Layout "${saved.name}" salvo.`);
    } catch (error) {
      setStatus(getErrorMessage(error, 'Não foi possível salvar o layout.'));
    }
  }

  function loadWorkspace(workspace: Workspace) {
    const { edges: nextEdges, nodes: nextNodes, viewport } = restoreWorkspaceFlowData(workspace.data);
    recordCanvasSnapshot();
    setNodes(nextNodes);
    setEdges(nextEdges);
    syncNodeSeq(nextNodes);
    setActiveWorkspace({ description: workspace.description, id: workspace.ID, name: workspace.name });
    setWorkspaceDraft({ description: workspace.description, id: workspace.ID, name: workspace.name });
    localStorage.setItem('radare:active-workspace-id', String(workspace.ID));
    setLoadModalOpen(false);
    setStatus(`Layout "${workspace.name}" carregado.`);

    if (viewport) {
      window.requestAnimationFrame(() => {
        void rfInstance.current?.setViewport(viewport);
      });
    }
  }

  function autoLayoutPlant() {
    if (nodes.length === 0) return;
    recordCanvasSnapshot();

    // Compute per-node flow throughput for priority placement along main process spine
    const throughput = new Map<string, number>();
    const inDeg = new Map<string, number>();
    const adj = new Map<string, string[]>();
    for (const n of nodes) {
      throughput.set(n.id, 0);
      inDeg.set(n.id, 0);
      adj.set(n.id, []);
    }
    for (const e of edges) {
      const v = Math.abs(e.data?.value ?? 1);
      throughput.set(e.source, (throughput.get(e.source) ?? 0) + v);
      throughput.set(e.target, (throughput.get(e.target) ?? 0) + v);
      // Ignore obvious backward recycle edges when ranking columns
      const srcX = nodes.find((n) => n.id === e.source)?.position.x ?? 0;
      const dstX = nodes.find((n) => n.id === e.target)?.position.x ?? 0;
      if (dstX >= srcX || inDeg.get(e.target) === 0) {
        adj.get(e.source)?.push(e.target);
        inDeg.set(e.target, (inDeg.get(e.target) ?? 0) + 1);
      }
    }

    // Kahn topological longest-path rank
    const rank = new Map<string, number>();
    const queue: string[] = [];
    for (const n of nodes) {
      rank.set(n.id, 0);
      if ((inDeg.get(n.id) ?? 0) === 0) queue.push(n.id);
    }
    const visited = new Set<string>();
    while (queue.length > 0) {
      const u = queue.shift()!;
      visited.add(u);
      const rU = rank.get(u) ?? 0;
      for (const v of adj.get(u) ?? []) {
        if ((rank.get(v) ?? 0) < rU + 1) rank.set(v, rU + 1);
        const nextDeg = (inDeg.get(v) ?? 1) - 1;
        inDeg.set(v, nextDeg);
        if (nextDeg <= 0 && !visited.has(v)) queue.push(v);
      }
    }

    // Group by rank and sort by priority: utilities above, main high-throughput spine centered, effluents below
    const byRank = new Map<number, Node<FlowNodeData>[]>();
    for (const n of nodes) {
      const r = rank.get(n.id) ?? 0;
      if (!byRank.has(r)) byRank.set(r, []);
      byRank.get(r)!.push(n);
    }

    const X_STEP = 420;
    const Y_STEP = 200;
    const updatedPositions = new Map<string, { x: number; y: number }>();

    for (const [r, group] of byRank.entries()) {
      group.sort((a, b) => {
        const aLbl = (a.data?.label ?? '').toLowerCase();
        const bLbl = (b.data?.label ?? '').toLowerCase();
        const aUtil = aLbl.includes('vapor') || aLbl.includes('caldeira') || aLbl.includes('biomassa') ? -1 : 0;
        const bUtil = bLbl.includes('vapor') || bLbl.includes('caldeira') || bLbl.includes('biomassa') ? -1 : 0;
        if (aUtil !== bUtil) return aUtil - bUtil;
        return (throughput.get(b.id) ?? 0) - (throughput.get(a.id) ?? 0);
      });
      const startY = 140 - ((group.length - 1) * Y_STEP) / 2;
      group.forEach((n, idx) => {
        updatedPositions.set(n.id, { x: r * X_STEP - 600, y: Math.round(startY + idx * Y_STEP) });
      });
    }

    setNodes((prev) =>
      prev.map((n) => ({
        ...n,
        position: updatedPositions.get(n.id) ?? n.position,
      })),
    );
    setStatus('Planta organizada por prioridade topológica (420px × 200px).');
    window.requestAnimationFrame(() => {
      rfInstance.current?.fitView({ padding: 0.16 });
    });
  }

  function addToolbarNode(kind: 'process' | 'boundary') {
    recordCanvasSnapshot();
    const id = nextNodeId();
    const offset = (nodes.length % 5) * 28;
    const label = kind === 'process' ? `Unidade ${id.replace('node-', 'U-')}` : `Fronteira ${id.replace('node-', 'F-')}`;
    setNodes((prev) => [...prev, makeNode(id, 240 + offset, 160 + offset, label)]);
    setStatus(`Nó "${label}" adicionado ao canvas.`);
  }

  function validateTopology() {
    const isolated = nodes.filter((n) => !edges.some((e) => e.source === n.id || e.target === n.id));
    if (isolated.length > 0) {
      setStatus(`Atenção: ${isolated.length} nó(s) desconectado(s): ${isolated.map((n) => n.data?.label ?? n.id).join(', ')}.`);
      return;
    }
    const eqs = adjacencyMatrix.length;
    const vars = edges.length;
    const redundancy = vars - eqs;
    if (eqs === 0 || vars === 0) {
      setStatus('Topologia insuficiente: conecte ao menos uma unidade de processo com entradas e saídas.');
      return;
    }
    if (redundancy <= 0) {
      setStatus(`Topologia sem redundância (${eqs} equações, ${vars} correntes). Adicione medições extras para reconciliar.`);
      return;
    }
    setStatus(`Topologia válida: ${eqs} equações, ${vars} correntes (redundância = ${redundancy}).`);
  }

  function clearReconciliationResults() {
    setReconcileResult(null);
    setEdges((prev) =>
      prev.map((edge) => {
        const nextData: FlowEdgeData = {
          name: edge.data?.name ?? edge.id,
          value: edge.data?.value ?? 0,
          tolerance: edge.data?.tolerance ?? 0.01,
        };
        return {
          ...edge,
          data: nextData,
          style: undefined,
          label: formatEdgeLabel(nextData),
        };
      }),
    );
    setStatus('Resultados de reconciliação limpos.');
  }

  async function copyMatrixCSV() {
    const header = edges.map((e) => e.data?.name ?? e.id).join(',');
    const rows = adjacencyMatrix.map((row) => row.join(','));
    const csv = [header, ...rows].join('\n');
    await navigator.clipboard.writeText(csv);
    setStatus('Matriz de incidência copiada em CSV.');
  }

  function exportTopologyJSON() {
    const payload = createWorkspaceFlowData({ nodes, edges });
    const blob = new Blob([JSON.stringify(payload, null, 2)], { type: 'application/json' });
    const url = URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = `${(activeWorkspace?.name || 'radare-planta').toLowerCase().replace(/[^a-z0-9]+/g, '-')}.json`;
    a.click();
    URL.revokeObjectURL(url);
    setStatus('Topologia exportada em JSON.');
  }

  async function deleteWorkspace(workspace: Workspace) {
    if (!window.confirm(`Excluir o layout "${workspace.name}"?`)) return;

    try {
      await deleteWorkspaceMutation.mutateAsync(workspace.ID);
      setStatus(`Layout "${workspace.name}" excluído.`);
      if (workspaceDraft.id === workspace.ID) setWorkspaceDraft({ description: '', name: '' });
      if (activeWorkspace?.id === workspace.ID) {
        setActiveWorkspace(null);
        localStorage.removeItem('radare:active-workspace-id');
      }
    } catch (error) {
      setStatus(getErrorMessage(error, 'Não foi possível excluir o layout.'));
    }
  }

  async function reconcile(jsonFile?: File) {
    try {
      setStatus('Processando...');
      let measurements = edges.map((edge) => edge.data?.value ?? 0);
      let tolerances = edges.map((edge) => edge.data?.tolerance ?? 0);
      if (jsonFile) {
        const text = await jsonFile.text();
        const payload = JSON.parse(text) as { measurements?: number[]; tolerances?: number[] };
        measurements = payload.measurements ?? measurements;
        tolerances = payload.tolerances ?? tolerances;
      }

      const constraints = adjacencyMatrix;
      const result = await reconcileMutation.mutateAsync({
        measurements,
        tolerances,
        constraints,
        workspace_id: activeWorkspace?.id,
      });
      setReconcileResult(result);
      setLastMeasurements(measurements);
      applyReconciliationToEdges(result, measurements);
      saveReconciliationEntry({
        id: Date.now(),
        user: 'Usuário Atual',
        time: new Date().toISOString(),
        tagname: edgeNames,
        tagmeasured: measurements.map((value) => value.toFixed(2)),
        tagreconciled: result.reconciled_values.map((value) => value.toFixed(2)),
        tagcorrection: result.corrections.map((value) => value.toFixed(2)),
        tagmatrix: constraints,
        status: result.consistency_status,
      });
      setStatus(result.consistency_status);
    } catch (error: unknown) {
      setStatus(getErrorMessage(error, 'Erro.'));
    }
  }

  function applyReconciliationToEdges(result: ReconcileResult, measurements: number[]) {
    setEdges((cur) => cur.map((edge, index) => {
      const correction = result.corrections[index] ?? 0;
      const measurement = measurements[index] ?? 0;
      const percent = (measurement !== 0 && !isNaN(correction)) ? (Math.abs(correction) / Math.abs(measurement)) * 100 : 0;
      const isOutlier = result.outlier_index === index;
      const data: FlowEdgeData = { ...edge.data!, correction, correctionPercent: percent, isOutlier };

      return {
        ...edge,
        data,
        label: formatEdgeLabel(data),
        style: {
          ...edge.style,
          ...getCorrectionHeatmapStyle(percent, isOutlier),
        },
      };
    }));
  }

  async function handleFileUpload(e: ChangeEvent<HTMLInputElement>) {
    const file = e.target.files?.[0];
    if (file) await reconcile(file);
  }

  const onEdgeClick = useCallback((_: React.MouseEvent, edge: Edge<FlowEdgeData>) => {
    setSelectedEdgeId(edge.id);
  }, []);

  function focusEdge(edgeId: string) {
    setSelectedEdgeId(edgeId);
    setEdges((prev) => prev.map((e) => ({ ...e, selected: e.id === edgeId })));
    const edge = edgesRef.current.find((e) => e.id === edgeId);
    if (!edge) return;
    const src = nodesRef.current.find((n) => n.id === edge.source);
    const dst = nodesRef.current.find((n) => n.id === edge.target);
    if (!src || !dst) return;
    const midX = (src.position.x + dst.position.x) / 2 + 75;
    const midY = (src.position.y + dst.position.y) / 2 + 25;
    void rfInstance.current?.setCenter(midX, midY, { zoom: 1.05, duration: 350 });
  }

  const wsDotColor = wsStatus === 'connected' ? '#10b981' : wsStatus === 'connecting' ? '#fbbf24' : '#f87171';
  const wsDotTitle = wsStatus === 'connected' ? 'WS: Conectado' : wsStatus === 'connecting' ? 'WS: Conectando...' : 'WS: Desconectado';

  return (
    <div className="flex h-full overflow-hidden" style={pendingConn ? { cursor: 'crosshair' } : undefined}>
      <div className="flex flex-1 flex-col overflow-hidden">
        <div style={{ position: 'relative' }}>
          <WorkspaceToolbar
            activeWorkspace={Boolean(activeWorkspace)}
            onLoadLayouts={() => setLoadModalOpen(true)}
            onRedo={redoCanvas}
            onReconcile={() => void reconcile()}
            onSaveNew={() => openSaveWorkspaceModal('create')}
            onUndo={undoCanvas}
            onUpdateLayout={() => openSaveWorkspaceModal('update')}
            onCompareVersions={activeWorkspace ? () => setVersionDiffOpen(true) : undefined}
            canRedo={history.future.length > 0}
            canUndo={history.past.length > 0}
          />
          {/* WebSocket status dot */}
          <div
            title={wsDotTitle}
            style={{
              position: 'absolute',
              right: 10,
              top: '50%',
              transform: 'translateY(-50%)',
              display: 'flex',
              alignItems: 'center',
              gap: 5,
              fontSize: 10,
              color: 'var(--tx-3)',
              userSelect: 'none',
            }}
          >
            <span
              style={{
                width: 7,
                height: 7,
                borderRadius: '50%',
                background: wsDotColor,
                display: 'inline-block',
                boxShadow: wsStatus === 'connected' ? `0 0 6px ${wsDotColor}` : 'none',
              }}
            />
            <span style={{ display: 'none' }}>{wsStatus}</span>
          </div>
        </div>

        {/* Gross Error Panel (shown after reconciliation) */}
        {reconcileResult && lastMeasurements.length > 0 && grossErrorOpen && (
          <div style={{ padding: '8px 12px', background: 'var(--bg)', borderBottom: '1px solid var(--border)', overflowY: 'auto', maxHeight: 240 }}>
            <GrossErrorPanel
              result={reconcileResult}
              tagNames={edgeNames}
              measurements={lastMeasurements}
            />
          </div>
        )}
        {reconcileResult && lastMeasurements.length > 0 && (
          <div style={{ display: 'flex', justifyContent: 'flex-end', padding: '3px 12px', background: 'var(--surface)', borderBottom: '1px solid var(--border)' }}>
            <button
              type="button"
              onClick={() => setGrossErrorOpen((v) => !v)}
              style={{
                fontSize: 10,
                color: grossErrorOpen ? 'var(--accent)' : 'var(--tx-3)',
                background: 'transparent',
                border: 'none',
                cursor: 'pointer',
                padding: '2px 6px',
                fontWeight: 600,
                textTransform: 'uppercase',
                letterSpacing: '0.1em',
              }}
            >
              {grossErrorOpen ? 'Ocultar analise de erro grosseiro' : 'Analise de erro grosseiro'}
            </button>
          </div>
        )}

        <CanvasToolsPanel
          hasReconcileResult={Boolean(reconcileResult)}
          onAddNode={addToolbarNode}
          onAutoLayout={autoLayoutPlant}
          onClearReconciliation={clearReconciliationResults}
          onCopyMatrixCSV={() => void copyMatrixCSV()}
          onExportJSON={exportTopologyJSON}
          onFileUpload={handleFileUpload}
          onFitView={() => rfInstance.current?.fitView({ padding: 0.16 })}
          onToggleSidebar={() => setSidebarVisible((visible) => !visible)}
          onToggleSummary={() => setSummaryVisible((visible) => !visible)}
          onValidateTopology={validateTopology}
          pendingConnection={Boolean(pendingConn)}
          sidebarVisible={sidebarVisible}
          summaryVisible={summaryVisible}
        />

        <div ref={wrapperRef} className="relative flex-1 overflow-hidden">
          <ReactFlow
            nodes={nodes}
            edges={edges}
            nodeTypes={nodeTypes}
            onNodesChange={handleNodesChange}
            onEdgesChange={handleEdgesChange}
            onConnect={onConnect}
            onNodeMouseEnter={onNodeMouseEnter}
            onNodeMouseLeave={onNodeMouseLeave}
            onNodeClick={onNodeClick}
            onNodeDoubleClick={onNodeDoubleClick}
            onNodeContextMenu={onNodeContextMenu}
            onEdgeDoubleClick={onEdgeDoubleClick}
            onEdgeClick={onEdgeClick}
            onPaneClick={onPaneClick}
            onPaneContextMenu={onPaneContextMenu}
            onNodeDragStop={recordCanvasSnapshot}
            onEdgesDelete={recordCanvasSnapshot}
            onNodesDelete={recordCanvasSnapshot}
            onSelectionDragStop={recordCanvasSnapshot}
            onInit={(instance) => { rfInstance.current = instance; }}
            fitView
            style={{ background: 'var(--canvas-bg)' }}
          >
            <Controls />
            <Background variant={BackgroundVariant.Dots} gap={20} size={1} color="var(--canvas-dot)" />
          </ReactFlow>
        </div>
      </div>

      {sidebarVisible && (
        <WorkspaceSidebar
          edges={edges}
          matrix={adjacencyMatrix}
          onSelectEdge={focusEdge}
          selectedEdgeId={selectedEdgeId}
          status={status}
          summaryVisible={summaryVisible}
          reconcileResult={reconcileResult}
        />
      )}

      {pendingConn && <GhostWire conn={pendingConn} />}

      {paneMenu && (
        <PaneMenu
          x={paneMenu.x}
          y={paneMenu.y}
          onAdd={addNodeAtPaneMenu}
          onClose={() => setPaneMenu(null)}
        />
      )}

      {nodeMenu && (
        <NodeMenu
          x={nodeMenu.x}
          y={nodeMenu.y}
          onRename={() => renameNode(nodeMenu.nodeId)}
          onDelete={() => deleteNode(nodeMenu.nodeId)}
          onClose={() => setNodeMenu(null)}
        />
      )}

      {edgeModal && (
        <EdgeModal
          state={edgeModal}
          onChange={(p) => setEdgeModal((prev) => prev ? { ...prev, ...p } : prev)}
          onConfirm={confirmEdge}
          onCancel={() => setEdgeModal(null)}
        />
      )}

      {saveModalOpen && (
        <WorkspaceSaveModal
          draft={workspaceDraft}
          isSaving={saveWorkspaceMutation.isPending}
          onCancel={() => setSaveModalOpen(false)}
          onChange={setWorkspaceDraft}
          onConfirm={() => void saveWorkspace()}
        />
      )}

      {loadModalOpen && (
        <WorkspaceLoadModal
          isDeleting={deleteWorkspaceMutation.isPending}
          isLoading={workspacesLoading}
          onCancel={() => setLoadModalOpen(false)}
          onDelete={(workspace) => void deleteWorkspace(workspace)}
          onLoad={loadWorkspace}
          workspaces={workspaces}
        />
      )}

      {versionDiffOpen && activeWorkspace?.id !== undefined && (
        <WorkspaceVersionDiffModal
          workspaceId={activeWorkspace.id}
          onCancel={() => setVersionDiffOpen(false)}
        />
      )}
    </div>
  );
}
