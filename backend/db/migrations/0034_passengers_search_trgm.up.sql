-- Busca ILIKE '%termo%' em name/document com índices GIN (pg_trgm).
CREATE EXTENSION IF NOT EXISTS pg_trgm;

CREATE INDEX IF NOT EXISTS idx_passengers_name_trgm
    ON passengers USING gin (name gin_trgm_ops);

CREATE INDEX IF NOT EXISTS idx_passengers_document_trgm
    ON passengers USING gin (document gin_trgm_ops)
    WHERE document IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_passengers_document_digits_trgm
    ON passengers USING gin (
        (regexp_replace(COALESCE(document, ''), '[^0-9]', '', 'g')) gin_trgm_ops
    )
    WHERE document IS NOT NULL;
