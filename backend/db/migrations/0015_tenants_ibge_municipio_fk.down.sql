ALTER TABLE tenants
    ADD COLUMN address_city  VARCHAR(100),
    ADD COLUMN address_state VARCHAR(2);

UPDATE tenants t
SET address_city = m.nome,
    address_state = m.uf
FROM ibge_municipios m
WHERE m.codigo_ibge = t.ibge_municipio_id;

ALTER TABLE tenants
    DROP COLUMN ibge_municipio_id;
