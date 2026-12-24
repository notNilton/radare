INSERT INTO workspaces (
    name,
    description,
    owner_id,
    tenant_id,
    data
)
SELECT
    'Exemplo 2 - balanço simples',
    'Topologia com uma entrada e duas saídas: M1 - M2 - M3 = 0.',
    users.id,
    users.tenant_id,
    '{
      "nodes": [
        {"id": "node-1", "type": "node", "position": {"x": 80, "y": 160}, "data": {"label": "Entrada"}},
        {"id": "node-2", "type": "node", "position": {"x": 360, "y": 160}, "data": {"label": "Processo"}},
        {"id": "node-3", "type": "node", "position": {"x": 680, "y": 100}, "data": {"label": "Saída M2"}},
        {"id": "node-4", "type": "node", "position": {"x": 680, "y": 220}, "data": {"label": "Saída M3"}}
      ],
      "edges": [
        {"id": "edge-1", "source": "node-1", "target": "node-2", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "M1", "value": 161, "tolerance": 0.05}, "label": "M1 • 161 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-2", "source": "node-2", "target": "node-3", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "M2", "value": 79, "tolerance": 0.01}, "label": "M2 • 79 ± 0.01", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-3", "source": "node-2", "target": "node-4", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "M3", "value": 80, "tolerance": 0.01}, "label": "M3 • 80 ± 0.01", "markerEnd": {"type": "arrowclosed"}}
      ],
      "viewport": {"x": 0, "y": 0, "zoom": 1}
    }'::jsonb
FROM users
WHERE users.username = 'nilton.naab@gmail.com'
  AND NOT EXISTS (
      SELECT 1
      FROM workspaces
      WHERE workspaces.owner_id = users.id
        AND workspaces.name = 'Exemplo 2 - balanço simples'
  );

INSERT INTO workspaces (
    name,
    description,
    owner_id,
    tenant_id,
    data
)
SELECT
    'Exemplo 4 - Sigmafine',
    'Topologia comercial com 13 correntes e 8 nodos de balanço.',
    users.id,
    users.tenant_id,
    '{
      "nodes": [
        {"id": "node-1", "type": "node", "position": {"x": 360, "y": 120}, "data": {"label": "Nodo 1"}},
        {"id": "node-2", "type": "node", "position": {"x": 120, "y": 30}, "data": {"label": "Nodo 2"}},
        {"id": "node-3", "type": "node", "position": {"x": 120, "y": 120}, "data": {"label": "Nodo 3"}},
        {"id": "node-4", "type": "node", "position": {"x": 120, "y": 210}, "data": {"label": "Nodo 4"}},
        {"id": "node-5", "type": "node", "position": {"x": 120, "y": 320}, "data": {"label": "Nodo 5"}},
        {"id": "node-6", "type": "node", "position": {"x": -120, "y": 170}, "data": {"label": "Nodo 6"}},
        {"id": "node-7", "type": "node", "position": {"x": -120, "y": 280}, "data": {"label": "Nodo 7"}},
        {"id": "node-8", "type": "node", "position": {"x": -360, "y": 150}, "data": {"label": "Nodo 8"}},
        {"id": "node-9", "type": "node", "position": {"x": 620, "y": 120}, "data": {"label": "Destino A1"}},
        {"id": "node-10", "type": "node", "position": {"x": -120, "y": 420}, "data": {"label": "Fonte A12"}},
        {"id": "node-11", "type": "node", "position": {"x": -620, "y": 150}, "data": {"label": "Fonte A13"}}
      ],
      "edges": [
        {"id": "edge-1", "source": "node-1", "target": "node-9", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A1", "value": 101, "tolerance": 0.01}, "label": "A1 • 101 ± 0.01", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-2", "source": "node-2", "target": "node-1", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A2", "value": 11, "tolerance": 0.05}, "label": "A2 • 11 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-3", "source": "node-3", "target": "node-1", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A3", "value": 19, "tolerance": 0.05}, "label": "A3 • 19 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-4", "source": "node-4", "target": "node-1", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A4", "value": 32, "tolerance": 0.05}, "label": "A4 • 32 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-5", "source": "node-5", "target": "node-1", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A5", "value": 41, "tolerance": 0.05}, "label": "A5 • 41 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-6", "source": "node-6", "target": "node-4", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A6", "value": 14, "tolerance": 0.05}, "label": "A6 • 14 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-7", "source": "node-7", "target": "node-4", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A7", "value": 15, "tolerance": 0.05}, "label": "A7 • 15 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-8", "source": "node-8", "target": "node-2", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A8", "value": 10, "tolerance": 0.05}, "label": "A8 • 10 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-9", "source": "node-8", "target": "node-3", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A9", "value": 21, "tolerance": 0.05}, "label": "A9 • 21 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-10", "source": "node-8", "target": "node-6", "sourceHandle": "s-2", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A10", "value": 16, "tolerance": 0.05}, "label": "A10 • 16 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-11", "source": "node-5", "target": "node-7", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A11", "value": 15, "tolerance": 0.05}, "label": "A11 • 15 ± 0.05", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-12", "source": "node-10", "target": "node-5", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A12", "value": 54, "tolerance": 0.01}, "label": "A12 • 54 ± 0.01", "markerEnd": {"type": "arrowclosed"}},
        {"id": "edge-13", "source": "node-11", "target": "node-8", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "A13", "value": 48, "tolerance": 0.01}, "label": "A13 • 48 ± 0.01", "markerEnd": {"type": "arrowclosed"}}
      ],
      "viewport": {"x": 0, "y": 0, "zoom": 1}
    }'::jsonb
FROM users
WHERE users.username = 'nilton.naab@gmail.com'
  AND NOT EXISTS (
      SELECT 1
      FROM workspaces
      WHERE workspaces.owner_id = users.id
        AND workspaces.name = 'Exemplo 4 - Sigmafine'
  );

INSERT INTO workspaces (
    name,
    description,
    owner_id,
    tenant_id,
    data
)
SELECT
    'Planta Industrial — Usina de Etanol (Balanço Integrado)',
    'Usina completa (Mosto, Fermentação, Centrifugação, Destilação C-301/C-302 e Caldeira K-401) com 15 correntes instrumentadas (t/h) e erro grosseiro simulado em FT-301 (+4.2 t/h).',
    users.id,
    users.tenant_id,
    '{
      "nodes": [
        {"id": "src-caldo", "type": "node", "position": {"x": -480, "y": 80}, "data": {"label": "Recepção Caldo"}},
        {"id": "src-agua", "type": "node", "position": {"x": -480, "y": 240}, "data": {"label": "Água Processo"}},
        {"id": "t-101", "type": "node", "position": {"x": -220, "y": 160}, "data": {"label": "T-101 Mosto"}},
        {"id": "f-201", "type": "node", "position": {"x": 40, "y": 160}, "data": {"label": "F-201 Fermentação"}},
        {"id": "snk-co2", "type": "node", "position": {"x": 40, "y": 360}, "data": {"label": "CO2 / Purga"}},
        {"id": "cf-202", "type": "node", "position": {"x": 300, "y": 160}, "data": {"label": "CF-202 Centrífuga"}},
        {"id": "src-caldeira", "type": "node", "position": {"x": 300, "y": -140}, "data": {"label": "Bateria Biomassa"}},
        {"id": "k-401", "type": "node", "position": {"x": 560, "y": -140}, "data": {"label": "K-401 Vapor 22 bar"}},
        {"id": "c-301", "type": "node", "position": {"x": 560, "y": 160}, "data": {"label": "C-301 Destilação"}},
        {"id": "snk-vinhaca", "type": "node", "position": {"x": 560, "y": 360}, "data": {"label": "Tanque Vinhaça"}},
        {"id": "c-302", "type": "node", "position": {"x": 860, "y": 160}, "data": {"label": "C-302 Retificadora"}},
        {"id": "snk-flegmaca", "type": "node", "position": {"x": 1140, "y": 20}, "data": {"label": "Flegmaça / ETE"}},
        {"id": "snk-etanol", "type": "node", "position": {"x": 1140, "y": 160}, "data": {"label": "Etanol Hidratado"}},
        {"id": "snk-fusel", "type": "node", "position": {"x": 1140, "y": 300}, "data": {"label": "Óleo Fúsel"}}
      ],
      "edges": [
        {"id": "e-ft101", "source": "src-caldo", "target": "t-101", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-101", "value": 100.3, "tolerance": 0.5}, "label": "FT-101 • 100.3 ± 0.5 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft102", "source": "src-agua", "target": "t-101", "sourceHandle": "s-0", "targetHandle": "t-1", "type": "smoothstep", "data": {"name": "FT-102", "value": 19.9, "tolerance": 0.2}, "label": "FT-102 • 19.9 ± 0.2 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft201", "source": "t-101", "target": "f-201", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-201", "value": 120.1, "tolerance": 0.6}, "label": "FT-201 • 120.1 ± 0.6 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft202", "source": "cf-202", "target": "f-201", "sourceHandle": "s-0", "targetHandle": "t-1", "type": "smoothstep", "data": {"name": "FT-202", "value": 15.1, "tolerance": 0.2}, "label": "FT-202 • 15.1 ± 0.2 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft203", "source": "f-201", "target": "cf-202", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-203", "value": 124.8, "tolerance": 0.6}, "label": "FT-203 • 124.8 ± 0.6 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft204", "source": "f-201", "target": "snk-co2", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-204", "value": 10.1, "tolerance": 0.3}, "label": "FT-204 • 10.1 ± 0.3 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft205", "source": "cf-202", "target": "c-301", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-205", "value": 110.2, "tolerance": 0.5}, "label": "FT-205 • 110.2 ± 0.5 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft401", "source": "src-caldeira", "target": "k-401", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-401", "value": 25.1, "tolerance": 0.2}, "label": "FT-401 • 25.1 ± 0.2 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft402", "source": "k-401", "target": "c-301", "sourceHandle": "s-0", "targetHandle": "t-1", "type": "smoothstep", "data": {"name": "FT-402", "value": 17.9, "tolerance": 0.2}, "label": "FT-402 • 17.9 ± 0.2 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft403", "source": "k-401", "target": "c-302", "sourceHandle": "s-1", "targetHandle": "t-1", "type": "smoothstep", "data": {"name": "FT-403", "value": 7.0, "tolerance": 0.1}, "label": "FT-403 • 7.0 ± 0.1 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft301", "source": "c-301", "target": "snk-vinhaca", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-301", "value": 99.2, "tolerance": 0.4}, "label": "FT-301 • 99.2 ± 0.4 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft302", "source": "c-301", "target": "c-302", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-302", "value": 33.1, "tolerance": 0.3}, "label": "FT-302 • 33.1 ± 0.3 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft303", "source": "c-302", "target": "snk-flegmaca", "sourceHandle": "s-0", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-303", "value": 26.4, "tolerance": 0.3}, "label": "FT-303 • 26.4 ± 0.3 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft304", "source": "c-302", "target": "snk-etanol", "sourceHandle": "s-1", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-304", "value": 13.0, "tolerance": 0.1}, "label": "FT-304 • 13.0 ± 0.1 t/h", "markerEnd": {"type": "arrowclosed"}},
        {"id": "e-ft305", "source": "c-302", "target": "snk-fusel", "sourceHandle": "s-2", "targetHandle": "t-0", "type": "smoothstep", "data": {"name": "FT-305", "value": 0.5, "tolerance": 0.05}, "label": "FT-305 • 0.5 ± 0.05 t/h", "markerEnd": {"type": "arrowclosed"}}
      ],
      "viewport": {"x": 520, "y": 240, "zoom": 0.65}
    }'::jsonb
FROM users
WHERE users.username = 'nilton.naab@gmail.com'
  AND NOT EXISTS (
      SELECT 1
      FROM workspaces
      WHERE workspaces.owner_id = users.id
        AND workspaces.name = 'Planta Industrial — Usina de Etanol (Balanço Integrado)'
  );
