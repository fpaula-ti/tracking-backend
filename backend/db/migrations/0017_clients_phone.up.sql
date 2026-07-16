-- Idempotente a partir de v3.0 (módulo 03): o phone já é criado em 0005.
-- Esta migração é preservada para compatibilidade com bases que executaram 0005 antes da reescrita v3.0.
ALTER TABLE clients
    ADD COLUMN IF NOT EXISTS phone VARCHAR(20);

COMMENT ON COLUMN clients.phone IS 'Telefone BR em dígitos com prefixo 55 (ex.: 5511972346639); alinhado a tenants.phone.';
