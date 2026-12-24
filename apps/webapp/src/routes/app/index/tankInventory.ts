export interface TankInventoryData {
  isTank?: boolean;
  levelTag?: string;
  initialMass?: number;
  finalMass?: number;
  tankTolerance?: number;
}

export interface TankAccumulationNode {
  id?: string;
  data?: TankInventoryData & Record<string, unknown>;
}

export interface TankAccumulationResult {
  matrix: number[][];
  measurements: number[];
  tolerances: number[];
  tankTags: string[];
}

const DEFAULT_TANK_TOLERANCE = 0.02;

export function computeTankDelta(data: TankInventoryData): number | null {
  if (data.isTank === false) return null;
  if (
    typeof data.initialMass !== 'number' ||
    typeof data.finalMass !== 'number' ||
    !Number.isFinite(data.initialMass) ||
    !Number.isFinite(data.finalMass)
  ) {
    return null;
  }
  return data.finalMass - data.initialMass;
}

export function appendTankAccumulationColumns(
  matrix: number[][],
  measurements: number[],
  tolerances: number[],
  nodes: TankAccumulationNode[],
): TankAccumulationResult {
  const nextMatrix = matrix.map((row) => [...row]);
  const nextMeasurements = [...measurements];
  const nextTolerances = [...tolerances];
  const tankTags: string[] = [];

  for (let rowIndex = 0; rowIndex < nodes.length && rowIndex < nextMatrix.length; rowIndex++) {
    const node = nodes[rowIndex];
    const data = node?.data;
    if (!data?.isTank) continue;

    const delta = computeTankDelta(data);
    if (delta === null) continue;

    const tolerance =
      typeof data.tankTolerance === 'number' &&
      Number.isFinite(data.tankTolerance) &&
      data.tankTolerance > 0
        ? data.tankTolerance
        : DEFAULT_TANK_TOLERANCE;

    nextMeasurements.push(delta);
    nextTolerances.push(tolerance);

    for (let r = 0; r < nextMatrix.length; r++) {
      nextMatrix[r].push(r === rowIndex ? -1 : 0);
    }

    tankTags.push(data.levelTag || node.id || `TANK-${rowIndex + 1}`);
  }

  return {
    matrix: nextMatrix,
    measurements: nextMeasurements,
    tolerances: nextTolerances,
    tankTags,
  };
}
