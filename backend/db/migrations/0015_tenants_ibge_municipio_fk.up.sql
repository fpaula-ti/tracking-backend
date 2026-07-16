-- Replace free-text city/state with FK to IBGE municipality (module 01).

ALTER TABLE tenants
    ADD COLUMN ibge_municipio_id INTEGER REFERENCES ibge_municipios (codigo_ibge);

UPDATE tenants
SET ibge_municipio_id = 3550308
WHERE ibge_municipio_id IS NULL;

ALTER TABLE tenants
    ALTER COLUMN ibge_municipio_id SET NOT NULL;

ALTER TABLE tenants
    DROP COLUMN address_city,
    DROP COLUMN address_state;
