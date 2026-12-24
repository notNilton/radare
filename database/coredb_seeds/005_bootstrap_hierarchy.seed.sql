INSERT INTO sites (tenant_id, name, description)
SELECT tenants.id, 'Planta Principal', 'Unidade operacional de referência'
FROM tenants WHERE tenants.slug = 'nilbyte'
ON CONFLICT DO NOTHING;

INSERT INTO units (tenant_id, site_id, name, description)
SELECT sites.tenant_id, sites.id, 'Unidade de Destilação', 'Processo de separação de misturas'
FROM sites
JOIN tenants ON sites.tenant_id = tenants.id
WHERE tenants.slug = 'nilbyte' AND sites.name = 'Planta Principal'
ON CONFLICT DO NOTHING;

INSERT INTO equipment (tenant_id, unit_id, name, description)
SELECT units.tenant_id, units.id, 'Coluna C-101', 'Torre de fracionamento principal'
FROM units
JOIN sites ON units.site_id = sites.id
JOIN tenants ON sites.tenant_id = tenants.id
WHERE tenants.slug = 'nilbyte' AND units.name = 'Unidade de Destilação'
ON CONFLICT DO NOTHING;

INSERT INTO sites (tenant_id, name, description)
SELECT tenants.id, 'Usina Bioenergia Cerrado — Unidade I', 'Planta industrial integrada de etanol hidratado e cogeração'
FROM tenants WHERE tenants.slug = 'nilbyte'
ON CONFLICT DO NOTHING;

INSERT INTO units (tenant_id, site_id, name, description)
SELECT sites.tenant_id, sites.id, u.name, u.description
FROM sites
JOIN tenants ON sites.tenant_id = tenants.id
CROSS JOIN (VALUES
    ('Preparo de Mosto & Fermentação', 'Mistura de caldo, fermentação alcoólica e centrifugação de levedura'),
    ('Destilação & Retificação', 'Separação hidroalcoólica em colunas C-301 e C-302'),
    ('Caldeira & Utilidades', 'Geração e distribuição de vapor 22 bar para processo')
) AS u(name, description)
WHERE tenants.slug = 'nilbyte' AND sites.name = 'Usina Bioenergia Cerrado — Unidade I'
ON CONFLICT DO NOTHING;

INSERT INTO equipment (tenant_id, unit_id, name, description)
SELECT units.tenant_id, units.id, e.name, e.description
FROM units
JOIN sites ON units.site_id = sites.id
JOIN tenants ON sites.tenant_id = tenants.id
CROSS JOIN (VALUES
    ('Preparo de Mosto & Fermentação', 'T-101 (Tanque de Mosto)', 'Misturador de caldo bruto e água de diluição'),
    ('Preparo de Mosto & Fermentação', 'F-201 (Dorna de Fermentação)', 'Dorna contínua com reciclo de levedura'),
    ('Preparo de Mosto & Fermentação', 'CF-202 (Centrífuga de Levedura)', 'Separação de creme de levedura e vinho centrifugado'),
    ('Destilação & Retificação', 'C-301 (Coluna de Esgotamento)', 'Coluna de destilação primária de vinho'),
    ('Destilação & Retificação', 'C-302 (Coluna Retificadora)', 'Produção de etanol hidratado e óleo fúsel'),
    ('Caldeira & Utilidades', 'K-401 (Caldeira de Biomassa)', 'Geração e header de distribuição de vapor 22 bar')
) AS e(unit_name, name, description)
WHERE tenants.slug = 'nilbyte'
  AND sites.name = 'Usina Bioenergia Cerrado — Unidade I'
  AND units.name = e.unit_name
ON CONFLICT DO NOTHING;
