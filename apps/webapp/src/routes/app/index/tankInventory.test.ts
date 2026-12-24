import { describe, expect, it } from 'vitest';
import {
  appendTankAccumulationColumns,
  computeTankDelta,
  type TankAccumulationNode,
} from './tankInventory';

describe('tankInventory', () => {
  it('computes tank delta for filling and draining tanks', () => {
    expect(computeTankDelta({ isTank: true, initialMass: 100, finalMass: 110 })).toBe(10);
    expect(computeTankDelta({ isTank: true, initialMass: 100, finalMass: 92 })).toBe(-8);
    expect(computeTankDelta({ isTank: false, initialMass: 100, finalMass: 110 })).toBeNull();
    expect(computeTankDelta({ isTank: true, initialMass: Number.NaN, finalMass: 110 })).toBeNull();
  });

  it('appends -1 accumulation columns, measurements, and tolerances for tank nodes', () => {
    const matrix = [
      [1, -1, 0],
      [0, 1, -1],
    ];
    const measurements = [50, 40, 48];
    const tolerances = [0.02, 0.02, 0.02];
    const nodes: TankAccumulationNode[] = [
      {
        id: 'tank-1',
        data: {
          isTank: true,
          levelTag: 'LI-101',
          initialMass: 100,
          finalMass: 110,
          tankTolerance: 0.015,
        },
      },
      {
        id: 'mixer-1',
        data: {
          isTank: false,
        },
      },
    ];

    const result = appendTankAccumulationColumns(matrix, measurements, tolerances, nodes);

    expect(result.matrix).toEqual([
      [1, -1, 0, -1],
      [0, 1, -1, 0],
    ]);
    expect(result.measurements).toEqual([50, 40, 48, 10]);
    expect(result.tolerances).toEqual([0.02, 0.02, 0.02, 0.015]);
    expect(result.tankTags).toEqual(['LI-101']);

    // Ensure inputs were not mutated
    expect(matrix[0]).toEqual([1, -1, 0]);
    expect(measurements).toEqual([50, 40, 48]);
  });
});
