-- Repara bases onde golang-migrate já avançou mas o DDL físico ficou antigo
-- (ex.: volume Docker criado com versões antigas de 0005/0008 antes da reescrita v3.0 no Git).
-- Idempotente: em bases já corretas, os blocos não alteram estado relevante.

-- clients.slug (RN-03.1 / módulo 08 internal_code)
DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1
    FROM information_schema.tables
    WHERE table_schema = 'public' AND table_name = 'clients'
  ) THEN
    RETURN;
  END IF;

  IF NOT EXISTS (
    SELECT 1
    FROM information_schema.columns
    WHERE table_schema = 'public' AND table_name = 'clients' AND column_name = 'slug'
  ) THEN
    ALTER TABLE public.clients ADD COLUMN slug VARCHAR(60);
  END IF;

  UPDATE public.clients
  SET slug = 'c-' || replace(id::text, '-', '')
  WHERE slug IS NULL OR btrim(slug) = '';

  ALTER TABLE public.clients ALTER COLUMN slug SET NOT NULL;
END
$$;

DO $$
BEGIN
  IF NOT EXISTS (
    SELECT 1 FROM pg_constraint WHERE conname = 'uq_clients_tenant_slug'
  ) THEN
    ALTER TABLE public.clients
      ADD CONSTRAINT uq_clients_tenant_slug UNIQUE (tenant_id, slug);
  END IF;
END
$$;

-- routes.operational_status (módulo 08 v3.0 + worker finalize_inactive)
DO $$
BEGIN
  IF to_regclass('public.routes') IS NULL THEN
    RETURN;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'public' AND table_name = 'routes' AND column_name = 'operational_status'
  ) THEN
    ALTER TABLE public.routes ADD COLUMN operational_status VARCHAR(20);
    UPDATE public.routes SET operational_status = 'inactive' WHERE operational_status IS NULL;
    ALTER TABLE public.routes ALTER COLUMN operational_status SET DEFAULT 'inactive';
    ALTER TABLE public.routes ALTER COLUMN operational_status SET NOT NULL;
  END IF;

  IF NOT EXISTS (
    SELECT 1 FROM information_schema.columns
    WHERE table_schema = 'public' AND table_name = 'routes' AND column_name = 'operational_status_changed_at'
  ) THEN
    ALTER TABLE public.routes ADD COLUMN operational_status_changed_at TIMESTAMPTZ;
    UPDATE public.routes SET operational_status_changed_at = now() WHERE operational_status_changed_at IS NULL;
    ALTER TABLE public.routes ALTER COLUMN operational_status_changed_at SET DEFAULT now();
    ALTER TABLE public.routes ALTER COLUMN operational_status_changed_at SET NOT NULL;
  END IF;
END
$$;

DO $$
BEGIN
  IF to_regclass('public.routes') IS NOT NULL THEN
    EXECUTE
      'CREATE INDEX IF NOT EXISTS idx_routes_tenant_operational ON public.routes (tenant_id, operational_status)';
  END IF;
END
$$;
