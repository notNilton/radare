import { ChangeEvent, useCallback, useEffect, useMemo, useRef, useState } from 'react';
import {
  Check,
  CheckCircle2,
  Copy,
  Download,
  Eye,
  EyeOff,
  FileImage,
  FolderOpen,
  LayoutGrid,
  Maximize2,
  Pencil,
  Play,
  Plus,
  RotateCcw,
  Upload,
} from 'lucide-react';
import { addEdge, MarkerType, type Connection, type Edge, type Node } from '@xyflow/react';
import { getErrorMessage } from '../../../lib/api-client';
import { queryClient } from '../../../lib/query-client';
import { saveReconciliationEntry } from '../../../lib/reconciliation-storage';
import { useReconcile } from '../../../hooks/useReconcile';
import { useWebSocket } from '../../../hooks/useWebSocket';
import { useDeleteWorkspace, useSaveWorkspace, useWorkspaces } from '../../../hooks/useWorkspaces';
import { GrossErrorPanel } from '../../../components/GrossErrorPanel';
import type { ReconcileResult, Workspace } from '../../../types';
import { EdgeModal } from './components/EdgeModal';
import { FlowNode } from './components/FlowNode';
import { NodeMenu, PaneMenu } from './components/ContextMenus';
import { WorkspaceSidebar } from './components/WorkspaceSidebar';
import { WorkspaceToolbar } from './components/WorkspaceToolbar';
import { WorkspaceLoadModal, WorkspaceSaveModal, WorkspaceVersionDiffModal } from './components/WorkspaceModals';
import { formatEdgeLabel, generateEdgeName, getCorrectionHeatmapStyle, makeNode, nextNodeId, syncNodeSeq } from './flowUtils';
import { computeOrganicLayout } from './layoutEngine';
import { PIDCanvas, type PIDCanvasHandle } from './pid/PIDCanvas';
import { initialEdges, initialNodes } from './presets';
import type { EdgeModalState, FlowEdgeData, FlowNodeData, WorkspaceDraft } from './types';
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
  editMode,
  hasReconcileResult,
  onAddNode,
  onAutoLayout,
  onClearReconciliation,
  onCopyMatrixCSV,
  onExportJSON,
  onExportSVG,
  onFileUpload,
  onFitView,
  onLoadLayouts,
  onReconcile,
  onToggleEditMode,
  onToggleSidebar,
  onToggleSummary,
  onValidateTopology,
  sidebarVisible,
  summaryVisible,
}: {
  editMode: boolean;
  hasReconcileResult: boolean;
  onAddNode: (kind: 'process' | 'boundary') => void;
  onAutoLayout: () => void;
  onClearReconciliation: () => void;
  onCopyMatrixCSV: () => void;
  onExportJSON: () => void;
  onExportSVG: () => void;
  onFileUpload: (event: ChangeEvent<HTMLInputElement>) => void;
  onFitView: () => void;
  onLoadLayouts: () => void;
  onReconcile: () => void;
  onToggleEditMode: () => void;
  onToggleSidebar: () => void;
  onToggleSummary: () => void;
  onValidateTopology: () => void;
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
  const btnPrimary: React.CSSProperties = {
    ...btn,
    border: '1px solid var(--accent-bd)',
    background: 'var(--accent-bg)',
    color: 'var(--accent)',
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

  if (!editMode) {
    return (
      <div
        style={{
          display: 'flex',
          alignItems: 'center',
          gap: 5,
          padding: '5px 10px',
          borderBottom: '1px solid var(--border)',
          background: 'var(--surface)',
          overflowX: 'auto',
          flexShrink: 0,
        }}
      >
        <span style={groupLabel}>Operação</span>
        <button type="button" style={btnPrimary} onClick={onReconcile} title="Executar reconciliação de dados">
          <Play size={12} />Reconciliar
        </button>
        <button type="button" style={btn} onClick={onLoadLayouts} title="Carregar layout salvo">
          <FolderOpen size={12} />Carregar
        </button>
        <button type="button" style={btn} onClick={onFitView} title="Centralizar planta">
          <Maximize2 size={12} />Centralizar
        </button>
        <button type="button" style={btn} onClick={onExportSVG} title="Exportar P&ID em SVG">
          <FileImage size={12} />Exportar SVG
        </button>

        <span style={divider} aria-hidden="true" />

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

        <button
          type="button"
          style={{ ...btn, marginLeft: 'auto' }}
          onClick={onToggleEditMode}
          title="Alternar para modo de edição de topologia"
        >
          <Pencil size={12} />Editar Topologia
        </button>
      </div>
    );
  }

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
        <Upload size={12} />Exportar JSON
      </button>
      <button type="button" style={btn} onClick={onExportSVG} title="Exportar P&ID em SVG">
        <FileImage size={12} />Exportar SVG
      </button>
      <button type="button" style={btn} onClick={onCopyMatrixCSV} title="Copiar matriz de incidência (CSV)">
        <Copy size={12} />Matriz CSV
      </button>

      <span style={divider} aria-hidden="true" />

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

      <button
        type="button"
        style={{ ...btnPrimary, marginLeft: 'auto' }}
        onClick={onToggleEditMode}
        title="Retornar ao modo de operação"
      >
        <Check size={12} />Concluir Edição
      </button>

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
  const [nodes, setNodes] = useState<Node<FlowNodeData>[]>(initialNodes);
  const [edges, setEdges] = useState<Edge<FlowEdgeData>[]>(initialEdges);
  const [editMode, setEditMode] = useState(false);
  const [status, setStatus] = useState<string | null>(null);
  const [reconcileResult, setReconcileResult] = useState<ReconcileResult | null>(null);
  const [sidebarVisible, setSidebarVisible] = useState(true);
  const [summaryVisible, setSummaryVisible] = useState(true);
  const [edgeModal, setEdgeModal] = useState<EdgeModalState | null>(null);
  const [paneMenu, setPaneMenu] = useState<{ x: number; y: number; flowX: number; flowY: number } | null>(null);
  const [nodeMenu, setNodeMenu] = useState<{ x: number; y: number; nodeId: string } | null>(null);
  const [saveModalOpen, setSaveModalOpen] = useState(false);
  const [loadModalOpen, setLoadModalOpen] = useState(false);
  const [workspaceDraft, setWorkspaceDraft] = useState<WorkspaceDraft>({ description: '', name: '' });
  const [activeWorkspace, setActiveWorkspace] = useState<WorkspaceDraft | null>(null);
  const [selectedEdgeId, setSelectedEdgeId] = useState<string | null>(null);
  const [versionDiffOpen, setVersionDiffOpen] = useState(false);
  const [history, setHistory] = useState<{ past: CanvasSnapshot[]; future: CanvasSnapshot[] }>({ past: [], future: [] });

  const pidCanvasRef = useRef<PIDCanvasHandle | null>(null);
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

    window.requestAnimationFrame(() => {
      if (viewport) {
        pidCanvasRef.current?.setViewport(viewport);
      } else {
        pidCanvasRef.current?.fitView();
      }
    });
  }, [workspaces, workspacesLoading]);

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
  }, [history.past]);

  const redoCanvas = useCallback(() => {
    const next = history.future[0];
    if (!next) return;

    setHistory((current) => ({
      past: [...current.past, cloneCanvas(nodesRef.current, edgesRef.current)].slice(0, 50),
      future: current.future.slice(1),
    }));
    setNodes(next.nodes);
    setEdges(next.edges);
    setSelectedEdgeId(null);
  }, [history.future]);

  const openEdgeModal = useCallback((params: Edge | Connection) => {
    const existing = 'id' in params ? edges.find((edge) => edge.id === (params as Edge).id) : undefined;
    setEdgeModal({
      params,
      name: existing?.data?.name ?? generateEdgeName(),
      value: String(existing?.data?.value ?? 100),
      tolerance: String(existing?.data?.tolerance ?? 0.05),
    });
  }, [edges]);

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
  }, [edgeModal, edges, recordCanvasSnapshot]);

  const handleNodePositionChange = useCallback((nodeId: string, position: { x: number; y: number }) => {
    setNodes((cur) => cur.map((node) => (node.id === nodeId ? { ...node, position } : node)));
  }, []);

  const handleNodeDoubleClick = useCallback((e: React.MouseEvent, nodeId: string) => {
    setNodeMenu({ x: e.clientX, y: e.clientY, nodeId });
  }, []);

  const handlePaneContextMenu = useCallback((e: React.MouseEvent, flowPos: { x: number; y: number }) => {
    setPaneMenu({ x: e.clientX, y: e.clientY, flowX: flowPos.x, flowY: flowPos.y });
  }, []);

  const addNodeAtPaneMenu = useCallback(() => {
    if (!paneMenu) return;
    const id = nextNodeId();
    recordCanvasSnapshot();
    setNodes((cur) => [...cur, makeNode(id, paneMenu.flowX, paneMenu.flowY)]);
  }, [paneMenu, recordCanvasSnapshot]);

  const renameNode = useCallback((nodeId: string) => {
    const node = nodes.find((n) => n.id === nodeId);
    const next = window.prompt('Nome do nó:', node?.data.label ?? '');
    if (!next) return;
    recordCanvasSnapshot();
    setNodes((cur) => cur.map((n) => n.id === nodeId ? { ...n, data: { ...n.data, label: next } } : n));
  }, [nodes, recordCanvasSnapshot]);

  const deleteNode = useCallback((nodeId: string) => {
    recordCanvasSnapshot();
    setNodes((cur) => cur.filter((node) => node.id !== nodeId));
    setEdges((cur) => cur.filter((edge) => edge.source !== nodeId && edge.target !== nodeId));
  }, [recordCanvasSnapshot]);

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
    if (!workspaceDraft.name.trim()) {
      setStatus('Nome do layout é obrigatório.');
      return;
    }

    try {
      const saved = await saveWorkspaceMutation.mutateAsync({
        id: workspaceDraft.id,
        name: workspaceDraft.name.trim(),
        description: workspaceDraft.description.trim(),
        data: createWorkspaceFlowData({
          nodes: nodesRef.current,
          edges: edgesRef.current,
          viewport: pidCanvasRef.current?.getViewport(),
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

    window.requestAnimationFrame(() => {
      if (viewport) {
        pidCanvasRef.current?.setViewport(viewport);
      } else {
        pidCanvasRef.current?.fitView();
      }
    });
  }

  function autoLayoutPlant() {
    if (nodes.length === 0) return;
    recordCanvasSnapshot();
    const { nodes: laidOutNodes, edges: laidOutEdges } = computeOrganicLayout(nodes, edges);
    setNodes(laidOutNodes);
    setEdges(laidOutEdges);
    setStatus('Planta organizada (Sugiyama + minimização de cruzamentos).');
    window.requestAnimationFrame(() => {
      pidCanvasRef.current?.fitView();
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

  function exportPlantSVG() {
    const slug = (activeWorkspace?.name || 'radare-pid').toLowerCase().replace(/[^a-z0-9]+/g, '-');
    pidCanvasRef.current?.exportSVG(`${slug}.svg`);
    setStatus('Diagrama P&ID exportado em SVG.');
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

  function focusEdge(edgeId: string) {
    setSelectedEdgeId(edgeId);
    setEdges((prev) => prev.map((e) => ({ ...e, selected: e.id === edgeId })));
    const edge = edgesRef.current.find((e) => e.id === edgeId);
    if (!edge) return;
    const src = nodesRef.current.find((n) => n.id === edge.source);
    const dst = nodesRef.current.find((n) => n.id === edge.target);
    if (!src || !dst) return;
    const midX = (src.position.x + dst.position.x) / 2 + 80;
    const midY = (src.position.y + dst.position.y) / 2 + 40;
    pidCanvasRef.current?.setCenter(midX, midY, 1.05);
  }

  const wsDotColor = wsStatus === 'connected' ? '#10b981' : wsStatus === 'connecting' ? '#fbbf24' : '#f87171';
  const wsDotTitle = wsStatus === 'connected' ? 'WS: Conectado' : wsStatus === 'connecting' ? 'WS: Conectando...' : 'WS: Desconectado';

  return (
    <div className="flex h-full overflow-hidden">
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
          editMode={editMode}
          hasReconcileResult={Boolean(reconcileResult)}
          onAddNode={addToolbarNode}
          onAutoLayout={autoLayoutPlant}
          onClearReconciliation={clearReconciliationResults}
          onCopyMatrixCSV={() => void copyMatrixCSV()}
          onExportJSON={exportTopologyJSON}
          onExportSVG={exportPlantSVG}
          onFileUpload={handleFileUpload}
          onFitView={() => pidCanvasRef.current?.fitView()}
          onLoadLayouts={() => setLoadModalOpen(true)}
          onReconcile={() => void reconcile()}
          onToggleEditMode={() => setEditMode((prev) => !prev)}
          onToggleSidebar={() => setSidebarVisible((visible) => !visible)}
          onToggleSummary={() => setSummaryVisible((visible) => !visible)}
          onValidateTopology={validateTopology}
          sidebarVisible={sidebarVisible}
          summaryVisible={summaryVisible}
        />

        <div className="relative flex-1 overflow-hidden">
          <PIDCanvas
            ref={pidCanvasRef}
            nodes={nodes}
            edges={edges}
            editMode={editMode}
            selectedEdgeId={selectedEdgeId}
            onSelectEdge={setSelectedEdgeId}
            onEdgeDoubleClick={openEdgeModal}
            onNodePositionChange={handleNodePositionChange}
            onNodeDragStart={recordCanvasSnapshot}
            onNodeDoubleClick={handleNodeDoubleClick}
            onPaneContextMenu={handlePaneContextMenu}
            onConnectPorts={openEdgeModal}
          />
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
