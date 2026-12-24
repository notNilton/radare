import { describe, expect, it } from 'vitest';
import { routePlantEdges, type NodeBox, type Point } from './orthogonalRouter';

function segmentIntersectsBox(p0: Point, p1: Point, box: NodeBox): boolean {
  const minX = Math.min(p0.x, p1.x);
  const maxX = Math.max(p0.x, p1.x);
  const minY = Math.min(p0.y, p1.y);
  const maxY = Math.max(p0.y, p1.y);

  const isHorizontal = Math.abs(p0.y - p1.y) < 1e-4;
  const isVertical = Math.abs(p0.x - p1.x) < 1e-4;

  if (isHorizontal) {
    return p0.y > box.y && p0.y < box.y + box.height && maxX > box.x && minX < box.x + box.width;
  }
  if (isVertical) {
    return p0.x > box.x && p0.x < box.x + box.width && maxY > box.y && minY < box.y + box.height;
  }
  return false;
}

describe('routePlantEdges', () => {
  it('avoids intermediate node box obstacles with orthogonal segments', () => {
    const nodes: NodeBox[] = [
      { id: 'src', x: 0, y: 100, width: 120, height: 80 },
      { id: 'blocker', x: 240, y: 80, width: 140, height: 120 },
      { id: 'dst', x: 500, y: 100, width: 120, height: 80 },
    ];
    const edges = [{ id: 'e1', source: 'src', target: 'dst' }];

    const routed = routePlantEdges(nodes, edges);
    const edge = routed.get('e1')!;
    expect(edge).toBeDefined();
    expect(edge.isRecycle).toBe(false);
    expect(edge.points.length).toBeGreaterThanOrEqual(4);

    // Every segment must be orthogonal and must not intersect the intermediate blocker
    const blocker = nodes[1];
    for (let i = 0; i < edge.points.length - 1; i++) {
      const p0 = edge.points[i];
      const p1 = edge.points[i + 1];
      const isOrthogonal = Math.abs(p0.x - p1.x) < 1e-4 || Math.abs(p0.y - p1.y) < 1e-4;
      expect(isOrthogonal).toBe(true);
      expect(segmentIntersectsBox(p0, p1, blocker)).toBe(false);
    }
  });

  it('assigns distinct parallel lane X coordinates and monotonic ports for edges from the same source', () => {
    const nodes: NodeBox[] = [
      { id: 'src', x: 0, y: 150, width: 120, height: 100 },
      { id: 't1', x: 350, y: 20, width: 120, height: 80 },
      { id: 't2', x: 350, y: 300, width: 120, height: 80 },
    ];
    // Intentionally pass edges in reverse Y order to verify monotonic sorting
    const edges = [
      { id: 'e-bottom', source: 'src', target: 't2' },
      { id: 'e-top', source: 'src', target: 't1' },
    ];

    const routed = routePlantEdges(nodes, edges);
    const eTop = routed.get('e-top')!;
    const eBottom = routed.get('e-bottom')!;

    // Monotonic port Y at source: e-top leaves above e-bottom
    expect(eTop.points[0].y).toBeLessThan(eBottom.points[0].y);

    // Distinct vertical X coordinates for the first vertical segment leaving src
    const topVerticalX = eTop.points[1].x;
    const bottomVerticalX = eBottom.points[1].x;
    expect(topVerticalX).not.toBe(bottomVerticalX);
    expect(Math.abs(topVerticalX - bottomVerticalX)).toBeGreaterThanOrEqual(14);
  });

  it('routes recycle loops via an upper arch channel above intervening nodes', () => {
    const nodes: NodeBox[] = [
      { id: 'u1', x: 50, y: 120, width: 120, height: 80 },
      { id: 'mid', x: 250, y: 90, width: 120, height: 100 },
      { id: 'u2', x: 450, y: 130, width: 120, height: 80 },
    ];
    const edges = [{ id: 'recycle', source: 'u2', target: 'u1' }];

    const routed = routePlantEdges(nodes, edges);
    const edge = routed.get('recycle')!;
    expect(edge.isRecycle).toBe(true);

    // Highest intervening node top is mid.y = 90; archY must be strictly above 90
    const minY = Math.min(...edge.points.map((p) => p.y));
    expect(minY).toBeLessThan(90);
  });

  it('inserts SVG semicircular bridge/jump arcs when orthogonal pipes cross', () => {
    // e1 goes from src1 (x=100, y=0) down to dst1 (x=450, y=300),
    // turning vertically at x = 220 + 22 = 242 across y = 40..340.
    // e2 goes from src2 (x=0, y=300) up to dst2 (x=450, y=120),
    // turning vertically at x = 120 + 22 = 142 and running horizontally at y = 160 across x = 242.
    const nodes: NodeBox[] = [
      { id: 'src1', x: 100, y: 0, width: 120, height: 80 },
      { id: 'dst1', x: 450, y: 300, width: 120, height: 80 },
      { id: 'src2', x: 0, y: 300, width: 120, height: 80 },
      { id: 'dst2', x: 450, y: 120, width: 120, height: 80 },
    ];
    const edges = [
      { id: 'e1', source: 'src1', target: 'dst1' },
      { id: 'e2', source: 'src2', target: 'dst2' },
    ];

    const routed = routePlantEdges(nodes, edges);
    const paths = [routed.get('e1')!.pathD, routed.get('e2')!.pathD];
    const hasArc = paths.some((d) => d.includes('A 5 5 0 0 '));
    expect(hasArc).toBe(true);
  });

  it('places labelPoint at the midpoint of the longest straight segment', () => {
    const nodes: NodeBox[] = [
      { id: 'src', x: 0, y: 100, width: 100, height: 60 },
      { id: 'dst', x: 600, y: 220, width: 100, height: 60 },
    ];
    const edges = [{ id: 'e1', source: 'src', target: 'dst' }];

    const routed = routePlantEdges(nodes, edges);
    const edge = routed.get('e1')!;

    let longestIdx = 0;
    let longestLen = -1;
    for (let i = 0; i < edge.points.length - 1; i++) {
      const p0 = edge.points[i];
      const p1 = edge.points[i + 1];
      const len = Math.hypot(p1.x - p0.x, p1.y - p0.y);
      if (len > longestLen) {
        longestLen = len;
        longestIdx = i;
      }
    }

    const bestP0 = edge.points[longestIdx];
    const bestP1 = edge.points[longestIdx + 1];
    expect(edge.labelPoint.x).toBeCloseTo((bestP0.x + bestP1.x) / 2, 4);
    expect(edge.labelPoint.y).toBeCloseTo((bestP0.y + bestP1.y) / 2, 4);
  });
});
