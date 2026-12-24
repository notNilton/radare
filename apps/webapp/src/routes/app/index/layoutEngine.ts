import type { Edge, Node } from '@xyflow/react';
import type { FlowEdgeData, FlowNodeData } from './types';

export const EDGE_LABEL_PROPS = {
  labelShowBg: true,
  labelBgStyle: {
    fill: 'var(--canvas-bg)',
    fillOpacity: 0.96,
    stroke: 'var(--border)',
    strokeWidth: 1,
  },
  labelBgPadding: [6, 3] as [number, number],
  labelBgBorderRadius: 4,
  labelStyle: {
    fontSize: 10,
    fontWeight: 600,
    fill: 'var(--tx-2)',
  },
};

const X_STEP = 440;
const Y_STEP = 210;

/**
 * Sugiyama-inspired layered layout for industrial process topologies:
 * 1. DFS back-edge detection to handle recycle loops cleanly.
 * 2. Longest-path rank assignment on the remaining DAG.
 * 3. Barycenter crossing minimization (forward/backward sweeps).
 * 4. Coordinate assignment with generous spacing (440px x 210px).
 * 5. Monotonic handle slot assignment (sorted by neighbor Y) + opaque pill labels.
 */
export function computeOrganicLayout(
  nodes: Node<FlowNodeData>[],
  edges: Edge<FlowEdgeData>[],
): { nodes: Node<FlowNodeData>[]; edges: Edge<FlowEdgeData>[] } {
  if (nodes.length === 0) return { nodes, edges };

  const nodeIds = nodes.map((n) => n.id);
  const nodeSet = new Set(nodeIds);

  // 1. Identify back-edges (recycle loops) via DFS from source nodes
  const rawAdj = new Map<string, string[]>();
  const rawInDeg = new Map<string, number>();
  for (const id of nodeIds) {
    rawAdj.set(id, []);
    rawInDeg.set(id, 0);
  }
  for (const e of edges) {
    if (!nodeSet.has(e.source) || !nodeSet.has(e.target)) continue;
    rawAdj.get(e.source)!.push(e.target);
    rawInDeg.set(e.target, (rawInDeg.get(e.target) ?? 0) + 1);
  }

  const backEdges = new Set<string>();
  const state = new Map<string, 0 | 1 | 2>(); // 0=unvisited, 1=visiting, 2=done
  for (const id of nodeIds) state.set(id, 0);

  function dfs(u: string) {
    state.set(u, 1);
    for (const e of edges) {
      if (e.source !== u || !nodeSet.has(e.target)) continue;
      const vState = state.get(e.target) ?? 0;
      if (vState === 1) {
        backEdges.add(e.id);
      } else if (vState === 0) {
        dfs(e.target);
      }
    }
    state.set(u, 2);
  }

  // Start DFS from zero-indegree roots first, then any remaining components
  for (const id of nodeIds) {
    if ((rawInDeg.get(id) ?? 0) === 0 && state.get(id) === 0) dfs(id);
  }
  for (const id of nodeIds) {
    if (state.get(id) === 0) dfs(id);
  }

  // 2. Build DAG & assign longest-path ranks
  const dagAdj = new Map<string, string[]>();
  const dagRev = new Map<string, string[]>();
  const inDeg = new Map<string, number>();
  const throughput = new Map<string, number>();

  for (const id of nodeIds) {
    dagAdj.set(id, []);
    dagRev.set(id, []);
    inDeg.set(id, 0);
    throughput.set(id, 0);
  }
  for (const e of edges) {
    if (!nodeSet.has(e.source) || !nodeSet.has(e.target)) continue;
    const val = Math.abs(e.data?.value ?? 1);
    throughput.set(e.source, (throughput.get(e.source) ?? 0) + val);
    throughput.set(e.target, (throughput.get(e.target) ?? 0) + val);
    if (backEdges.has(e.id)) continue;
    dagAdj.get(e.source)!.push(e.target);
    dagRev.get(e.target)!.push(e.source);
    inDeg.set(e.target, (inDeg.get(e.target) ?? 0) + 1);
  }

  const rank = new Map<string, number>();
  const queue: string[] = [];
  for (const id of nodeIds) {
    rank.set(id, 0);
    if ((inDeg.get(id) ?? 0) === 0) queue.push(id);
  }
  while (queue.length > 0) {
    const u = queue.shift()!;
    const rU = rank.get(u) ?? 0;
    for (const v of dagAdj.get(u) ?? []) {
      if ((rank.get(v) ?? 0) < rU + 1) rank.set(v, rU + 1);
      const next = (inDeg.get(v) ?? 1) - 1;
      inDeg.set(v, next);
      if (next <= 0) queue.push(v);
    }
  }

  // Group into layers
  let maxRank = 0;
  const layers = new Map<number, string[]>();
  for (const id of nodeIds) {
    const r = rank.get(id) ?? 0;
    if (r > maxRank) maxRank = r;
    if (!layers.has(r)) layers.set(r, []);
    layers.get(r)!.push(id);
  }

  // Initial layer order by throughput (highest first)
  for (let r = 0; r <= maxRank; r++) {
    const layer = layers.get(r) ?? [];
    layer.sort((a, b) => (throughput.get(b) ?? 0) - (throughput.get(a) ?? 0));
    layers.set(r, layer);
  }

  // 3. Barycenter crossing minimization (6 sweeps)
  const orderIdx = new Map<string, number>();
  const refreshOrderIdx = () => {
    for (let r = 0; r <= maxRank; r++) {
      (layers.get(r) ?? []).forEach((id, idx) => orderIdx.set(id, idx));
    }
  };
  refreshOrderIdx();

  for (let sweep = 0; sweep < 6; sweep++) {
    // Forward pass
    for (let r = 1; r <= maxRank; r++) {
      const layer = layers.get(r) ?? [];
      layer.sort((a, b) => {
        const parentsA = dagRev.get(a) ?? [];
        const parentsB = dagRev.get(b) ?? [];
        const baryA = parentsA.length
          ? parentsA.reduce((s, p) => s + (orderIdx.get(p) ?? 0), 0) / parentsA.length
          : orderIdx.get(a) ?? 0;
        const baryB = parentsB.length
          ? parentsB.reduce((s, p) => s + (orderIdx.get(p) ?? 0), 0) / parentsB.length
          : orderIdx.get(b) ?? 0;
        if (Math.abs(baryA - baryB) > 1e-6) return baryA - baryB;
        return (throughput.get(b) ?? 0) - (throughput.get(a) ?? 0);
      });
      refreshOrderIdx();
    }
    // Backward pass
    for (let r = maxRank - 1; r >= 0; r--) {
      const layer = layers.get(r) ?? [];
      layer.sort((a, b) => {
        const childrenA = dagAdj.get(a) ?? [];
        const childrenB = dagAdj.get(b) ?? [];
        const baryA = childrenA.length
          ? childrenA.reduce((s, c) => s + (orderIdx.get(c) ?? 0), 0) / childrenA.length
          : orderIdx.get(a) ?? 0;
        const baryB = childrenB.length
          ? childrenB.reduce((s, c) => s + (orderIdx.get(c) ?? 0), 0) / childrenB.length
          : orderIdx.get(b) ?? 0;
        if (Math.abs(baryA - baryB) > 1e-6) return baryA - baryB;
        return (throughput.get(b) ?? 0) - (throughput.get(a) ?? 0);
      });
      refreshOrderIdx();
    }
  }

  // 4. Assign centered coordinates
  const posMap = new Map<string, { x: number; y: number }>();
  for (let r = 0; r <= maxRank; r++) {
    const layer = layers.get(r) ?? [];
    const startY = 140 - ((layer.length - 1) * Y_STEP) / 2;
    layer.forEach((id, idx) => {
      posMap.set(id, {
        x: r * X_STEP - 640,
        y: Math.round(startY + idx * Y_STEP),
      });
    });
  }

  const nextNodes = nodes.map((n) => ({
    ...n,
    position: posMap.get(n.id) ?? n.position,
  }));

  // 5. Monotonic handle slot assignment (eliminates handle-level wire crossings)
  const outBySource = new Map<string, Edge<FlowEdgeData>[]>();
  const inByTarget = new Map<string, Edge<FlowEdgeData>[]>();
  for (const e of edges) {
    if (!outBySource.has(e.source)) outBySource.set(e.source, []);
    outBySource.get(e.source)!.push(e);
    if (!inByTarget.has(e.target)) inByTarget.set(e.target, []);
    inByTarget.get(e.target)!.push(e);
  }

  const sourceSlot = new Map<string, string>();
  for (const [, list] of outBySource.entries()) {
    list.sort((a, b) => (posMap.get(a.target)?.y ?? 0) - (posMap.get(b.target)?.y ?? 0));
    list.forEach((e, idx) => sourceSlot.set(e.id, `s-${idx}`));
  }

  const targetSlot = new Map<string, string>();
  for (const [, list] of inByTarget.entries()) {
    list.sort((a, b) => (posMap.get(a.source)?.y ?? 0) - (posMap.get(b.source)?.y ?? 0));
    list.forEach((e, idx) => targetSlot.set(e.id, `t-${idx}`));
  }

  const nextEdges = edges.map((e) => {
    const srcX = posMap.get(e.source)?.x ?? 0;
    const dstX = posMap.get(e.target)?.x ?? 0;
    const isBackward = dstX <= srcX;
    return {
      ...e,
      ...EDGE_LABEL_PROPS,
      sourceHandle: sourceSlot.get(e.id) ?? e.sourceHandle ?? 's-0',
      targetHandle: targetSlot.get(e.id) ?? e.targetHandle ?? 't-0',
      pathOptions: isBackward ? { offset: 48, borderRadius: 12 } : { offset: 24, borderRadius: 8 },
    };
  });

  return { nodes: nextNodes, edges: nextEdges };
}
