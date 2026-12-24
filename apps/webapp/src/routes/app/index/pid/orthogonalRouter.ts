export type Point = { x: number; y: number };

export type NodeBox = {
  id: string;
  x: number;
  y: number;
  width: number;
  height: number;
};

export type RoutedEdge = {
  id: string;
  pathD: string;
  points: Point[];
  labelPoint: Point;
  isRecycle: boolean;
};

export type EdgeInput = {
  id: string;
  source: string;
  target: string;
  sourceHandle?: string | null;
  targetHandle?: string | null;
};

type Rect = {
  left: number;
  right: number;
  top: number;
  bottom: number;
};

type VerticalSegment = {
  edgeId: string;
  x: number;
  yMin: number;
  yMax: number;
};

const OBSTACLE_PADDING = 18;
const STUB_BASE_OFFSET = 22;
const STUB_LANE_STEP = 14;
const RECYCLE_DY_THRESHOLD = 140;
const RECYCLE_ARCH_CLEARANCE = 28;
const JUMP_RADIUS = 5;
const BEND_PENALTY = 25;
const EPS = 1e-4;

function nodeCenterY(node: NodeBox): number {
  return node.y + node.height / 2;
}

function distributePortY(node: NodeBox, index: number, total: number): number {
  if (total <= 1) {
    return node.y + node.height / 2;
  }
  return node.y + ((index + 1) / (total + 1)) * node.height;
}

function simplifyCollinearPoints(points: Point[]): Point[] {
  if (points.length <= 2) return points;
  const deduped: Point[] = [points[0]];
  for (let i = 1; i < points.length; i++) {
    const prev = deduped[deduped.length - 1];
    const curr = points[i];
    if (Math.hypot(curr.x - prev.x, curr.y - prev.y) > EPS) {
      deduped.push(curr);
    }
  }
  if (deduped.length <= 2) return deduped;

  const result: Point[] = [deduped[0]];
  for (let i = 1; i < deduped.length - 1; i++) {
    const a = result[result.length - 1];
    const b = deduped[i];
    const c = deduped[i + 1];
    const sameX = Math.abs(a.x - b.x) < EPS && Math.abs(b.x - c.x) < EPS;
    const sameY = Math.abs(a.y - b.y) < EPS && Math.abs(b.y - c.y) < EPS;
    if (!sameX && !sameY) {
      result.push(b);
    }
  }
  result.push(deduped[deduped.length - 1]);
  return result;
}

function uniqueSorted(values: number[]): number[] {
  const sorted = [...values].sort((a, b) => a - b);
  const out: number[] = [];
  for (const v of sorted) {
    if (out.length === 0 || Math.abs(v - out[out.length - 1]) > EPS) {
      out.push(v);
    }
  }
  return out;
}

function horizontalBlocked(x1: number, x2: number, y: number, obstacles: Rect[]): boolean {
  const minX = Math.min(x1, x2);
  const maxX = Math.max(x1, x2);
  if (maxX - minX < EPS) return false;
  for (const obs of obstacles) {
    if (y > obs.top + EPS && y < obs.bottom - EPS && maxX > obs.left + EPS && minX < obs.right - EPS) {
      return true;
    }
  }
  return false;
}

function verticalBlocked(x: number, y1: number, y2: number, obstacles: Rect[]): boolean {
  const minY = Math.min(y1, y2);
  const maxY = Math.max(y1, y2);
  if (maxY - minY < EPS) return false;
  for (const obs of obstacles) {
    if (x > obs.left + EPS && x < obs.right - EPS && maxY > obs.top + EPS && minY < obs.bottom - EPS) {
      return true;
    }
  }
  return false;
}

function findIndex(arr: number[], value: number): number {
  let bestIdx = 0;
  let bestDist = Infinity;
  for (let i = 0; i < arr.length; i++) {
    const d = Math.abs(arr[i] - value);
    if (d < bestDist) {
      bestDist = d;
      bestIdx = i;
    }
  }
  return bestIdx;
}

type Dir = 0 | 1 | 2; // 0 = none, 1 = H, 2 = V

function routeOrthogonalAStar(
  start: Point,
  end: Point,
  obstacles: Rect[],
  fallbackObstacles: Rect[]
): Point[] {
  const runSearch = (obsList: Rect[]): Point[] | null => {
    const xsRaw: number[] = [start.x, end.x, (start.x + end.x) / 2];
    const ysRaw: number[] = [start.y, end.y, (start.y + end.y) / 2];
    for (const obs of obsList) {
      xsRaw.push(obs.left, obs.right);
      ysRaw.push(obs.top, obs.bottom);
    }
    const xs = uniqueSorted(xsRaw);
    const ys = uniqueSorted(ysRaw);
    const nx = xs.length;
    const ny = ys.length;

    const sx = findIndex(xs, start.x);
    const sy = findIndex(ys, start.y);
    const ex = findIndex(xs, end.x);
    const ey = findIndex(ys, end.y);

    if (sx === ex && sy === ey) {
      return [start, end];
    }

    const totalStates = nx * ny * 3;
    const gScore = new Float64Array(totalStates).fill(Infinity);
    const parent = new Int32Array(totalStates).fill(-1);
    const closed = new Uint8Array(totalStates);

    const encode = (ix: number, iy: number, dir: Dir): number => (iy * nx + ix) * 3 + dir;

    type HeapItem = { state: number; f: number; g: number };
    const heap: HeapItem[] = [];
    const pushHeap = (item: HeapItem) => {
      heap.push(item);
      let i = heap.length - 1;
      while (i > 0) {
        const p = (i - 1) >> 1;
        if (heap[p].f <= heap[i].f) break;
        [heap[p], heap[i]] = [heap[i], heap[p]];
        i = p;
      }
    };
    const popHeap = (): HeapItem | undefined => {
      if (heap.length === 0) return undefined;
      const top = heap[0];
      const last = heap.pop()!;
      if (heap.length > 0) {
        heap[0] = last;
        let i = 0;
        const n = heap.length;
        while (true) {
          let smallest = i;
          const l = 2 * i + 1;
          const r = 2 * i + 2;
          if (l < n && heap[l].f < heap[smallest].f) smallest = l;
          if (r < n && heap[r].f < heap[smallest].f) smallest = r;
          if (smallest === i) break;
          [heap[i], heap[smallest]] = [heap[smallest], heap[i]];
          i = smallest;
        }
      }
      return top;
    };

    const startState = encode(sx, sy, 1);
    gScore[startState] = 0;
    const h0 = Math.abs(xs[sx] - xs[ex]) + Math.abs(ys[sy] - ys[ey]);
    pushHeap({ state: startState, f: h0, g: 0 });

    let goalState = -1;

    while (heap.length > 0) {
      const curr = popHeap()!;
      if (closed[curr.state]) continue;
      closed[curr.state] = 1;

      const dir = (curr.state % 3) as Dir;
      const cell = (curr.state - dir) / 3;
      const ix = cell % nx;
      const iy = (cell - ix) / nx;

      if (ix === ex && iy === ey) {
        goalState = curr.state;
        break;
      }

      const cx = xs[ix];
      const cy = ys[iy];

      // Explore 4 orthogonal neighbors
      const neighbors: Array<{ nix: number; niy: number; ndir: Dir }> = [];
      if (ix > 0) neighbors.push({ nix: ix - 1, niy: iy, ndir: 1 });
      if (ix + 1 < nx) neighbors.push({ nix: ix + 1, niy: iy, ndir: 1 });
      if (iy > 0) neighbors.push({ nix: ix, niy: iy - 1, ndir: 2 });
      if (iy + 1 < ny) neighbors.push({ nix: ix, niy: iy + 1, ndir: 2 });

      for (const { nix, niy, ndir } of neighbors) {
        const nState = encode(nix, niy, ndir);
        if (closed[nState]) continue;

        const nxp = xs[nix];
        const nyp = ys[niy];

        if (ndir === 1) {
          if (horizontalBlocked(cx, nxp, cy, obsList)) continue;
        } else {
          if (verticalBlocked(cx, cy, nyp, obsList)) continue;
        }

        const stepDist = Math.abs(nxp - cx) + Math.abs(nyp - cy);
        const bendCost = dir !== 0 && dir !== ndir ? BEND_PENALTY : 0;
        const exitBendCost = nix === ex && niy === ey && ndir === 2 ? BEND_PENALTY : 0;
        const earlyTurnBias = ndir === 2 ? 0.001 * Math.abs(nxp - start.x) : 0;
        const ng = curr.g + stepDist + bendCost + exitBendCost + earlyTurnBias;

        if (ng < gScore[nState]) {
          gScore[nState] = ng;
          parent[nState] = curr.state;
          const h = Math.abs(nxp - xs[ex]) + Math.abs(nyp - ys[ey]);
          pushHeap({ state: nState, f: ng + h, g: ng });
        }
      }
    }

    if (goalState === -1) return null;

    const path: Point[] = [];
    let trace = goalState;
    while (trace !== -1) {
      const d = trace % 3;
      const cell = (trace - d) / 3;
      const ix = cell % nx;
      const iy = (cell - ix) / nx;
      path.push({ x: xs[ix], y: ys[iy] });
      trace = parent[trace];
    }
    path.reverse();
    return path;
  };

  const paddedPath = runSearch(obstacles);
  if (paddedPath) return paddedPath;

  const unpaddedPath = runSearch(fallbackObstacles);
  if (unpaddedPath) return unpaddedPath;

  // Deterministic L-shaped fallback if no obstacle-free path exists
  return [start, { x: start.x, y: end.y }, end];
}

function computeLongestSegmentMidpoint(points: Point[]): Point {
  if (points.length === 0) return { x: 0, y: 0 };
  if (points.length === 1) return { ...points[0] };

  let bestLen = -1;
  let bestMid: Point = { x: (points[0].x + points[1].x) / 2, y: (points[0].y + points[1].y) / 2 };

  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i];
    const p1 = points[i + 1];
    const len = Math.hypot(p1.x - p0.x, p1.y - p0.y);
    if (len > bestLen) {
      bestLen = len;
      bestMid = { x: (p0.x + p1.x) / 2, y: (p0.y + p1.y) / 2 };
    }
  }
  return bestMid;
}

function formatNum(n: number): string {
  return Number.isInteger(n) ? String(n) : Number(n.toFixed(2)).toString();
}

function buildSvgPathWithBridges(
  edgeId: string,
  points: Point[],
  verticalSegments: VerticalSegment[]
): string {
  if (points.length === 0) return '';
  const parts: string[] = [`M ${formatNum(points[0].x)} ${formatNum(points[0].y)}`];

  for (let i = 0; i < points.length - 1; i++) {
    const p0 = points[i];
    const p1 = points[i + 1];
    const isHorizontal = Math.abs(p0.y - p1.y) < EPS && Math.abs(p0.x - p1.x) > EPS;

    if (!isHorizontal) {
      parts.push(`L ${formatNum(p1.x)} ${formatNum(p1.y)}`);
      continue;
    }

    const y = p0.y;
    const minX = Math.min(p0.x, p1.x);
    const maxX = Math.max(p0.x, p1.x);
    const goingRight = p1.x > p0.x;

    const crossings: number[] = [];
    for (const v of verticalSegments) {
      if (v.edgeId === edgeId) continue;
      if (
        v.yMin < y - EPS &&
        y + EPS < v.yMax &&
        v.x > minX + JUMP_RADIUS + EPS &&
        v.x < maxX - JUMP_RADIUS - EPS
      ) {
        crossings.push(v.x);
      }
    }

    if (crossings.length === 0) {
      parts.push(`L ${formatNum(p1.x)} ${formatNum(p1.y)}`);
      continue;
    }

    crossings.sort((a, b) => (goingRight ? a - b : b - a));

    let cursorX = p0.x;
    for (const cx of crossings) {
      if (goingRight) {
        const arcStart = cx - JUMP_RADIUS;
        const arcEnd = cx + JUMP_RADIUS;
        if (arcStart < cursorX + EPS) continue;
        parts.push(`L ${formatNum(arcStart)} ${formatNum(y)}`);
        parts.push(`A ${JUMP_RADIUS} ${JUMP_RADIUS} 0 0 1 ${formatNum(arcEnd)} ${formatNum(y)}`);
        cursorX = arcEnd;
      } else {
        const arcStart = cx + JUMP_RADIUS;
        const arcEnd = cx - JUMP_RADIUS;
        if (arcStart > cursorX - EPS) continue;
        parts.push(`L ${formatNum(arcStart)} ${formatNum(y)}`);
        parts.push(`A ${JUMP_RADIUS} ${JUMP_RADIUS} 0 0 0 ${formatNum(arcEnd)} ${formatNum(y)}`);
        cursorX = arcEnd;
      }
    }

    parts.push(`L ${formatNum(p1.x)} ${formatNum(p1.y)}`);
  }

  return parts.join(' ');
}

export function routePlantEdges(
  nodes: NodeBox[],
  edges: EdgeInput[]
): Map<string, RoutedEdge> {
  const result = new Map<string, RoutedEdge>();
  if (nodes.length === 0 || edges.length === 0) {
    return result;
  }

  const nodeMap = new Map<string, NodeBox>();
  for (const node of nodes) {
    nodeMap.set(node.id, node);
  }

  // Group outgoing and incoming edges per node, sorted monotonically by neighbor Y
  const outgoingByNode = new Map<string, EdgeInput[]>();
  const incomingByNode = new Map<string, EdgeInput[]>();

  const validEdges: EdgeInput[] = [];
  for (const edge of edges) {
    if (!nodeMap.has(edge.source) || !nodeMap.has(edge.target)) {
      continue;
    }
    validEdges.push(edge);
    const outList = outgoingByNode.get(edge.source) ?? [];
    outList.push(edge);
    outgoingByNode.set(edge.source, outList);

    const inList = incomingByNode.get(edge.target) ?? [];
    inList.push(edge);
    incomingByNode.set(edge.target, inList);
  }

  const sourcePorts = new Map<string, { point: Point; stubOffset: number }>();
  const targetPorts = new Map<string, { point: Point; stubOffset: number }>();

  for (const [nodeId, outEdges] of outgoingByNode.entries()) {
    const srcNode = nodeMap.get(nodeId)!;
    outEdges.sort((a, b) => {
      const na = nodeMap.get(a.target)!;
      const nb = nodeMap.get(b.target)!;
      const dy = nodeCenterY(na) - nodeCenterY(nb);
      if (Math.abs(dy) > EPS) return dy;
      const dx = na.x - nb.x;
      if (Math.abs(dx) > EPS) return dx;
      return a.id.localeCompare(b.id);
    });
    for (let i = 0; i < outEdges.length; i++) {
      const edge = outEdges[i];
      sourcePorts.set(edge.id, {
        point: {
          x: srcNode.x + srcNode.width,
          y: distributePortY(srcNode, i, outEdges.length),
        },
        stubOffset: STUB_BASE_OFFSET + i * STUB_LANE_STEP,
      });
    }
  }

  for (const [nodeId, inEdges] of incomingByNode.entries()) {
    const tgtNode = nodeMap.get(nodeId)!;
    inEdges.sort((a, b) => {
      const na = nodeMap.get(a.source)!;
      const nb = nodeMap.get(b.source)!;
      const dy = nodeCenterY(na) - nodeCenterY(nb);
      if (Math.abs(dy) > EPS) return dy;
      const dx = na.x - nb.x;
      if (Math.abs(dx) > EPS) return dx;
      return a.id.localeCompare(b.id);
    });
    for (let i = 0; i < inEdges.length; i++) {
      const edge = inEdges[i];
      targetPorts.set(edge.id, {
        point: {
          x: tgtNode.x,
          y: distributePortY(tgtNode, i, inEdges.length),
        },
        stubOffset: STUB_BASE_OFFSET + i * STUB_LANE_STEP,
      });
    }
  }

  const paddedObstacles: Rect[] = nodes.map((n) => ({
    left: n.x - OBSTACLE_PADDING,
    right: n.x + n.width + OBSTACLE_PADDING,
    top: n.y - OBSTACLE_PADDING,
    bottom: n.y + n.height + OBSTACLE_PADDING,
  }));

  const unpaddedObstacles: Rect[] = nodes.map((n) => ({
    left: n.x,
    right: n.x + n.width,
    top: n.y,
    bottom: n.y + n.height,
  }));

  const routedPointsByEdge = new Map<string, { points: Point[]; isRecycle: boolean }>();
  let recycleLaneIndex = 0;

  for (const edge of validEdges) {
    const srcInfo = sourcePorts.get(edge.id)!;
    const tgtInfo = targetPorts.get(edge.id)!;
    const srcPt = srcInfo.point;
    const tgtPt = tgtInfo.point;

    const srcStub: Point = { x: srcPt.x + srcInfo.stubOffset, y: srcPt.y };
    const tgtStub: Point = { x: tgtPt.x - tgtInfo.stubOffset, y: tgtPt.y };

    const isRecycle =
      srcPt.x > tgtPt.x && Math.abs(tgtPt.y - srcPt.y) < RECYCLE_DY_THRESHOLD;

    let rawPoints: Point[];

    if (isRecycle) {
      const spanMinX = Math.min(tgtStub.x, srcStub.x) - OBSTACLE_PADDING;
      const spanMaxX = Math.max(tgtStub.x, srcStub.x) + OBSTACLE_PADDING;

      let minTop = Math.min(
        nodeMap.get(edge.source)!.y,
        nodeMap.get(edge.target)!.y
      );
      for (const n of nodes) {
        if (n.x + n.width >= spanMinX && n.x <= spanMaxX) {
          minTop = Math.min(minTop, n.y);
        }
      }

      const archY = minTop - RECYCLE_ARCH_CLEARANCE - recycleLaneIndex * STUB_LANE_STEP;
      recycleLaneIndex++;

      rawPoints = [
        srcPt,
        srcStub,
        { x: srcStub.x, y: archY },
        { x: tgtStub.x, y: archY },
        tgtStub,
        tgtPt,
      ];
    } else {
      const innerPath = routeOrthogonalAStar(
        srcStub,
        tgtStub,
        paddedObstacles,
        unpaddedObstacles
      );
      rawPoints = [srcPt, ...innerPath, tgtPt];
    }

    const simplified = simplifyCollinearPoints(rawPoints);
    routedPointsByEdge.set(edge.id, { points: simplified, isRecycle });
  }

  // Collect all vertical segments across all edges for bridge/jump arc insertion
  const verticalSegments: VerticalSegment[] = [];
  for (const [edgeId, { points }] of routedPointsByEdge.entries()) {
    for (let i = 0; i < points.length - 1; i++) {
      const p0 = points[i];
      const p1 = points[i + 1];
      if (Math.abs(p0.x - p1.x) < EPS && Math.abs(p0.y - p1.y) > EPS) {
        verticalSegments.push({
          edgeId,
          x: p0.x,
          yMin: Math.min(p0.y, p1.y),
          yMax: Math.max(p0.y, p1.y),
        });
      }
    }
  }

  for (const edge of validEdges) {
    const { points, isRecycle } = routedPointsByEdge.get(edge.id)!;
    const pathD = buildSvgPathWithBridges(edge.id, points, verticalSegments);
    const labelPoint = computeLongestSegmentMidpoint(points);
    result.set(edge.id, {
      id: edge.id,
      pathD,
      points,
      labelPoint,
      isRecycle,
    });
  }

  return result;
}
