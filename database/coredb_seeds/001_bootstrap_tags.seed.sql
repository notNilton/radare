INSERT INTO tags (name, description, unit, tenant_id)
SELECT t.name, t.description, t.unit, tenants.id
FROM (VALUES 
    ('flow_inlet', 'Tag inicial de vazao de entrada para bootstrap do ambiente', 'kg/h'),
    ('flow_outlet', 'Tag inicial de vazao de saida para bootstrap do ambiente', 'kg/h'),
    ('pressure_main', 'Tag inicial de pressao da linha principal', 'bar'),
    ('FT-101', 'Vazao de caldo/mosto alimentado no tanque T-101', 't/h'),
    ('FT-102', 'Vazao de agua de diluicao no tanque T-101', 't/h'),
    ('FT-201', 'Vazao de mosto preparado para fermentacao F-201', 't/h'),
    ('FT-202', 'Vazao de reciclo de creme de levedura CF-202 -> F-201', 't/h'),
    ('FT-203', 'Vazao de vinho bruto da dorna F-201 para centrifuga CF-202', 't/h'),
    ('FT-204', 'Vazao de CO2 e purga da dorna F-201', 't/h'),
    ('FT-205', 'Vazao de vinho centrifugado para coluna C-301', 't/h'),
    ('FT-301', 'Vazao de vinhaca de fundo da coluna C-301', 't/h'),
    ('FT-302', 'Vazao de flegma da coluna C-301 para retificadora C-302', 't/h'),
    ('FT-303', 'Vazao de flegmaca de fundo da coluna C-302', 't/h'),
    ('FT-304', 'Vazao de etanol hidratado produto final da coluna C-302', 't/h'),
    ('FT-305', 'Vazao de oleo fusel da coluna C-302', 't/h'),
    ('FT-401', 'Vazao de vapor vivo gerado na caldeira K-401', 't/h'),
    ('FT-402', 'Vazao de vapor direto para coluna de destilacao C-301', 't/h'),
    ('FT-403', 'Vazao de vapor para coluna retificadora C-302', 't/h')
) AS t(name, description, unit)
CROSS JOIN tenants
WHERE tenants.slug = 'nilbyte'
ON CONFLICT (tenant_id, name) WHERE deleted_at IS NULL DO NOTHING;
