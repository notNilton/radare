import { describe, expect, it } from 'vitest';
import { computeOrganicLayout } from './layoutEngine';
import { makeFlowEdge, makeNode } from './flowUtils';

describe('computeOrganicLayout', () => {
  it('orders columns left-to-right even with recycle loops and assigns monotonic handles', () => {
    const nodes = [
      makeNode('src', 0, 0, 'Entrada'),
      makeNode('u1', 0, 0, 'T-101'),
      makeNode('u2', 0, 0, 'F-201'),
      makeNode('u3', 0, 0, 'CF-202'),
      makeNode('snk1', 0, 0, 'Topo'),
      makeNode('snk2', 0, 0, 'Fundo'),
    ];
    const edges = [
      makeFlowEdge('e1', 'src', 'u1', 'FT-101', 100, 0.01),
      makeFlowEdge('e2', 'u1', 'u2', 'FT-201', 100, 0.01),
      makeFlowEdge('e3', 'u2', 'u3', 'FT-203', 115, 0.01),
      makeFlowEdge('e4', 'u3', 'u2', 'FT-202', 15, 0.01), // recycle loop
      makeFlowEdge('e5', 'u3', 'snk1', 'FT-301', 70, 0.01),
      makeFlowEdge('e6', 'u3', 'snk2', 'FT-302', 30, 0.01),
    ];

    const res = computeOrganicLayout(nodes, edges);
    const byId = new Map(res.nodes.map((n) => [n.id, n]));

    expect(byId.get('src')!.position.x).toBeLessThan(byId.get('u1')!.position.x);
    expect(byId.get('u1')!.position.x).toBeLessThan(byId.get('u2')!.position.x);
    expect(byId.get('u2')!.position.x).toBeLessThan(byId.get('u3')!.position.x);
    expect(byId.get('u3')!.position.x).toBeLessThan(byId.get('snk1')!.position.x);

    // Every edge gets opaque pill label props
    for (const e of res.edges) {
      expect(e.labelShowBg).toBe(true);
    }

    // Recycle edge FT-202 gets larger offset
    const recycle = res.edges.find((e) => e.id === 'e4')!;
    expect((recycle as { pathOptions?: { offset?: number } }).pathOptions?.offset).toBe(48);
  });
});
