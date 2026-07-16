-- Setor operacional do colaborador (texto livre, tenant-scoped).
ALTER TABLE users
    ADD COLUMN IF NOT EXISTS sector VARCHAR(120);

COMMENT ON COLUMN users.sector IS 'Setor/área na empresa (colaboradores de escritório; texto livre).';
