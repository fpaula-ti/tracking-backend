-- Migration 0001 — Tracking fork initial schema (routes + fuel liters)
-- Fresh database only.

CREATE EXTENSION IF NOT EXISTS pgcrypto;
CREATE EXTENSION IF NOT EXISTS pg_trgm;
SET search_path TO public;

--
-- PostgreSQL database dump
--

-- Dumped from database version 16.4 (Debian 16.4-1.pgdg110+2)
-- Dumped by pg_dump version 16.4 (Debian 16.4-1.pgdg110+2)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', 'public', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Name: public; Type: SCHEMA; Schema: -; Owner: -
--

CREATE SCHEMA IF NOT EXISTS public;


--
-- Name: SCHEMA public; Type: COMMENT; Schema: -; Owner: -
--

COMMENT ON SCHEMA public IS 'standard public schema';


--
-- Name: forbid_vehicle_status_changes_mutation(); Type: FUNCTION; Schema: public; Owner: -
--

CREATE FUNCTION public.forbid_vehicle_status_changes_mutation() RETURNS trigger
    LANGUAGE plpgsql
    AS $$
BEGIN
    RAISE EXCEPTION 'vehicle_status_changes is append-only (RN-05.12)';
END;
$$;


SET default_tablespace = '';

SET default_table_access_method = heap;

--
-- Name: audit_logs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.audit_logs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    ts timestamp with time zone DEFAULT now() NOT NULL,
    tenant_id uuid,
    actor_user_id uuid NOT NULL,
    actor_role character varying(50) NOT NULL,
    action character varying(40) NOT NULL,
    entity_type character varying(60) NOT NULL,
    entity_id uuid,
    diff_json jsonb DEFAULT '{}'::jsonb NOT NULL,
    correlation_id character varying(64),
    ip_ua character varying(512),
    trace_id character varying(64),
    CONSTRAINT chk_audit_logs_tenant_platform CHECK (((tenant_id IS NOT NULL) OR ((actor_role)::text ~~ 'platform%'::text)))
);


--
-- Name: clients; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.clients (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    name character varying(200) NOT NULL,
    legal_name character varying(300),
    document character varying(14),
    phone character varying(20),
    slug character varying(60) NOT NULL,
    address_street character varying(300) NOT NULL,
    address_number character varying(20),
    address_complement character varying(100),
    address_neighborhood character varying(100),
    address_city character varying(100) NOT NULL,
    address_state character varying(2) NOT NULL,
    address_zip character varying(8),
    lat numeric(10,7) NOT NULL,
    lng numeric(10,7) NOT NULL,
    notes text,
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT clients_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'inactive'::character varying])::text[])))
);


--
-- Name: COLUMN clients.phone; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.clients.phone IS 'Telefone BR em dígitos com prefixo 55 (ex.: 5511972346639); alinhado a tenants.phone.';


--
-- Name: COLUMN clients.slug; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.clients.slug IS 'Slug do cliente por tenant; utilizado como componente do internal_code das rotas (Módulo 08).';


--
-- Name: driver_credentials; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.driver_credentials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    tenant_code character varying(20) NOT NULL,
    personal_code character varying(10) NOT NULL,
    password_hash character varying(255) NOT NULL,
    temp_password boolean DEFAULT true NOT NULL,
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: driver_device_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.driver_device_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    fcm_token text NOT NULL,
    platform character varying(20) NOT NULL,
    app_version character varying(32),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT driver_device_tokens_platform_check CHECK (((platform)::text = ANY ((ARRAY['android'::character varying, 'ios'::character varying])::text[])))
);


--
-- Name: driver_journeys; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.driver_journeys (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    driver_id uuid NOT NULL,
    operational_date date NOT NULL,
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    started_at timestamp with time zone NOT NULL,
    start_lat numeric(10,7),
    start_lng numeric(10,7),
    ended_at timestamp with time zone,
    end_lat numeric(10,7),
    end_lng numeric(10,7),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT driver_journeys_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'closed'::character varying])::text[])))
);


--
-- Name: drivers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.drivers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    name character varying(200) NOT NULL,
    document character varying(20),
    cnh_number character varying(20),
    cnh_expiry date,
    email character varying(255),
    phone character varying(20),
    address_street character varying(300),
    address_number character varying(20),
    address_neighborhood character varying(100),
    address_city character varying(100),
    address_state character varying(2),
    base_lat numeric(10,7),
    base_lng numeric(10,7),
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT drivers_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'inactive'::character varying])::text[])))
);


--
-- Name: execution_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.execution_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    journey_id uuid,
    route_execution_id uuid,
    event_type character varying(40) NOT NULL,
    passenger_id uuid,
    pickup_point_id uuid,
    payload jsonb,
    client_event_id uuid NOT NULL,
    device_occurred_at timestamp with time zone NOT NULL,
    received_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT execution_events_event_type_check CHECK (((event_type)::text = ANY ((ARRAY['journey_start'::character varying, 'journey_end'::character varying, 'route_start'::character varying, 'route_end'::character varying, 'passenger_boarded'::character varying, 'passenger_absent'::character varying, 'stop_completed'::character varying, 'note'::character varying, 'vehicle_breakdown'::character varying])::text[])))
);


--
-- Name: fuel_efficiency_alerts; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.fuel_efficiency_alerts (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    cost_event_id uuid NOT NULL,
    km_per_liter double precision NOT NULL,
    baseline_km_per_liter double precision NOT NULL,
    deviation_pct double precision NOT NULL,
    severity character varying(20) NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    reviewed_by uuid,
    reviewed_at timestamp with time zone,
    review_note text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT fuel_efficiency_alerts_severity_check CHECK (((severity)::text = ANY ((ARRAY['warning'::character varying, 'critical'::character varying])::text[]))),
    CONSTRAINT fuel_efficiency_alerts_status_check CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'reviewed'::character varying, 'corrected'::character varying])::text[])))
);


--
-- Name: ibge_municipios; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.ibge_municipios (
    codigo_ibge integer NOT NULL,
    uf character(2) NOT NULL,
    nome character varying(200) NOT NULL
);


--
-- Name: journey_vehicle_gps_metrics; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.journey_vehicle_gps_metrics (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    journey_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    useful_km numeric(12,3) DEFAULT 0 NOT NULL,
    dead_km numeric(12,3) DEFAULT 0 NOT NULL,
    point_count integer,
    quality character varying(20) DEFAULT 'unavailable'::character varying NOT NULL,
    algorithm_version character varying(20) NOT NULL,
    computed_at timestamp with time zone,
    finalized_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT journey_vehicle_gps_metrics_quality_check CHECK (((quality)::text = ANY ((ARRAY['good'::character varying, 'sparse'::character varying, 'unavailable'::character varying])::text[])))
);


--
-- Name: occurrence_evidences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.occurrence_evidences (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    occurrence_id uuid NOT NULL,
    kind character varying(20) NOT NULL,
    title character varying(200) NOT NULL,
    description text,
    s3_key text,
    url text,
    uploaded_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT occurrence_evidences_kind_check CHECK (((kind)::text = ANY ((ARRAY['image'::character varying, 'video'::character varying, 'audio'::character varying, 'document'::character varying, 'link'::character varying, 'other'::character varying])::text[])))
);


--
-- Name: occurrence_status_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.occurrence_status_changes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    occurrence_id uuid NOT NULL,
    from_status character varying(20),
    to_status character varying(20) NOT NULL,
    reason text,
    changed_by uuid NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_occurrence_status_changes_from CHECK (((from_status IS NULL) OR ((from_status)::text = ANY ((ARRAY['open'::character varying, 'in_progress'::character varying, 'resolved'::character varying, 'closed'::character varying])::text[])))),
    CONSTRAINT occurrence_status_changes_to_status_check CHECK (((to_status)::text = ANY ((ARRAY['open'::character varying, 'in_progress'::character varying, 'resolved'::character varying, 'closed'::character varying])::text[])))
);


--
-- Name: occurrences; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.occurrences (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    code character varying(32) NOT NULL,
    title character varying(200) NOT NULL,
    description text NOT NULL,
    severity character varying(20) NOT NULL,
    category character varying(40) NOT NULL,
    status character varying(20) NOT NULL,
    vehicle_id uuid,
    driver_id uuid,
    reported_at timestamp with time zone NOT NULL,
    final_report text,
    closed_at timestamp with time zone,
    created_by uuid NOT NULL,
    updated_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT occurrences_severity_check CHECK (((severity)::text = ANY ((ARRAY['low'::character varying, 'medium'::character varying, 'high'::character varying, 'critical'::character varying])::text[]))),
    CONSTRAINT occurrences_status_check CHECK (((status)::text = ANY ((ARRAY['open'::character varying, 'in_progress'::character varying, 'resolved'::character varying, 'closed'::character varying])::text[])))
);


--
-- Name: office_user_credentials; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.office_user_credentials (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    password_hash character varying(255) NOT NULL,
    temp_password boolean DEFAULT true NOT NULL,
    failed_attempts integer DEFAULT 0 NOT NULL,
    locked_until timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: operational_cost_events; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.operational_cost_events (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    event_type character varying(30) NOT NULL,
    occurred_at timestamp with time zone NOT NULL,
    amount numeric(15,2),
    currency character varying(3) DEFAULT 'BRL'::character varying NOT NULL,
    source character varying(20) NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    refers_to_event_id uuid,
    reason text,
    payload jsonb DEFAULT '{}'::jsonb NOT NULL,
    client_event_id uuid NOT NULL,
    CONSTRAINT ck_operational_cost_events_fuel_supply CHECK ((((event_type)::text <> 'fuel_supply'::text) OR ((payload ? 'liters'::text) AND (payload ? 'odometer_km'::text)))),
    CONSTRAINT ck_operational_cost_events_reversal_reason CHECK ((((event_type)::text <> ALL ((ARRAY['reversal'::character varying, 'adjustment'::character varying])::text[])) OR ((refers_to_event_id IS NOT NULL) AND (reason IS NOT NULL) AND (length(TRIM(BOTH FROM reason)) > 0)))),
    CONSTRAINT operational_cost_events_event_type_check CHECK (((event_type)::text = ANY ((ARRAY['fuel_supply'::character varying, 'maintenance'::character varying, 'fixed_charge'::character varying, 'reversal'::character varying, 'adjustment'::character varying])::text[]))),
    CONSTRAINT operational_cost_events_source_check CHECK (((source)::text = ANY ((ARRAY['web'::character varying, 'app_driver'::character varying, 'import'::character varying])::text[])))
);


--
-- Name: passenger_activations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.passenger_activations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    activation_code_hash character varying(255),
    activated_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: passenger_device_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.passenger_device_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    fcm_token text NOT NULL,
    platform character varying(20) NOT NULL,
    app_version character varying(32),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT passenger_device_tokens_platform_check CHECK (((platform)::text = ANY ((ARRAY['android'::character varying, 'ios'::character varying])::text[])))
);


--
-- Name: passengers; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.passengers (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    user_id uuid NOT NULL,
    client_id uuid NOT NULL,
    pickup_point_id uuid,
    name character varying(200) NOT NULL,
    document character varying(20),
    residential_street character varying(300) NOT NULL,
    residential_number character varying(20),
    residential_neighborhood character varying(100),
    residential_city character varying(100) NOT NULL,
    residential_state character varying(2) NOT NULL,
    residential_zip character varying(8),
    residential_lat numeric(10,7),
    residential_lng numeric(10,7),
    geocode_quality character varying(20) DEFAULT 'none'::character varying NOT NULL,
    photo_url character varying(500),
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    route_id uuid,
    CONSTRAINT ck_passengers_route_pickup_null CHECK (((route_id IS NOT NULL) OR (pickup_point_id IS NULL))),
    CONSTRAINT passengers_geocode_quality_check CHECK (((geocode_quality)::text = ANY ((ARRAY['none'::character varying, 'partial'::character varying, 'ok'::character varying])::text[]))),
    CONSTRAINT passengers_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'inactive'::character varying])::text[])))
);


--
-- Name: COLUMN passengers.pickup_point_id; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.passengers.pickup_point_id IS 'NULL = colaborador na bolsa (sem rota / sem paragem). Ativo com rota exige FK válido (regra de aplicação).';


--
-- Name: permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.permissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    code character varying(100) NOT NULL,
    description character varying(200)
);


--
-- Name: pickup_points; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.pickup_points (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    route_id uuid NOT NULL,
    sequence_order integer NOT NULL,
    reference_name character varying(200),
    address_description character varying(500),
    lat numeric(10,7) NOT NULL,
    lng numeric(10,7) NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT pickup_points_sequence_order_check CHECK ((sequence_order >= 1))
);


--
-- Name: recommendation_insights; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.recommendation_insights (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    insight_type character varying(40) NOT NULL,
    severity character varying(20) NOT NULL,
    title character varying(200) NOT NULL,
    summary text NOT NULL,
    context jsonb DEFAULT '{}'::jsonb NOT NULL,
    related_route_ids uuid[],
    estimated_impact_score numeric(10,4),
    valid_from timestamp with time zone NOT NULL,
    valid_until timestamp with time zone NOT NULL,
    dismissed_at timestamp with time zone,
    dismissed_by uuid,
    snooze_until timestamp with time zone,
    snoozed_by uuid,
    batch_job_id character varying(64),
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT ck_recommendation_insights_valid_window CHECK ((valid_until >= valid_from)),
    CONSTRAINT recommendation_insights_insight_type_check CHECK (((insight_type)::text = ANY ((ARRAY['low_occupancy'::character varying, 'high_cost_per_km'::character varying, 'geo_overlap'::character varying, 'oversized_vehicle'::character varying])::text[]))),
    CONSTRAINT recommendation_insights_severity_check CHECK (((severity)::text = ANY ((ARRAY['info'::character varying, 'warning'::character varying, 'critical'::character varying])::text[])))
);


--
-- Name: recommendation_snoozes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.recommendation_snoozes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    insight_type character varying(40) NOT NULL,
    route_id uuid NOT NULL,
    snooze_until timestamp with time zone NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: refresh_tokens; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.refresh_tokens (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    token_hash character varying(255) NOT NULL,
    role character varying(50) NOT NULL,
    expires_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    revoked_at timestamp with time zone
);


--
-- Name: role_permissions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.role_permissions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    role_id uuid NOT NULL,
    permission_id uuid NOT NULL
);


--
-- Name: roles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(50) NOT NULL,
    scope character varying(20) NOT NULL,
    description character varying(200),
    CONSTRAINT roles_scope_check CHECK (((scope)::text = ANY ((ARRAY['tenant'::character varying, 'platform'::character varying])::text[])))
);


--
-- Name: route_execution_gps_metrics; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_execution_gps_metrics (
    route_execution_id uuid NOT NULL,
    tenant_id uuid NOT NULL,
    useful_km numeric(12,3),
    useful_km_estimated boolean DEFAULT false NOT NULL,
    point_count integer,
    quality character varying(20) DEFAULT 'unavailable'::character varying NOT NULL,
    algorithm_version character varying(20) NOT NULL,
    computed_at timestamp with time zone,
    finalized_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_execution_gps_metrics_quality_check CHECK (((quality)::text = ANY ((ARRAY['good'::character varying, 'sparse'::character varying, 'unavailable'::character varying])::text[])))
);


--
-- Name: route_executions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_executions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    journey_id uuid NOT NULL,
    route_id uuid NOT NULL,
    operational_date date NOT NULL,
    direction character varying(20) NOT NULL,
    effective_vehicle_id uuid NOT NULL,
    effective_driver_id uuid NOT NULL,
    status character varying(40) DEFAULT 'planned'::character varying NOT NULL,
    started_at timestamp with time zone,
    ended_at timestamp with time zone,
    route_published_version integer,
    contingencia_ref uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_executions_direction_check CHECK (((direction)::text = ANY ((ARRAY['outbound'::character varying, 'inbound'::character varying])::text[]))),
    CONSTRAINT route_executions_route_published_version_check CHECK (((route_published_version IS NULL) OR (route_published_version >= 0))),
    CONSTRAINT route_executions_status_check CHECK (((status)::text = ANY ((ARRAY['planned'::character varying, 'in_progress'::character varying, 'completed'::character varying, 'interrupted_contingency'::character varying, 'awaiting_driver'::character varying, 'cancelled'::character varying])::text[])))
);


--
-- Name: route_generation_execution_routes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_generation_execution_routes (
    execution_id uuid NOT NULL,
    route_id uuid NOT NULL,
    link_status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_generation_execution_routes_link_status_check CHECK (((link_status)::text = ANY ((ARRAY['pending'::character varying, 'approved'::character varying, 'rejected'::character varying])::text[])))
);


--
-- Name: route_generation_executions; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_generation_executions (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    client_id uuid,
    created_by uuid NOT NULL,
    status character varying(20) DEFAULT 'pending'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_generation_executions_status_check CHECK (((status)::text = ANY ((ARRAY['pending'::character varying, 'closed'::character varying])::text[])))
);


--
-- Name: route_internal_code_counters; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_internal_code_counters (
    tenant_id uuid NOT NULL,
    client_id uuid NOT NULL,
    next_seq integer DEFAULT 1 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_internal_code_counters_next_seq_check CHECK ((next_seq >= 1))
);


--
-- Name: TABLE route_internal_code_counters; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON TABLE public.route_internal_code_counters IS 'Contador sequencial de internal_code por (tenant, cliente). Serviço GenerateInternalCode faz UPSERT ... RETURNING next_seq e incrementa.';


--
-- Name: route_simulation_input_snapshots; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_simulation_input_snapshots (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    simulation_id uuid NOT NULL,
    entity_type character varying(40) NOT NULL,
    entity_id uuid NOT NULL,
    captured_entity_updated_at timestamp with time zone NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    CONSTRAINT route_simulation_input_snapshots_entity_type_check CHECK (((entity_type)::text = ANY ((ARRAY['route'::character varying, 'passenger'::character varying, 'vehicle'::character varying, 'pickup_point'::character varying])::text[])))
);


--
-- Name: route_simulation_results; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_simulation_results (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    simulation_id uuid NOT NULL,
    km_before numeric(12,3),
    km_after numeric(12,3),
    estimated_cost_before numeric(15,2),
    estimated_cost_after numeric(15,2),
    estimated_savings numeric(15,2),
    confidence_interval_pct numeric(5,2),
    proposed_routes jsonb NOT NULL,
    map_comparative_data jsonb,
    disclaimers jsonb DEFAULT '[]'::jsonb NOT NULL,
    proposal_pdf_internal_s3_key character varying(500),
    proposal_pdf_factory_s3_key character varying(500),
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: route_simulations; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.route_simulations (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    client_id uuid NOT NULL,
    name character varying(200) NOT NULL,
    description text,
    simulation_type character varying(30) NOT NULL,
    input_route_ids uuid[] NOT NULL,
    parameters jsonb DEFAULT '{}'::jsonb NOT NULL,
    status character varying(40) DEFAULT 'generated'::character varying NOT NULL,
    algorithm_version character varying(30) NOT NULL,
    created_by uuid NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    scheduled_implement_on date,
    implemented_at timestamp with time zone,
    implemented_by uuid,
    notifications_sent_at timestamp with time zone,
    rejection_reason text,
    discard_reason text,
    factory_approval_notes text,
    CONSTRAINT ck_route_simulations_input_routes_non_empty CHECK ((cardinality(input_route_ids) >= 1)),
    CONSTRAINT route_simulations_simulation_type_check CHECK (((simulation_type)::text = ANY ((ARRAY['reorganization'::character varying, 'merge'::character varying, 'split'::character varying, 'vehicle_change'::character varying, 'fuel_price_scenario'::character varying])::text[]))),
    CONSTRAINT route_simulations_status_check CHECK (((status)::text = ANY ((ARRAY['generated'::character varying, 'proposed'::character varying, 'pending_factory_approval'::character varying, 'approved'::character varying, 'scheduled'::character varying, 'implemented'::character varying, 'rejected'::character varying, 'discarded'::character varying])::text[])))
);


--
-- Name: routes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.routes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    client_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    driver_id uuid NOT NULL,
    internal_code character varying(80) NOT NULL,
    code character varying(50) NOT NULL,
    name character varying(200) NOT NULL,
    arrival_deadline time without time zone NOT NULL,
    status character varying(20) DEFAULT 'draft'::character varying NOT NULL,
    operational_status character varying(20) DEFAULT 'inactive'::character varying NOT NULL,
    operational_status_changed_at timestamp with time zone DEFAULT now() NOT NULL,
    encoded_polyline text,
    estimated_distance_km numeric(10,3),
    estimated_travel_duration_min integer,
    geometry_calculated_at timestamp with time zone,
    published_version integer DEFAULT 0 NOT NULL,
    last_published_at timestamp with time zone,
    parameters_snapshot jsonb,
    duration_override_approved boolean DEFAULT false NOT NULL,
    duration_override_approved_by uuid,
    duration_override_approved_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    approval_status character varying(30) DEFAULT 'approved'::character varying NOT NULL,
    CONSTRAINT routes_approval_status_check CHECK (((approval_status)::text = ANY ((ARRAY['approved'::character varying, 'awaiting_approval'::character varying])::text[]))),
    CONSTRAINT routes_estimated_distance_km_check CHECK (((estimated_distance_km IS NULL) OR (estimated_distance_km >= (0)::numeric))),
    CONSTRAINT routes_estimated_travel_duration_min_check CHECK (((estimated_travel_duration_min IS NULL) OR (estimated_travel_duration_min >= 0))),
    CONSTRAINT routes_operational_status_check CHECK (((operational_status)::text = ANY ((ARRAY['active'::character varying, 'inactive_pending'::character varying, 'inactive'::character varying])::text[]))),
    CONSTRAINT routes_published_version_check CHECK ((published_version >= 0)),
    CONSTRAINT routes_status_check CHECK (((status)::text = ANY ((ARRAY['draft'::character varying, 'published'::character varying, 'archived'::character varying])::text[])))
);


--
-- Name: COLUMN routes.internal_code; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.routes.internal_code IS 'Código interno imutável (R-<slug-cliente>-<seq>) gerado pelo sistema na criação. Identidade técnica para auditoria.';


--
-- Name: COLUMN routes.code; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.routes.code IS 'Código comercial editável pelo operador, único por tenant.';


--
-- Name: COLUMN routes.operational_status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.routes.operational_status IS 'Governado pelo módulo 03 via RouteOperationalStatusPort. API pública não aceita mutação direta.';


--
-- Name: COLUMN routes.approval_status; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.routes.approval_status IS 'Human approval for motor/manual composition changes: approved = operável para revisão de produto; awaiting_approval = Proposta de Rota.';


--
-- Name: tenant_configs; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tenant_configs (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    max_route_duration_min integer DEFAULT 120 NOT NULL,
    default_arrival_buffer_min integer DEFAULT 30 NOT NULL,
    min_stop_distance_m integer DEFAULT 100 NOT NULL,
    gps_interval_route_s integer DEFAULT 10 NOT NULL,
    gps_interval_idle_s integer DEFAULT 30 NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    pickup_point_snap_max_meters integer DEFAULT 50 NOT NULL,
    CONSTRAINT tenant_configs_default_arrival_buffer_min_check CHECK (((default_arrival_buffer_min >= 0) AND (default_arrival_buffer_min <= 120))),
    CONSTRAINT tenant_configs_gps_interval_idle_s_check CHECK (((gps_interval_idle_s >= 10) AND (gps_interval_idle_s <= 120))),
    CONSTRAINT tenant_configs_gps_interval_route_s_check CHECK (((gps_interval_route_s >= 5) AND (gps_interval_route_s <= 60))),
    CONSTRAINT tenant_configs_max_route_duration_min_check CHECK (((max_route_duration_min >= 30) AND (max_route_duration_min <= 480))),
    CONSTRAINT tenant_configs_min_stop_distance_m_check CHECK (((min_stop_distance_m >= 0) AND (min_stop_distance_m <= 5000))),
    CONSTRAINT tenant_configs_pickup_point_snap_max_meters_check CHECK (((pickup_point_snap_max_meters >= 10) AND (pickup_point_snap_max_meters <= 500)))
);


--
-- Name: COLUMN tenant_configs.pickup_point_snap_max_meters; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.tenant_configs.pickup_point_snap_max_meters IS 'Max distance (m) from map click to snapped road point (OSRM nearest).';


--
-- Name: tenants; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.tenants (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    name character varying(200) NOT NULL,
    legal_name character varying(300) NOT NULL,
    document character varying(14) NOT NULL,
    email character varying(255) NOT NULL,
    phone character varying(20),
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    timezone character varying(50) DEFAULT 'America/Sao_Paulo'::character varying NOT NULL,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    ibge_municipio_id integer NOT NULL,
    CONSTRAINT tenants_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'suspended'::character varying])::text[])))
);


--
-- Name: user_roles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.user_roles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    user_id uuid NOT NULL,
    role_id uuid NOT NULL,
    tenant_id uuid,
    created_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: users; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.users (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid,
    name character varying(255) NOT NULL,
    email character varying(255),
    phone character varying(20),
    cognito_sub character varying(255),
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    last_login_at timestamp with time zone,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    sector character varying(120),
    CONSTRAINT users_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'inactive'::character varying])::text[])))
);


--
-- Name: COLUMN users.sector; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.users.sector IS 'Setor/área na empresa (colaboradores de escritório; texto livre).';


--
-- Name: vehicle_live_position; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vehicle_live_position (
    tenant_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    journey_id uuid NOT NULL,
    route_execution_id uuid,
    recorded_at timestamp with time zone NOT NULL,
    received_at timestamp with time zone NOT NULL,
    lat double precision NOT NULL,
    lng double precision NOT NULL,
    accuracy_m double precision,
    speed_kmh double precision,
    heading double precision,
    updated_at timestamp with time zone DEFAULT now() NOT NULL
);


--
-- Name: vehicle_status_changes; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vehicle_status_changes (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    from_status character varying(20),
    to_status character varying(20) NOT NULL,
    changed_at timestamp with time zone DEFAULT now() NOT NULL,
    changed_by uuid,
    reason text,
    notes text,
    CONSTRAINT ck_vehicle_status_transition CHECK (((from_status IS NULL) OR ((from_status)::text IS DISTINCT FROM (to_status)::text))),
    CONSTRAINT vehicle_status_changes_from_status_check CHECK (((from_status IS NULL) OR ((from_status)::text = ANY ((ARRAY['active'::character varying, 'maintenance'::character varying, 'inactive'::character varying])::text[])))),
    CONSTRAINT vehicle_status_changes_to_status_check CHECK (((to_status)::text = ANY ((ARRAY['active'::character varying, 'maintenance'::character varying, 'inactive'::character varying])::text[])))
);


--
-- Name: vehicle_telemetry_points; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vehicle_telemetry_points (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    vehicle_id uuid NOT NULL,
    journey_id uuid NOT NULL,
    route_execution_id uuid,
    recorded_at timestamp with time zone NOT NULL,
    received_at timestamp with time zone NOT NULL,
    lat double precision NOT NULL,
    lng double precision NOT NULL,
    accuracy_m double precision,
    speed_kmh double precision,
    heading double precision
)
PARTITION BY RANGE (recorded_at);


--
-- Name: vehicles; Type: TABLE; Schema: public; Owner: -
--

CREATE TABLE public.vehicles (
    id uuid DEFAULT gen_random_uuid() NOT NULL,
    tenant_id uuid NOT NULL,
    license_plate character varying(10) NOT NULL,
    internal_code character varying(30),
    brand character varying(50),
    model character varying(100),
    manufacture_year integer,
    passenger_capacity integer NOT NULL,
    status character varying(20) DEFAULT 'active'::character varying NOT NULL,
    notes text,
    created_at timestamp with time zone DEFAULT now() NOT NULL,
    updated_at timestamp with time zone DEFAULT now() NOT NULL,
    vehicle_category character varying(30),
    CONSTRAINT vehicles_manufacture_year_check CHECK (((manufacture_year IS NULL) OR ((manufacture_year >= 1990) AND (manufacture_year <= 2100)))),
    CONSTRAINT vehicles_passenger_capacity_check CHECK (((passenger_capacity >= 1) AND (passenger_capacity <= 200))),
    CONSTRAINT vehicles_status_check CHECK (((status)::text = ANY ((ARRAY['active'::character varying, 'maintenance'::character varying, 'inactive'::character varying])::text[]))),
    CONSTRAINT vehicles_vehicle_category_check CHECK (((vehicle_category IS NULL) OR ((vehicle_category)::text = ANY ((ARRAY['van'::character varying, 'micro_onibus'::character varying, 'onibus'::character varying, 'car'::character varying])::text[]))))
);


--
-- Name: COLUMN vehicles.vehicle_category; Type: COMMENT; Schema: public; Owner: -
--

COMMENT ON COLUMN public.vehicles.vehicle_category IS 'Categoria para validação RN-08.33 no motor automático.';


--
-- Name: audit_logs audit_logs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_pkey PRIMARY KEY (id);


--
-- Name: clients clients_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT clients_pkey PRIMARY KEY (id);


--
-- Name: driver_credentials driver_credentials_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_credentials
    ADD CONSTRAINT driver_credentials_pkey PRIMARY KEY (id);


--
-- Name: driver_device_tokens driver_device_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_device_tokens
    ADD CONSTRAINT driver_device_tokens_pkey PRIMARY KEY (id);


--
-- Name: driver_journeys driver_journeys_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_journeys
    ADD CONSTRAINT driver_journeys_pkey PRIMARY KEY (id);


--
-- Name: drivers drivers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drivers
    ADD CONSTRAINT drivers_pkey PRIMARY KEY (id);


--
-- Name: execution_events execution_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_pkey PRIMARY KEY (id);


--
-- Name: fuel_efficiency_alerts fuel_efficiency_alerts_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fuel_efficiency_alerts
    ADD CONSTRAINT fuel_efficiency_alerts_pkey PRIMARY KEY (id);


--
-- Name: ibge_municipios ibge_municipios_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.ibge_municipios
    ADD CONSTRAINT ibge_municipios_pkey PRIMARY KEY (codigo_ibge);


--
-- Name: journey_vehicle_gps_metrics journey_vehicle_gps_metrics_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.journey_vehicle_gps_metrics
    ADD CONSTRAINT journey_vehicle_gps_metrics_pkey PRIMARY KEY (id);


--
-- Name: occurrence_evidences occurrence_evidences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_evidences
    ADD CONSTRAINT occurrence_evidences_pkey PRIMARY KEY (id);


--
-- Name: occurrence_status_changes occurrence_status_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_status_changes
    ADD CONSTRAINT occurrence_status_changes_pkey PRIMARY KEY (id);


--
-- Name: occurrences occurrences_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_pkey PRIMARY KEY (id);


--
-- Name: office_user_credentials office_user_credentials_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_user_credentials
    ADD CONSTRAINT office_user_credentials_pkey PRIMARY KEY (id);


--
-- Name: operational_cost_events operational_cost_events_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.operational_cost_events
    ADD CONSTRAINT operational_cost_events_pkey PRIMARY KEY (id);


--
-- Name: passenger_activations passenger_activations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_activations
    ADD CONSTRAINT passenger_activations_pkey PRIMARY KEY (id);


--
-- Name: passenger_device_tokens passenger_device_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_device_tokens
    ADD CONSTRAINT passenger_device_tokens_pkey PRIMARY KEY (id);


--
-- Name: passengers passengers_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_pkey PRIMARY KEY (id);


--
-- Name: permissions permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT permissions_pkey PRIMARY KEY (id);


--
-- Name: pickup_points pickup_points_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pickup_points
    ADD CONSTRAINT pickup_points_pkey PRIMARY KEY (id);


--
-- Name: recommendation_insights recommendation_insights_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_insights
    ADD CONSTRAINT recommendation_insights_pkey PRIMARY KEY (id);


--
-- Name: recommendation_snoozes recommendation_snoozes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_snoozes
    ADD CONSTRAINT recommendation_snoozes_pkey PRIMARY KEY (id);


--
-- Name: refresh_tokens refresh_tokens_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_pkey PRIMARY KEY (id);


--
-- Name: role_permissions role_permissions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_pkey PRIMARY KEY (id);


--
-- Name: roles roles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT roles_pkey PRIMARY KEY (id);


--
-- Name: route_execution_gps_metrics route_execution_gps_metrics_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_execution_gps_metrics
    ADD CONSTRAINT route_execution_gps_metrics_pkey PRIMARY KEY (route_execution_id);


--
-- Name: route_executions route_executions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_pkey PRIMARY KEY (id);


--
-- Name: route_generation_execution_routes route_generation_execution_routes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_execution_routes
    ADD CONSTRAINT route_generation_execution_routes_pkey PRIMARY KEY (execution_id, route_id);


--
-- Name: route_generation_executions route_generation_executions_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_executions
    ADD CONSTRAINT route_generation_executions_pkey PRIMARY KEY (id);


--
-- Name: route_internal_code_counters route_internal_code_counters_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_internal_code_counters
    ADD CONSTRAINT route_internal_code_counters_pkey PRIMARY KEY (tenant_id, client_id);


--
-- Name: route_simulation_input_snapshots route_simulation_input_snapshots_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_input_snapshots
    ADD CONSTRAINT route_simulation_input_snapshots_pkey PRIMARY KEY (id);


--
-- Name: route_simulation_results route_simulation_results_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_results
    ADD CONSTRAINT route_simulation_results_pkey PRIMARY KEY (id);


--
-- Name: route_simulations route_simulations_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulations
    ADD CONSTRAINT route_simulations_pkey PRIMARY KEY (id);


--
-- Name: routes routes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_pkey PRIMARY KEY (id);


--
-- Name: tenant_configs tenant_configs_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenant_configs
    ADD CONSTRAINT tenant_configs_pkey PRIMARY KEY (id);


--
-- Name: tenants tenants_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT tenants_pkey PRIMARY KEY (id);


--
-- Name: clients uq_clients_tenant_document; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT uq_clients_tenant_document UNIQUE (tenant_id, document);


--
-- Name: clients uq_clients_tenant_slug; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT uq_clients_tenant_slug UNIQUE (tenant_id, slug);


--
-- Name: driver_credentials uq_driver_credentials_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_credentials
    ADD CONSTRAINT uq_driver_credentials_user UNIQUE (user_id);


--
-- Name: driver_device_tokens uq_driver_device_user_token; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_device_tokens
    ADD CONSTRAINT uq_driver_device_user_token UNIQUE (user_id, fcm_token);


--
-- Name: driver_journeys uq_driver_journeys_tenant_driver_date; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_journeys
    ADD CONSTRAINT uq_driver_journeys_tenant_driver_date UNIQUE (tenant_id, driver_id, operational_date);


--
-- Name: driver_credentials uq_driver_tenant_personal; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_credentials
    ADD CONSTRAINT uq_driver_tenant_personal UNIQUE (tenant_code, personal_code);


--
-- Name: drivers uq_drivers_tenant_document; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drivers
    ADD CONSTRAINT uq_drivers_tenant_document UNIQUE (tenant_id, document);


--
-- Name: drivers uq_drivers_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drivers
    ADD CONSTRAINT uq_drivers_user UNIQUE (user_id);


--
-- Name: execution_events uq_execution_events_client_event; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT uq_execution_events_client_event UNIQUE (tenant_id, client_event_id);


--
-- Name: journey_vehicle_gps_metrics uq_journey_vehicle_gps_metrics; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.journey_vehicle_gps_metrics
    ADD CONSTRAINT uq_journey_vehicle_gps_metrics UNIQUE (tenant_id, journey_id, vehicle_id);


--
-- Name: occurrences uq_occurrences_tenant_code; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT uq_occurrences_tenant_code UNIQUE (tenant_id, code);


--
-- Name: office_user_credentials uq_office_user_credentials_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_user_credentials
    ADD CONSTRAINT uq_office_user_credentials_user UNIQUE (user_id);


--
-- Name: passenger_activations uq_passenger_activations_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_activations
    ADD CONSTRAINT uq_passenger_activations_user UNIQUE (user_id);


--
-- Name: passenger_device_tokens uq_passenger_device_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_device_tokens
    ADD CONSTRAINT uq_passenger_device_user UNIQUE (user_id);


--
-- Name: passengers uq_passengers_tenant_document; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT uq_passengers_tenant_document UNIQUE (tenant_id, document);


--
-- Name: passengers uq_passengers_user; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT uq_passengers_user UNIQUE (user_id);


--
-- Name: permissions uq_permissions_code; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.permissions
    ADD CONSTRAINT uq_permissions_code UNIQUE (code);


--
-- Name: pickup_points uq_pickup_points_route_sequence; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pickup_points
    ADD CONSTRAINT uq_pickup_points_route_sequence UNIQUE (tenant_id, route_id, sequence_order);


--
-- Name: recommendation_snoozes uq_recommendation_snoozes_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_snoozes
    ADD CONSTRAINT uq_recommendation_snoozes_key UNIQUE (tenant_id, insight_type, route_id);


--
-- Name: refresh_tokens uq_refresh_token_hash; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT uq_refresh_token_hash UNIQUE (token_hash);


--
-- Name: role_permissions uq_role_permission; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT uq_role_permission UNIQUE (role_id, permission_id);


--
-- Name: roles uq_roles_name; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.roles
    ADD CONSTRAINT uq_roles_name UNIQUE (name);


--
-- Name: route_simulation_input_snapshots uq_route_simulation_input_snapshots_key; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_input_snapshots
    ADD CONSTRAINT uq_route_simulation_input_snapshots_key UNIQUE (simulation_id, entity_type, entity_id);


--
-- Name: route_simulation_results uq_route_simulation_results_simulation; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_results
    ADD CONSTRAINT uq_route_simulation_results_simulation UNIQUE (simulation_id);


--
-- Name: routes uq_routes_tenant_code; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT uq_routes_tenant_code UNIQUE (tenant_id, code);


--
-- Name: routes uq_routes_tenant_internal_code; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT uq_routes_tenant_internal_code UNIQUE (tenant_id, internal_code);


--
-- Name: tenant_configs uq_tenant_configs_tenant; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenant_configs
    ADD CONSTRAINT uq_tenant_configs_tenant UNIQUE (tenant_id);


--
-- Name: tenants uq_tenants_document; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT uq_tenants_document UNIQUE (document);


--
-- Name: user_roles uq_user_role_tenant; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT uq_user_role_tenant UNIQUE (user_id, role_id, tenant_id);


--
-- Name: users uq_users_cognito_sub; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT uq_users_cognito_sub UNIQUE (cognito_sub);


--
-- Name: vehicles uq_vehicles_tenant_plate; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicles
    ADD CONSTRAINT uq_vehicles_tenant_plate UNIQUE (tenant_id, license_plate);


--
-- Name: user_roles user_roles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_pkey PRIMARY KEY (id);


--
-- Name: users users_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_pkey PRIMARY KEY (id);


--
-- Name: vehicle_live_position vehicle_live_position_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_live_position
    ADD CONSTRAINT vehicle_live_position_pkey PRIMARY KEY (tenant_id, vehicle_id);


--
-- Name: vehicle_status_changes vehicle_status_changes_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_status_changes
    ADD CONSTRAINT vehicle_status_changes_pkey PRIMARY KEY (id);


--
-- Name: vehicle_telemetry_points vehicle_telemetry_points_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_telemetry_points
    ADD CONSTRAINT vehicle_telemetry_points_pkey PRIMARY KEY (recorded_at, vehicle_id, id);


--
-- Name: vehicles vehicles_pkey; Type: CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicles
    ADD CONSTRAINT vehicles_pkey PRIMARY KEY (id);


--
-- Name: idx_audit_logs_actor_ts; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_actor_ts ON public.audit_logs USING btree (actor_user_id, ts DESC);


--
-- Name: idx_audit_logs_entity; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_entity ON public.audit_logs USING btree (entity_type, entity_id, ts DESC);


--
-- Name: idx_audit_logs_tenant_ts; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_audit_logs_tenant_ts ON public.audit_logs USING btree (tenant_id, ts DESC);


--
-- Name: idx_clients_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_clients_tenant ON public.clients USING btree (tenant_id);


--
-- Name: idx_clients_tenant_name; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_clients_tenant_name ON public.clients USING btree (tenant_id, name, id);


--
-- Name: idx_clients_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_clients_tenant_status ON public.clients USING btree (tenant_id, status);


--
-- Name: idx_driver_cred_lookup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_cred_lookup ON public.driver_credentials USING btree (tenant_code, personal_code);


--
-- Name: idx_driver_device_tokens_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_device_tokens_tenant ON public.driver_device_tokens USING btree (tenant_id);


--
-- Name: idx_driver_device_tokens_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_device_tokens_user ON public.driver_device_tokens USING btree (user_id);


--
-- Name: idx_driver_journeys_tenant_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_journeys_tenant_date ON public.driver_journeys USING btree (tenant_id, operational_date);


--
-- Name: idx_driver_journeys_tenant_driver; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_journeys_tenant_driver ON public.driver_journeys USING btree (tenant_id, driver_id);


--
-- Name: idx_driver_journeys_tenant_driver_status_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_driver_journeys_tenant_driver_status_date ON public.driver_journeys USING btree (tenant_id, driver_id, operational_date) WHERE ((status)::text = 'active'::text);


--
-- Name: idx_drivers_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_drivers_tenant ON public.drivers USING btree (tenant_id);


--
-- Name: idx_drivers_tenant_cnh_expiry; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_drivers_tenant_cnh_expiry ON public.drivers USING btree (tenant_id, cnh_expiry) WHERE (cnh_expiry IS NOT NULL);


--
-- Name: idx_drivers_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_drivers_tenant_status ON public.drivers USING btree (tenant_id, status);


--
-- Name: idx_execution_events_journey; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_execution_events_journey ON public.execution_events USING btree (tenant_id, journey_id, device_occurred_at);


--
-- Name: idx_execution_events_lookup_client; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_execution_events_lookup_client ON public.execution_events USING btree (tenant_id, client_event_id);


--
-- Name: idx_execution_events_route_execution; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_execution_events_route_execution ON public.execution_events USING btree (tenant_id, route_execution_id, device_occurred_at);


--
-- Name: idx_fuel_efficiency_alerts_cost_event; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_fuel_efficiency_alerts_cost_event ON public.fuel_efficiency_alerts USING btree (cost_event_id);


--
-- Name: idx_fuel_efficiency_alerts_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_fuel_efficiency_alerts_tenant_status ON public.fuel_efficiency_alerts USING btree (tenant_id, status, created_at DESC);


--
-- Name: idx_ibge_municipios_uf_nome; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_ibge_municipios_uf_nome ON public.ibge_municipios USING btree (uf, nome);


--
-- Name: idx_journey_vehicle_gps_metrics_journey; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_journey_vehicle_gps_metrics_journey ON public.journey_vehicle_gps_metrics USING btree (tenant_id, journey_id);


--
-- Name: idx_occurrence_evidences_tenant_occurrence; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_occurrence_evidences_tenant_occurrence ON public.occurrence_evidences USING btree (tenant_id, occurrence_id, created_at DESC);


--
-- Name: idx_occurrence_status_changes_tenant_occurrence; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_occurrence_status_changes_tenant_occurrence ON public.occurrence_status_changes USING btree (tenant_id, occurrence_id, changed_at DESC);


--
-- Name: idx_occurrences_tenant_driver; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_occurrences_tenant_driver ON public.occurrences USING btree (tenant_id, driver_id);


--
-- Name: idx_occurrences_tenant_status_reported; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_occurrences_tenant_status_reported ON public.occurrences USING btree (tenant_id, status, reported_at DESC);


--
-- Name: idx_occurrences_tenant_vehicle; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_occurrences_tenant_vehicle ON public.occurrences USING btree (tenant_id, vehicle_id);


--
-- Name: idx_office_user_credentials_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_office_user_credentials_user ON public.office_user_credentials USING btree (user_id);


--
-- Name: idx_operational_cost_events_occurrence_payload; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_operational_cost_events_occurrence_payload ON public.operational_cost_events USING btree (tenant_id, ((payload ->> 'occurrence_id'::text))) WHERE (payload ? 'occurrence_id'::text);


--
-- Name: idx_operational_cost_events_refers; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_operational_cost_events_refers ON public.operational_cost_events USING btree (tenant_id, refers_to_event_id) WHERE (refers_to_event_id IS NOT NULL);


--
-- Name: idx_operational_cost_events_tenant_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_operational_cost_events_tenant_created ON public.operational_cost_events USING btree (tenant_id, created_at DESC);


--
-- Name: idx_operational_cost_events_tenant_vehicle_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_operational_cost_events_tenant_vehicle_time ON public.operational_cost_events USING btree (tenant_id, vehicle_id, occurred_at DESC);


--
-- Name: idx_passenger_device_tokens_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passenger_device_tokens_tenant ON public.passenger_device_tokens USING btree (tenant_id);


--
-- Name: idx_passengers_client; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_client ON public.passengers USING btree (tenant_id, client_id);


--
-- Name: idx_passengers_document_digits_trgm; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_document_digits_trgm ON public.passengers USING gin (regexp_replace((COALESCE(document, ''::character varying))::text, '[^0-9]'::text, ''::text, 'g'::text) public.gin_trgm_ops) WHERE (document IS NOT NULL);


--
-- Name: idx_passengers_document_trgm; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_document_trgm ON public.passengers USING gin (document public.gin_trgm_ops) WHERE (document IS NOT NULL);


--
-- Name: idx_passengers_name_trgm; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_name_trgm ON public.passengers USING gin (name public.gin_trgm_ops);


--
-- Name: idx_passengers_no_route; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_no_route ON public.passengers USING btree (tenant_id, created_at DESC) WHERE (route_id IS NULL);


--
-- Name: idx_passengers_pickup_point; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_pickup_point ON public.passengers USING btree (tenant_id, pickup_point_id);


--
-- Name: idx_passengers_route; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_route ON public.passengers USING btree (tenant_id, route_id) WHERE (route_id IS NOT NULL);


--
-- Name: idx_passengers_route_no_pickup; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_route_no_pickup ON public.passengers USING btree (tenant_id, route_id) WHERE ((route_id IS NOT NULL) AND (pickup_point_id IS NULL));


--
-- Name: idx_passengers_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_tenant ON public.passengers USING btree (tenant_id);


--
-- Name: idx_passengers_tenant_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_tenant_created_at ON public.passengers USING btree (tenant_id, created_at DESC, id DESC);


--
-- Name: idx_passengers_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_passengers_tenant_status ON public.passengers USING btree (tenant_id, status);


--
-- Name: idx_pickup_points_route; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_pickup_points_route ON public.pickup_points USING btree (tenant_id, route_id);


--
-- Name: idx_recommendation_insights_dedupe; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_recommendation_insights_dedupe ON public.recommendation_insights USING btree (tenant_id, insight_type, related_route_ids, valid_from);


--
-- Name: idx_recommendation_insights_tenant_active; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_recommendation_insights_tenant_active ON public.recommendation_insights USING btree (tenant_id, valid_until DESC) WHERE (dismissed_at IS NULL);


--
-- Name: idx_recommendation_insights_tenant_type; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_recommendation_insights_tenant_type ON public.recommendation_insights USING btree (tenant_id, insight_type, created_at DESC);


--
-- Name: idx_recommendation_snoozes_tenant_until; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_recommendation_snoozes_tenant_until ON public.recommendation_snoozes USING btree (tenant_id, snooze_until DESC);


--
-- Name: idx_refresh_tokens_expires; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_expires ON public.refresh_tokens USING btree (expires_at) WHERE (revoked_at IS NULL);


--
-- Name: idx_refresh_tokens_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_refresh_tokens_user ON public.refresh_tokens USING btree (user_id);


--
-- Name: idx_route_exec_gps_metrics_tenant_computed; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_exec_gps_metrics_tenant_computed ON public.route_execution_gps_metrics USING btree (tenant_id, computed_at DESC);


--
-- Name: idx_route_executions_contingency; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_executions_contingency ON public.route_executions USING btree (tenant_id, contingencia_ref);


--
-- Name: idx_route_executions_journey; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_executions_journey ON public.route_executions USING btree (tenant_id, journey_id);


--
-- Name: idx_route_executions_route; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_executions_route ON public.route_executions USING btree (tenant_id, route_id);


--
-- Name: idx_route_executions_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_executions_status ON public.route_executions USING btree (tenant_id, status);


--
-- Name: idx_route_executions_tenant_date; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_executions_tenant_date ON public.route_executions USING btree (tenant_id, operational_date);


--
-- Name: idx_route_gen_exec_routes_route; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_gen_exec_routes_route ON public.route_generation_execution_routes USING btree (route_id);


--
-- Name: idx_route_gen_exec_tenant_created; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_gen_exec_tenant_created ON public.route_generation_executions USING btree (tenant_id, created_at DESC);


--
-- Name: idx_route_gen_exec_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_gen_exec_tenant_status ON public.route_generation_executions USING btree (tenant_id, status);


--
-- Name: idx_route_simulation_input_snapshots_simulation; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_simulation_input_snapshots_simulation ON public.route_simulation_input_snapshots USING btree (simulation_id);


--
-- Name: idx_route_simulation_results_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_simulation_results_tenant ON public.route_simulation_results USING btree (tenant_id);


--
-- Name: idx_route_simulations_tenant_client; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_simulations_tenant_client ON public.route_simulations USING btree (tenant_id, client_id, created_at DESC);


--
-- Name: idx_route_simulations_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_route_simulations_tenant_status ON public.route_simulations USING btree (tenant_id, status, scheduled_implement_on);


--
-- Name: idx_routes_driver; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_driver ON public.routes USING btree (tenant_id, driver_id);


--
-- Name: idx_routes_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant ON public.routes USING btree (tenant_id);


--
-- Name: idx_routes_tenant_approval_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant_approval_status ON public.routes USING btree (tenant_id, approval_status);


--
-- Name: idx_routes_tenant_client; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant_client ON public.routes USING btree (tenant_id, client_id);


--
-- Name: idx_routes_tenant_client_created_at; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant_client_created_at ON public.routes USING btree (tenant_id, client_id, created_at DESC, id DESC);


--
-- Name: idx_routes_tenant_operational; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant_operational ON public.routes USING btree (tenant_id, operational_status);


--
-- Name: idx_routes_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_tenant_status ON public.routes USING btree (tenant_id, status);


--
-- Name: idx_routes_vehicle; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_routes_vehicle ON public.routes USING btree (tenant_id, vehicle_id);


--
-- Name: idx_tenants_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_tenants_status ON public.tenants USING btree (status);


--
-- Name: idx_user_roles_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_roles_tenant ON public.user_roles USING btree (tenant_id);


--
-- Name: idx_user_roles_user; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_user_roles_user ON public.user_roles USING btree (user_id);


--
-- Name: idx_users_email; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_email ON public.users USING btree (email) WHERE (email IS NOT NULL);


--
-- Name: idx_users_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_users_tenant ON public.users USING btree (tenant_id);


--
-- Name: idx_vehicle_live_position_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicle_live_position_tenant ON public.vehicle_live_position USING btree (tenant_id);


--
-- Name: idx_vehicle_status_changes_tenant_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicle_status_changes_tenant_time ON public.vehicle_status_changes USING btree (tenant_id, changed_at DESC);


--
-- Name: idx_vehicle_status_changes_vehicle_time; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicle_status_changes_vehicle_time ON public.vehicle_status_changes USING btree (tenant_id, vehicle_id, changed_at DESC);


--
-- Name: idx_vehicle_telemetry_tenant_rec; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicle_telemetry_tenant_rec ON ONLY public.vehicle_telemetry_points USING btree (tenant_id, recorded_at DESC);


--
-- Name: idx_vehicle_telemetry_tenant_vehicle_rec; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicle_telemetry_tenant_vehicle_rec ON ONLY public.vehicle_telemetry_points USING btree (tenant_id, vehicle_id, recorded_at DESC);


--
-- Name: idx_vehicles_tenant; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicles_tenant ON public.vehicles USING btree (tenant_id);


--
-- Name: idx_vehicles_tenant_status; Type: INDEX; Schema: public; Owner: -
--

CREATE INDEX idx_vehicles_tenant_status ON public.vehicles USING btree (tenant_id, status);


--
-- Name: uq_execution_events_boarding_once; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_execution_events_boarding_once ON public.execution_events USING btree (tenant_id, route_execution_id, passenger_id) WHERE (((event_type)::text = ANY ((ARRAY['passenger_boarded'::character varying, 'passenger_absent'::character varying])::text[])) AND (route_execution_id IS NOT NULL) AND (passenger_id IS NOT NULL));


--
-- Name: uq_fuel_efficiency_alerts_cost_event; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_fuel_efficiency_alerts_cost_event ON public.fuel_efficiency_alerts USING btree (cost_event_id);


--
-- Name: uq_operational_cost_events_tenant_client_event; Type: INDEX; Schema: public; Owner: -
--

CREATE UNIQUE INDEX uq_operational_cost_events_tenant_client_event ON public.operational_cost_events USING btree (tenant_id, client_event_id);


--
-- Name: vehicle_status_changes tr_vehicle_status_changes_append_only; Type: TRIGGER; Schema: public; Owner: -
--

CREATE TRIGGER tr_vehicle_status_changes_append_only BEFORE DELETE OR UPDATE ON public.vehicle_status_changes FOR EACH ROW EXECUTE FUNCTION public.forbid_vehicle_status_changes_mutation();


--
-- Name: audit_logs audit_logs_actor_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_actor_user_id_fkey FOREIGN KEY (actor_user_id) REFERENCES public.users(id);


--
-- Name: audit_logs audit_logs_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.audit_logs
    ADD CONSTRAINT audit_logs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: clients clients_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.clients
    ADD CONSTRAINT clients_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: driver_credentials driver_credentials_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_credentials
    ADD CONSTRAINT driver_credentials_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: driver_credentials driver_credentials_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_credentials
    ADD CONSTRAINT driver_credentials_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: driver_device_tokens driver_device_tokens_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_device_tokens
    ADD CONSTRAINT driver_device_tokens_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: driver_device_tokens driver_device_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_device_tokens
    ADD CONSTRAINT driver_device_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: driver_journeys driver_journeys_driver_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_journeys
    ADD CONSTRAINT driver_journeys_driver_id_fkey FOREIGN KEY (driver_id) REFERENCES public.drivers(id);


--
-- Name: driver_journeys driver_journeys_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.driver_journeys
    ADD CONSTRAINT driver_journeys_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: drivers drivers_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drivers
    ADD CONSTRAINT drivers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: drivers drivers_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.drivers
    ADD CONSTRAINT drivers_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: execution_events execution_events_journey_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_journey_id_fkey FOREIGN KEY (journey_id) REFERENCES public.driver_journeys(id);


--
-- Name: execution_events execution_events_passenger_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_passenger_id_fkey FOREIGN KEY (passenger_id) REFERENCES public.passengers(id);


--
-- Name: execution_events execution_events_pickup_point_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_pickup_point_id_fkey FOREIGN KEY (pickup_point_id) REFERENCES public.pickup_points(id);


--
-- Name: execution_events execution_events_route_execution_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_route_execution_id_fkey FOREIGN KEY (route_execution_id) REFERENCES public.route_executions(id);


--
-- Name: execution_events execution_events_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.execution_events
    ADD CONSTRAINT execution_events_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: fuel_efficiency_alerts fuel_efficiency_alerts_cost_event_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fuel_efficiency_alerts
    ADD CONSTRAINT fuel_efficiency_alerts_cost_event_id_fkey FOREIGN KEY (cost_event_id) REFERENCES public.operational_cost_events(id);


--
-- Name: fuel_efficiency_alerts fuel_efficiency_alerts_reviewed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fuel_efficiency_alerts
    ADD CONSTRAINT fuel_efficiency_alerts_reviewed_by_fkey FOREIGN KEY (reviewed_by) REFERENCES public.users(id);


--
-- Name: fuel_efficiency_alerts fuel_efficiency_alerts_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fuel_efficiency_alerts
    ADD CONSTRAINT fuel_efficiency_alerts_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: fuel_efficiency_alerts fuel_efficiency_alerts_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.fuel_efficiency_alerts
    ADD CONSTRAINT fuel_efficiency_alerts_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: journey_vehicle_gps_metrics journey_vehicle_gps_metrics_journey_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.journey_vehicle_gps_metrics
    ADD CONSTRAINT journey_vehicle_gps_metrics_journey_id_fkey FOREIGN KEY (journey_id) REFERENCES public.driver_journeys(id) ON DELETE RESTRICT;


--
-- Name: journey_vehicle_gps_metrics journey_vehicle_gps_metrics_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.journey_vehicle_gps_metrics
    ADD CONSTRAINT journey_vehicle_gps_metrics_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: journey_vehicle_gps_metrics journey_vehicle_gps_metrics_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.journey_vehicle_gps_metrics
    ADD CONSTRAINT journey_vehicle_gps_metrics_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: occurrence_evidences occurrence_evidences_occurrence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_evidences
    ADD CONSTRAINT occurrence_evidences_occurrence_id_fkey FOREIGN KEY (occurrence_id) REFERENCES public.occurrences(id) ON DELETE CASCADE;


--
-- Name: occurrence_evidences occurrence_evidences_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_evidences
    ADD CONSTRAINT occurrence_evidences_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: occurrence_evidences occurrence_evidences_uploaded_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_evidences
    ADD CONSTRAINT occurrence_evidences_uploaded_by_fkey FOREIGN KEY (uploaded_by) REFERENCES public.users(id);


--
-- Name: occurrence_status_changes occurrence_status_changes_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_status_changes
    ADD CONSTRAINT occurrence_status_changes_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.users(id);


--
-- Name: occurrence_status_changes occurrence_status_changes_occurrence_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_status_changes
    ADD CONSTRAINT occurrence_status_changes_occurrence_id_fkey FOREIGN KEY (occurrence_id) REFERENCES public.occurrences(id) ON DELETE CASCADE;


--
-- Name: occurrence_status_changes occurrence_status_changes_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrence_status_changes
    ADD CONSTRAINT occurrence_status_changes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: occurrences occurrences_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: occurrences occurrences_driver_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_driver_id_fkey FOREIGN KEY (driver_id) REFERENCES public.drivers(id);


--
-- Name: occurrences occurrences_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: occurrences occurrences_updated_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_updated_by_fkey FOREIGN KEY (updated_by) REFERENCES public.users(id);


--
-- Name: occurrences occurrences_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.occurrences
    ADD CONSTRAINT occurrences_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: office_user_credentials office_user_credentials_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.office_user_credentials
    ADD CONSTRAINT office_user_credentials_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: operational_cost_events operational_cost_events_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.operational_cost_events
    ADD CONSTRAINT operational_cost_events_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: operational_cost_events operational_cost_events_refers_to_event_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.operational_cost_events
    ADD CONSTRAINT operational_cost_events_refers_to_event_id_fkey FOREIGN KEY (refers_to_event_id) REFERENCES public.operational_cost_events(id);


--
-- Name: operational_cost_events operational_cost_events_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.operational_cost_events
    ADD CONSTRAINT operational_cost_events_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: operational_cost_events operational_cost_events_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.operational_cost_events
    ADD CONSTRAINT operational_cost_events_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: passenger_activations passenger_activations_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_activations
    ADD CONSTRAINT passenger_activations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: passenger_activations passenger_activations_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_activations
    ADD CONSTRAINT passenger_activations_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: passenger_device_tokens passenger_device_tokens_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_device_tokens
    ADD CONSTRAINT passenger_device_tokens_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: passenger_device_tokens passenger_device_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passenger_device_tokens
    ADD CONSTRAINT passenger_device_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id) ON DELETE CASCADE;


--
-- Name: passengers passengers_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id);


--
-- Name: passengers passengers_pickup_point_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_pickup_point_id_fkey FOREIGN KEY (pickup_point_id) REFERENCES public.pickup_points(id);


--
-- Name: passengers passengers_route_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_route_id_fkey FOREIGN KEY (route_id) REFERENCES public.routes(id);


--
-- Name: passengers passengers_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: passengers passengers_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.passengers
    ADD CONSTRAINT passengers_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: pickup_points pickup_points_route_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pickup_points
    ADD CONSTRAINT pickup_points_route_id_fkey FOREIGN KEY (route_id) REFERENCES public.routes(id);


--
-- Name: pickup_points pickup_points_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.pickup_points
    ADD CONSTRAINT pickup_points_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: recommendation_insights recommendation_insights_dismissed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_insights
    ADD CONSTRAINT recommendation_insights_dismissed_by_fkey FOREIGN KEY (dismissed_by) REFERENCES public.users(id);


--
-- Name: recommendation_insights recommendation_insights_snoozed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_insights
    ADD CONSTRAINT recommendation_insights_snoozed_by_fkey FOREIGN KEY (snoozed_by) REFERENCES public.users(id);


--
-- Name: recommendation_insights recommendation_insights_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_insights
    ADD CONSTRAINT recommendation_insights_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: recommendation_snoozes recommendation_snoozes_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_snoozes
    ADD CONSTRAINT recommendation_snoozes_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: recommendation_snoozes recommendation_snoozes_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.recommendation_snoozes
    ADD CONSTRAINT recommendation_snoozes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: refresh_tokens refresh_tokens_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.refresh_tokens
    ADD CONSTRAINT refresh_tokens_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: role_permissions role_permissions_permission_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_permission_id_fkey FOREIGN KEY (permission_id) REFERENCES public.permissions(id);


--
-- Name: role_permissions role_permissions_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.role_permissions
    ADD CONSTRAINT role_permissions_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id);


--
-- Name: route_execution_gps_metrics route_execution_gps_metrics_route_execution_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_execution_gps_metrics
    ADD CONSTRAINT route_execution_gps_metrics_route_execution_id_fkey FOREIGN KEY (route_execution_id) REFERENCES public.route_executions(id) ON DELETE RESTRICT;


--
-- Name: route_execution_gps_metrics route_execution_gps_metrics_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_execution_gps_metrics
    ADD CONSTRAINT route_execution_gps_metrics_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_executions route_executions_contingencia_ref_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_contingencia_ref_fkey FOREIGN KEY (contingencia_ref) REFERENCES public.route_executions(id);


--
-- Name: route_executions route_executions_effective_driver_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_effective_driver_id_fkey FOREIGN KEY (effective_driver_id) REFERENCES public.drivers(id);


--
-- Name: route_executions route_executions_effective_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_effective_vehicle_id_fkey FOREIGN KEY (effective_vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: route_executions route_executions_journey_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_journey_id_fkey FOREIGN KEY (journey_id) REFERENCES public.driver_journeys(id);


--
-- Name: route_executions route_executions_route_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_route_id_fkey FOREIGN KEY (route_id) REFERENCES public.routes(id);


--
-- Name: route_executions route_executions_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_executions
    ADD CONSTRAINT route_executions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_generation_execution_routes route_generation_execution_routes_execution_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_execution_routes
    ADD CONSTRAINT route_generation_execution_routes_execution_id_fkey FOREIGN KEY (execution_id) REFERENCES public.route_generation_executions(id) ON DELETE CASCADE;


--
-- Name: route_generation_execution_routes route_generation_execution_routes_route_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_execution_routes
    ADD CONSTRAINT route_generation_execution_routes_route_id_fkey FOREIGN KEY (route_id) REFERENCES public.routes(id) ON DELETE CASCADE;


--
-- Name: route_generation_executions route_generation_executions_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_executions
    ADD CONSTRAINT route_generation_executions_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id);


--
-- Name: route_generation_executions route_generation_executions_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_executions
    ADD CONSTRAINT route_generation_executions_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: route_generation_executions route_generation_executions_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_generation_executions
    ADD CONSTRAINT route_generation_executions_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_internal_code_counters route_internal_code_counters_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_internal_code_counters
    ADD CONSTRAINT route_internal_code_counters_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id);


--
-- Name: route_internal_code_counters route_internal_code_counters_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_internal_code_counters
    ADD CONSTRAINT route_internal_code_counters_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_simulation_input_snapshots route_simulation_input_snapshots_simulation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_input_snapshots
    ADD CONSTRAINT route_simulation_input_snapshots_simulation_id_fkey FOREIGN KEY (simulation_id) REFERENCES public.route_simulations(id) ON DELETE CASCADE;


--
-- Name: route_simulation_input_snapshots route_simulation_input_snapshots_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_input_snapshots
    ADD CONSTRAINT route_simulation_input_snapshots_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_simulation_results route_simulation_results_simulation_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_results
    ADD CONSTRAINT route_simulation_results_simulation_id_fkey FOREIGN KEY (simulation_id) REFERENCES public.route_simulations(id) ON DELETE CASCADE;


--
-- Name: route_simulation_results route_simulation_results_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulation_results
    ADD CONSTRAINT route_simulation_results_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: route_simulations route_simulations_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulations
    ADD CONSTRAINT route_simulations_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id);


--
-- Name: route_simulations route_simulations_created_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulations
    ADD CONSTRAINT route_simulations_created_by_fkey FOREIGN KEY (created_by) REFERENCES public.users(id);


--
-- Name: route_simulations route_simulations_implemented_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulations
    ADD CONSTRAINT route_simulations_implemented_by_fkey FOREIGN KEY (implemented_by) REFERENCES public.users(id);


--
-- Name: route_simulations route_simulations_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.route_simulations
    ADD CONSTRAINT route_simulations_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: routes routes_client_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_client_id_fkey FOREIGN KEY (client_id) REFERENCES public.clients(id);


--
-- Name: routes routes_driver_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_driver_id_fkey FOREIGN KEY (driver_id) REFERENCES public.drivers(id);


--
-- Name: routes routes_duration_override_approved_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_duration_override_approved_by_fkey FOREIGN KEY (duration_override_approved_by) REFERENCES public.users(id);


--
-- Name: routes routes_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: routes routes_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.routes
    ADD CONSTRAINT routes_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id);


--
-- Name: tenant_configs tenant_configs_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenant_configs
    ADD CONSTRAINT tenant_configs_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: tenants tenants_ibge_municipio_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.tenants
    ADD CONSTRAINT tenants_ibge_municipio_id_fkey FOREIGN KEY (ibge_municipio_id) REFERENCES public.ibge_municipios(codigo_ibge);


--
-- Name: user_roles user_roles_role_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_role_id_fkey FOREIGN KEY (role_id) REFERENCES public.roles(id);


--
-- Name: user_roles user_roles_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: user_roles user_roles_user_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.user_roles
    ADD CONSTRAINT user_roles_user_id_fkey FOREIGN KEY (user_id) REFERENCES public.users(id);


--
-- Name: users users_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.users
    ADD CONSTRAINT users_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: vehicle_status_changes vehicle_status_changes_changed_by_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_status_changes
    ADD CONSTRAINT vehicle_status_changes_changed_by_fkey FOREIGN KEY (changed_by) REFERENCES public.users(id);


--
-- Name: vehicle_status_changes vehicle_status_changes_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_status_changes
    ADD CONSTRAINT vehicle_status_changes_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- Name: vehicle_status_changes vehicle_status_changes_vehicle_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicle_status_changes
    ADD CONSTRAINT vehicle_status_changes_vehicle_id_fkey FOREIGN KEY (vehicle_id) REFERENCES public.vehicles(id) ON DELETE CASCADE;


--
-- Name: vehicles vehicles_tenant_id_fkey; Type: FK CONSTRAINT; Schema: public; Owner: -
--

ALTER TABLE ONLY public.vehicles
    ADD CONSTRAINT vehicles_tenant_id_fkey FOREIGN KEY (tenant_id) REFERENCES public.tenants(id);


--
-- PostgreSQL database dump complete
--


DO $$
DECLARE
    start_curr date := date_trunc('month', now())::date;
    start_next date := (date_trunc('month', now()) + interval '1 month')::date;
    start_after date := (date_trunc('month', now()) + interval '2 months')::date;
    part_curr text := 'vehicle_telemetry_points_' || to_char(start_curr, 'YYYY_MM');
    part_next text := 'vehicle_telemetry_points_' || to_char(start_next, 'YYYY_MM');
BEGIN
    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS public.%I PARTITION OF public.vehicle_telemetry_points FOR VALUES FROM (%L) TO (%L)',
        part_curr, start_curr, start_next
    );
    EXECUTE format(
        'CREATE TABLE IF NOT EXISTS public.%I PARTITION OF public.vehicle_telemetry_points FOR VALUES FROM (%L) TO (%L)',
        part_next, start_next, start_after
    );
END $$;

-- Seed RBAC + IBGE
--
-- PostgreSQL database dump
--

-- Dumped from database version 16.4 (Debian 16.4-1.pgdg110+2)
-- Dumped by pg_dump version 16.4 (Debian 16.4-1.pgdg110+2)

SET statement_timeout = 0;
SET lock_timeout = 0;
SET idle_in_transaction_session_timeout = 0;
SET client_encoding = 'UTF8';
SET standard_conforming_strings = on;
SELECT pg_catalog.set_config('search_path', 'public', false);
SET check_function_bodies = false;
SET xmloption = content;
SET client_min_messages = warning;
SET row_security = off;

--
-- Data for Name: ibge_municipios; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100015, 'RO', 'Alta Floresta D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100023, 'RO', 'Ariquemes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100031, 'RO', 'Cabixi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100049, 'RO', 'Cacoal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100056, 'RO', 'Cerejeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100064, 'RO', 'Colorado do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100072, 'RO', 'Corumbiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100080, 'RO', 'Costa Marques');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100098, 'RO', 'Espigão D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100106, 'RO', 'Guajará-Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100114, 'RO', 'Jaru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100122, 'RO', 'Ji-Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100130, 'RO', 'Machadinho D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100148, 'RO', 'Nova Brasilândia D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100155, 'RO', 'Ouro Preto do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100189, 'RO', 'Pimenta Bueno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100205, 'RO', 'Porto Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100254, 'RO', 'Presidente Médici');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100262, 'RO', 'Rio Crespo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100288, 'RO', 'Rolim de Moura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100296, 'RO', 'Santa Luzia D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100304, 'RO', 'Vilhena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100320, 'RO', 'São Miguel do Guaporé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100338, 'RO', 'Nova Mamoré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100346, 'RO', 'Alvorada D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100379, 'RO', 'Alto Alegre dos Parecis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100403, 'RO', 'Alto Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100452, 'RO', 'Buritis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100502, 'RO', 'Novo Horizonte do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100601, 'RO', 'Cacaulândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100700, 'RO', 'Campo Novo de Rondônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100809, 'RO', 'Candeias do Jamari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100908, 'RO', 'Castanheiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100924, 'RO', 'Chupinguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1100940, 'RO', 'Cujubim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101005, 'RO', 'Governador Jorge Teixeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101104, 'RO', 'Itapuã do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101203, 'RO', 'Ministro Andreazza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101302, 'RO', 'Mirante da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101401, 'RO', 'Monte Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101435, 'RO', 'Nova União');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101450, 'RO', 'Parecis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101468, 'RO', 'Pimenteiras do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101476, 'RO', 'Primavera de Rondônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101484, 'RO', 'São Felipe D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101492, 'RO', 'São Francisco do Guaporé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101500, 'RO', 'Seringueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101559, 'RO', 'Teixeirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101609, 'RO', 'Theobroma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101708, 'RO', 'Urupá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101757, 'RO', 'Vale do Anari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1101807, 'RO', 'Vale do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200013, 'AC', 'Acrelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200054, 'AC', 'Assis Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200104, 'AC', 'Brasiléia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200138, 'AC', 'Bujari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200179, 'AC', 'Capixaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200203, 'AC', 'Cruzeiro do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200252, 'AC', 'Epitaciolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200302, 'AC', 'Feijó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200328, 'AC', 'Jordão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200336, 'AC', 'Mâncio Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200344, 'AC', 'Manoel Urbano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200351, 'AC', 'Marechal Thaumaturgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200385, 'AC', 'Plácido de Castro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200393, 'AC', 'Porto Walter');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200401, 'AC', 'Rio Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200427, 'AC', 'Rodrigues Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200435, 'AC', 'Santa Rosa do Purus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200450, 'AC', 'Senador Guiomard');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200500, 'AC', 'Sena Madureira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200609, 'AC', 'Tarauacá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200708, 'AC', 'Xapuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1200807, 'AC', 'Porto Acre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300029, 'AM', 'Alvarães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300060, 'AM', 'Amaturá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300086, 'AM', 'Anamã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300102, 'AM', 'Anori');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300144, 'AM', 'Apuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300201, 'AM', 'Atalaia do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300300, 'AM', 'Autazes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300409, 'AM', 'Barcelos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300508, 'AM', 'Barreirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300607, 'AM', 'Benjamin Constant');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300631, 'AM', 'Beruri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300680, 'AM', 'Boa Vista do Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300706, 'AM', 'Boca do Acre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300805, 'AM', 'Borba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300839, 'AM', 'Caapiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1300904, 'AM', 'Canutama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301001, 'AM', 'Carauari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301100, 'AM', 'Careiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301159, 'AM', 'Careiro da Várzea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301209, 'AM', 'Coari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301308, 'AM', 'Codajás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301407, 'AM', 'Eirunepé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301506, 'AM', 'Envira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301605, 'AM', 'Fonte Boa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301654, 'AM', 'Guajará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301704, 'AM', 'Humaitá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301803, 'AM', 'Ipixuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301852, 'AM', 'Iranduba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301902, 'AM', 'Itacoatiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1301951, 'AM', 'Itamarati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302009, 'AM', 'Itapiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302108, 'AM', 'Japurá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302207, 'AM', 'Juruá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302306, 'AM', 'Jutaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302405, 'AM', 'Lábrea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302504, 'AM', 'Manacapuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302553, 'AM', 'Manaquiri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302603, 'AM', 'Manaus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302702, 'AM', 'Manicoré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302801, 'AM', 'Maraã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1302900, 'AM', 'Maués');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303007, 'AM', 'Nhamundá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303106, 'AM', 'Nova Olinda do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303205, 'AM', 'Novo Airão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303304, 'AM', 'Novo Aripuanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303403, 'AM', 'Parintins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303502, 'AM', 'Pauini');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303536, 'AM', 'Presidente Figueiredo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303569, 'AM', 'Rio Preto da Eva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303601, 'AM', 'Santa Isabel do Rio Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303700, 'AM', 'Santo Antônio do Içá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303809, 'AM', 'São Gabriel da Cachoeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303908, 'AM', 'São Paulo de Olivença');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1303957, 'AM', 'São Sebastião do Uatumã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304005, 'AM', 'Silves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304062, 'AM', 'Tabatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304104, 'AM', 'Tapauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304203, 'AM', 'Tefé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304237, 'AM', 'Tonantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304260, 'AM', 'Uarini');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304302, 'AM', 'Urucará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1304401, 'AM', 'Urucurituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400027, 'RR', 'Amajari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400050, 'RR', 'Alto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400100, 'RR', 'Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400159, 'RR', 'Bonfim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400175, 'RR', 'Cantá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400209, 'RR', 'Caracaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400233, 'RR', 'Caroebe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400282, 'RR', 'Iracema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400308, 'RR', 'Mucajaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400407, 'RR', 'Normandia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400456, 'RR', 'Pacaraima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400472, 'RR', 'Rorainópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400506, 'RR', 'São João da Baliza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400605, 'RR', 'São Luiz do Anauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1400704, 'RR', 'Uiramutã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500107, 'PA', 'Abaetetuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500131, 'PA', 'Abel Figueiredo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500206, 'PA', 'Acará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500305, 'PA', 'Afuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500347, 'PA', 'Água Azul do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500404, 'PA', 'Alenquer');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500503, 'PA', 'Almeirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500602, 'PA', 'Altamira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500701, 'PA', 'Anajás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500800, 'PA', 'Ananindeua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500859, 'PA', 'Anapu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500909, 'PA', 'Augusto Corrêa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1500958, 'PA', 'Aurora do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501006, 'PA', 'Aveiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501105, 'PA', 'Bagre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501204, 'PA', 'Baião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501253, 'PA', 'Bannach');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501303, 'PA', 'Barcarena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501402, 'PA', 'Belém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501451, 'PA', 'Belterra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501501, 'PA', 'Benevides');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501576, 'PA', 'Bom Jesus do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501600, 'PA', 'Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501709, 'PA', 'Bragança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501725, 'PA', 'Brasil Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501758, 'PA', 'Brejo Grande do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501782, 'PA', 'Breu Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501808, 'PA', 'Breves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501907, 'PA', 'Bujaru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1501956, 'PA', 'Cachoeira do Piriá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502004, 'PA', 'Cachoeira do Arari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502103, 'PA', 'Cametá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502152, 'PA', 'Canaã dos Carajás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502202, 'PA', 'Capanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502301, 'PA', 'Capitão Poço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502400, 'PA', 'Castanhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502509, 'PA', 'Chaves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502608, 'PA', 'Colares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502707, 'PA', 'Conceição do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502756, 'PA', 'Concórdia do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502764, 'PA', 'Cumaru do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502772, 'PA', 'Curionópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502806, 'PA', 'Curralinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502855, 'PA', 'Curuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502905, 'PA', 'Curuçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502939, 'PA', 'Dom Eliseu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1502954, 'PA', 'Eldorado do Carajás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503002, 'PA', 'Faro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503044, 'PA', 'Floresta do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503077, 'PA', 'Garrafão do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503093, 'PA', 'Goianésia do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503101, 'PA', 'Gurupá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503200, 'PA', 'Igarapé-Açu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503309, 'PA', 'Igarapé-Miri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503408, 'PA', 'Inhangapi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503457, 'PA', 'Ipixuna do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503507, 'PA', 'Irituia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503606, 'PA', 'Itaituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503705, 'PA', 'Itupiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503754, 'PA', 'Jacareacanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503804, 'PA', 'Jacundá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1503903, 'PA', 'Juruti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504000, 'PA', 'Limoeiro do Ajuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504059, 'PA', 'Mãe do Rio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504109, 'PA', 'Magalhães Barata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504208, 'PA', 'Marabá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504307, 'PA', 'Maracanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504406, 'PA', 'Marapanim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504422, 'PA', 'Marituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504455, 'PA', 'Medicilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504505, 'PA', 'Melgaço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504604, 'PA', 'Mocajuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504703, 'PA', 'Moju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504752, 'PA', 'Mojuí dos Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504802, 'PA', 'Monte Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504901, 'PA', 'Muaná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504950, 'PA', 'Nova Esperança do Piriá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1504976, 'PA', 'Nova Ipixuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505007, 'PA', 'Nova Timboteua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505031, 'PA', 'Novo Progresso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505064, 'PA', 'Novo Repartimento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505106, 'PA', 'Óbidos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505205, 'PA', 'Oeiras do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505304, 'PA', 'Oriximiná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505403, 'PA', 'Ourém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505437, 'PA', 'Ourilândia do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505486, 'PA', 'Pacajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505494, 'PA', 'Palestina do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505502, 'PA', 'Paragominas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505536, 'PA', 'Parauapebas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505551, 'PA', 'Pau D''Arco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505601, 'PA', 'Peixe-Boi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505635, 'PA', 'Piçarra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505650, 'PA', 'Placas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505700, 'PA', 'Ponta de Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505809, 'PA', 'Portel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1505908, 'PA', 'Porto de Moz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506005, 'PA', 'Prainha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506104, 'PA', 'Primavera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506112, 'PA', 'Quatipuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506138, 'PA', 'Redenção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506161, 'PA', 'Rio Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506187, 'PA', 'Rondon do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506195, 'PA', 'Rurópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506203, 'PA', 'Salinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506302, 'PA', 'Salvaterra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506351, 'PA', 'Santa Bárbara do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506401, 'PA', 'Santa Cruz do Arari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506500, 'PA', 'Santa Izabel do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506559, 'PA', 'Santa Luzia do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506583, 'PA', 'Santa Maria das Barreiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506609, 'PA', 'Santa Maria do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506708, 'PA', 'Santana do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506807, 'PA', 'Santarém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1506906, 'PA', 'Santarém Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507003, 'PA', 'Santo Antônio do Tauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507102, 'PA', 'São Caetano de Odivelas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507151, 'PA', 'São Domingos do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507201, 'PA', 'São Domingos do Capim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507300, 'PA', 'São Félix do Xingu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507409, 'PA', 'São Francisco do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507458, 'PA', 'São Geraldo do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507466, 'PA', 'São João da Ponta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507474, 'PA', 'São João de Pirabas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507508, 'PA', 'São João do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507607, 'PA', 'São Miguel do Guamá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507706, 'PA', 'São Sebastião da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507755, 'PA', 'Sapucaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507805, 'PA', 'Senador José Porfírio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507904, 'PA', 'Soure');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507953, 'PA', 'Tailândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507961, 'PA', 'Terra Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1507979, 'PA', 'Terra Santa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508001, 'PA', 'Tomé-Açu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508035, 'PA', 'Tracuateua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508050, 'PA', 'Trairão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508084, 'PA', 'Tucumã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508100, 'PA', 'Tucuruí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508126, 'PA', 'Ulianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508159, 'PA', 'Uruará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508209, 'PA', 'Vigia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508308, 'PA', 'Viseu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508357, 'PA', 'Vitória do Xingu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1508407, 'PA', 'Xinguara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600055, 'AP', 'Serra do Navio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600105, 'AP', 'Amapá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600154, 'AP', 'Pedra Branca do Amapari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600204, 'AP', 'Calçoene');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600212, 'AP', 'Cutias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600238, 'AP', 'Ferreira Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600253, 'AP', 'Itaubal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600279, 'AP', 'Laranjal do Jari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600303, 'AP', 'Macapá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600402, 'AP', 'Mazagão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600501, 'AP', 'Oiapoque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600535, 'AP', 'Porto Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600550, 'AP', 'Pracuúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600600, 'AP', 'Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600709, 'AP', 'Tartarugalzinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1600808, 'AP', 'Vitória do Jari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1700251, 'TO', 'Abreulândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1700301, 'TO', 'Aguiarnópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1700350, 'TO', 'Aliança do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1700400, 'TO', 'Almas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1700707, 'TO', 'Alvorada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1701002, 'TO', 'Ananás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1701051, 'TO', 'Angico');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1701101, 'TO', 'Aparecida do Rio Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1701309, 'TO', 'Aragominas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1701903, 'TO', 'Araguacema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702000, 'TO', 'Araguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702109, 'TO', 'Araguaína');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702158, 'TO', 'Araguanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702208, 'TO', 'Araguatins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702307, 'TO', 'Arapoema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702406, 'TO', 'Arraias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702554, 'TO', 'Augustinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702703, 'TO', 'Aurora do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1702901, 'TO', 'Axixá do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703008, 'TO', 'Babaçulândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703057, 'TO', 'Bandeirantes do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703073, 'TO', 'Barra do Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703107, 'TO', 'Barrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703206, 'TO', 'Bernardo Sayão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703305, 'TO', 'Bom Jesus do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703602, 'TO', 'Brasilândia do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703701, 'TO', 'Brejinho de Nazaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703800, 'TO', 'Buriti do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703826, 'TO', 'Cachoeirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703842, 'TO', 'Campos Lindos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703867, 'TO', 'Cariri do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703883, 'TO', 'Carmolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703891, 'TO', 'Carrasco Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1703909, 'TO', 'Caseara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1704105, 'TO', 'Centenário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1704600, 'TO', 'Chapada de Areia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1705102, 'TO', 'Chapada da Natividade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1705508, 'TO', 'Colinas do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1705557, 'TO', 'Combinado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1705607, 'TO', 'Conceição do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1706001, 'TO', 'Couto Magalhães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1706100, 'TO', 'Cristalândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1706258, 'TO', 'Crixás do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1706506, 'TO', 'Darcinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707009, 'TO', 'Dianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707108, 'TO', 'Divinópolis do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707207, 'TO', 'Dois Irmãos do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707306, 'TO', 'Dueré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707405, 'TO', 'Esperantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707553, 'TO', 'Fátima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707652, 'TO', 'Figueirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1707702, 'TO', 'Filadélfia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1708205, 'TO', 'Formoso do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1708254, 'TO', 'Tabocão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1708304, 'TO', 'Goianorte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1709005, 'TO', 'Goiatins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1709302, 'TO', 'Guaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1709500, 'TO', 'Gurupi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1709807, 'TO', 'Ipueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1710508, 'TO', 'Itacajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1710706, 'TO', 'Itaguatins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1710904, 'TO', 'Itapiratins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1711100, 'TO', 'Itaporã do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1711506, 'TO', 'Jaú do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1711803, 'TO', 'Juarina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1711902, 'TO', 'Lagoa da Confusão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1711951, 'TO', 'Lagoa do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712009, 'TO', 'Lajeado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712157, 'TO', 'Lavandeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712405, 'TO', 'Lizarda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712454, 'TO', 'Luzinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712504, 'TO', 'Marianópolis do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712702, 'TO', 'Mateiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1712801, 'TO', 'Maurilândia do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713205, 'TO', 'Miracema do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713304, 'TO', 'Miranorte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713601, 'TO', 'Monte do Carmo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713700, 'TO', 'Monte Santo do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713809, 'TO', 'Palmeiras do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1713957, 'TO', 'Muricilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1714203, 'TO', 'Natividade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1714302, 'TO', 'Nazaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1714880, 'TO', 'Nova Olinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715002, 'TO', 'Nova Rosalândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715101, 'TO', 'Novo Acordo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715150, 'TO', 'Novo Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715259, 'TO', 'Novo Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715507, 'TO', 'Oliveira de Fátima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715705, 'TO', 'Palmeirante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1715754, 'TO', 'Palmeirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716109, 'TO', 'Paraíso do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716208, 'TO', 'Paranã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716307, 'TO', 'Pau D''Arco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716505, 'TO', 'Pedro Afonso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716604, 'TO', 'Peixe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716653, 'TO', 'Pequizeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1716703, 'TO', 'Colméia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1717008, 'TO', 'Pindorama do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1717206, 'TO', 'Piraquê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1717503, 'TO', 'Pium');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1717800, 'TO', 'Ponte Alta do Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1717909, 'TO', 'Ponte Alta do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718006, 'TO', 'Porto Alegre do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718204, 'TO', 'Porto Nacional');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718303, 'TO', 'Praia Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718402, 'TO', 'Presidente Kennedy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718451, 'TO', 'Pugmil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718501, 'TO', 'Recursolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718550, 'TO', 'Riachinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718659, 'TO', 'Rio da Conceição');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718709, 'TO', 'Rio dos Bois');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718758, 'TO', 'Rio Sono');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718808, 'TO', 'Sampaio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718840, 'TO', 'Sandolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718865, 'TO', 'Santa Fé do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718881, 'TO', 'Santa Maria do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718899, 'TO', 'Santa Rita do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1718907, 'TO', 'Santa Rosa do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1719004, 'TO', 'Santa Tereza do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720002, 'TO', 'Santa Terezinha do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720101, 'TO', 'São Bento do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720150, 'TO', 'São Félix do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720200, 'TO', 'São Miguel do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720259, 'TO', 'São Salvador do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720309, 'TO', 'São Sebastião do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720499, 'TO', 'São Valério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720655, 'TO', 'Silvanópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720804, 'TO', 'Sítio Novo do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720853, 'TO', 'Sucupira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720903, 'TO', 'Taguatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720937, 'TO', 'Taipas do Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1720978, 'TO', 'Talismã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1721000, 'TO', 'Palmas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1721109, 'TO', 'Tocantínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1721208, 'TO', 'Tocantinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1721257, 'TO', 'Tupirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1721307, 'TO', 'Tupiratins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1722081, 'TO', 'Wanderlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (1722107, 'TO', 'Xambioá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100055, 'MA', 'Açailândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100105, 'MA', 'Afonso Cunha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100154, 'MA', 'Água Doce do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100204, 'MA', 'Alcântara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100303, 'MA', 'Aldeias Altas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100402, 'MA', 'Altamira do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100436, 'MA', 'Alto Alegre do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100477, 'MA', 'Alto Alegre do Pindaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100501, 'MA', 'Alto Parnaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100550, 'MA', 'Amapá do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100600, 'MA', 'Amarante do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100709, 'MA', 'Anajatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100808, 'MA', 'Anapurus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100832, 'MA', 'Apicum-Açu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100873, 'MA', 'Araguanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100907, 'MA', 'Araioses');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2100956, 'MA', 'Arame');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101004, 'MA', 'Arari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101103, 'MA', 'Axixá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101202, 'MA', 'Bacabal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101251, 'MA', 'Bacabeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101301, 'MA', 'Bacuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101350, 'MA', 'Bacurituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101400, 'MA', 'Balsas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101509, 'MA', 'Barão de Grajaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101608, 'MA', 'Barra do Corda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101707, 'MA', 'Barreirinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101731, 'MA', 'Belágua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101772, 'MA', 'Bela Vista do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101806, 'MA', 'Benedito Leite');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101905, 'MA', 'Bequimão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101939, 'MA', 'Bernardo do Mearim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2101970, 'MA', 'Boa Vista do Gurupi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102002, 'MA', 'Bom Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102036, 'MA', 'Bom Jesus das Selvas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102077, 'MA', 'Bom Lugar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102101, 'MA', 'Brejo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102150, 'MA', 'Brejo de Areia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102200, 'MA', 'Buriti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102309, 'MA', 'Buriti Bravo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102325, 'MA', 'Buriticupu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102358, 'MA', 'Buritirana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102374, 'MA', 'Cachoeira Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102408, 'MA', 'Cajapió');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102507, 'MA', 'Cajari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102556, 'MA', 'Campestre do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102606, 'MA', 'Cândido Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102705, 'MA', 'Cantanhede');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102754, 'MA', 'Capinzal do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102804, 'MA', 'Carolina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2102903, 'MA', 'Carutapera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103000, 'MA', 'Caxias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103109, 'MA', 'Cedral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103125, 'MA', 'Central do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103158, 'MA', 'Centro do Guilherme');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103174, 'MA', 'Centro Novo do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103208, 'MA', 'Chapadinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103257, 'MA', 'Cidelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103307, 'MA', 'Codó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103406, 'MA', 'Coelho Neto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103505, 'MA', 'Colinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103554, 'MA', 'Conceição do Lago-Açu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103604, 'MA', 'Coroatá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103703, 'MA', 'Cururupu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103752, 'MA', 'Davinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103802, 'MA', 'Dom Pedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2103901, 'MA', 'Duque Bacelar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104008, 'MA', 'Esperantinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104057, 'MA', 'Estreito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104073, 'MA', 'Feira Nova do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104081, 'MA', 'Fernando Falcão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104099, 'MA', 'Formosa da Serra Negra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104107, 'MA', 'Fortaleza dos Nogueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104206, 'MA', 'Fortuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104305, 'MA', 'Godofredo Viana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104404, 'MA', 'Gonçalves Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104503, 'MA', 'Governador Archer');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104552, 'MA', 'Governador Edison Lobão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104602, 'MA', 'Governador Eugênio Barros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104628, 'MA', 'Governador Luiz Rocha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104651, 'MA', 'Governador Newton Bello');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104677, 'MA', 'Governador Nunes Freire');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104701, 'MA', 'Graça Aranha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104800, 'MA', 'Grajaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2104909, 'MA', 'Guimarães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105005, 'MA', 'Humberto de Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105104, 'MA', 'Icatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105153, 'MA', 'Igarapé do Meio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105203, 'MA', 'Igarapé Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105302, 'MA', 'Imperatriz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105351, 'MA', 'Itaipava do Grajaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105401, 'MA', 'Itapecuru Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105427, 'MA', 'Itinga do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105450, 'MA', 'Jatobá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105476, 'MA', 'Jenipapo dos Vieiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105500, 'MA', 'João Lisboa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105609, 'MA', 'Joselândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105658, 'MA', 'Junco do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105708, 'MA', 'Lago da Pedra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105807, 'MA', 'Lago do Junco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105906, 'MA', 'Lago Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105922, 'MA', 'Lagoa do Mato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105948, 'MA', 'Lago dos Rodrigues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105963, 'MA', 'Lagoa Grande do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2105989, 'MA', 'Lajeado Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106003, 'MA', 'Lima Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106102, 'MA', 'Loreto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106201, 'MA', 'Luís Domingues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106300, 'MA', 'Magalhães de Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106326, 'MA', 'Maracaçumé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106359, 'MA', 'Marajá do Sena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106375, 'MA', 'Maranhãozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106409, 'MA', 'Mata Roma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106508, 'MA', 'Matinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106607, 'MA', 'Matões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106631, 'MA', 'Matões do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106672, 'MA', 'Milagres do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106706, 'MA', 'Mirador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106755, 'MA', 'Miranda do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106805, 'MA', 'Mirinzal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2106904, 'MA', 'Monção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107001, 'MA', 'Montes Altos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107100, 'MA', 'Morros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107209, 'MA', 'Nina Rodrigues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107258, 'MA', 'Nova Colinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107308, 'MA', 'Nova Iorque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107357, 'MA', 'Nova Olinda do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107407, 'MA', 'Olho d''Água das Cunhãs');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107456, 'MA', 'Olinda Nova do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107506, 'MA', 'Paço do Lumiar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107605, 'MA', 'Palmeirândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107704, 'MA', 'Paraibano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107803, 'MA', 'Parnarama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2107902, 'MA', 'Passagem Franca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108009, 'MA', 'Pastos Bons');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108058, 'MA', 'Paulino Neves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108108, 'MA', 'Paulo Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108207, 'MA', 'Pedreiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108256, 'MA', 'Pedro do Rosário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108306, 'MA', 'Penalva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108405, 'MA', 'Peri Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108454, 'MA', 'Peritoró');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108504, 'MA', 'Pindaré-Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108603, 'MA', 'Pinheiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108702, 'MA', 'Pio XII');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108801, 'MA', 'Pirapemas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2108900, 'MA', 'Poção de Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109007, 'MA', 'Porto Franco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109056, 'MA', 'Porto Rico do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109106, 'MA', 'Presidente Dutra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109205, 'MA', 'Presidente Juscelino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109239, 'MA', 'Presidente Médici');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109270, 'MA', 'Presidente Sarney');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109304, 'MA', 'Presidente Vargas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109403, 'MA', 'Primeira Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109452, 'MA', 'Raposa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109502, 'MA', 'Riachão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109551, 'MA', 'Ribamar Fiquene');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109601, 'MA', 'Rosário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109700, 'MA', 'Sambaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109759, 'MA', 'Santa Filomena do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109809, 'MA', 'Santa Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2109908, 'MA', 'Santa Inês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110005, 'MA', 'Santa Luzia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110039, 'MA', 'Santa Luzia do Paruá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110104, 'MA', 'Santa Quitéria do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110203, 'MA', 'Santa Rita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110237, 'MA', 'Santana do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110278, 'MA', 'Santo Amaro do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110302, 'MA', 'Santo Antônio dos Lopes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110401, 'MA', 'São Benedito do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110500, 'MA', 'São Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110609, 'MA', 'São Bernardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110658, 'MA', 'São Domingos do Azeitão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110708, 'MA', 'São Domingos do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110807, 'MA', 'São Félix de Balsas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110856, 'MA', 'São Francisco do Brejão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2110906, 'MA', 'São Francisco do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111003, 'MA', 'São João Batista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111029, 'MA', 'São João do Carú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111052, 'MA', 'São João do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111078, 'MA', 'São João do Soter');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111102, 'MA', 'São João dos Patos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111201, 'MA', 'São José de Ribamar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111250, 'MA', 'São José dos Basílios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111300, 'MA', 'São Luís');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111409, 'MA', 'São Luís Gonzaga do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111508, 'MA', 'São Mateus do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111532, 'MA', 'São Pedro da Água Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111573, 'MA', 'São Pedro dos Crentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111607, 'MA', 'São Raimundo das Mangabeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111631, 'MA', 'São Raimundo do Doca Bezerra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111672, 'MA', 'São Roberto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111706, 'MA', 'São Vicente Ferrer');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111722, 'MA', 'Satubinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111748, 'MA', 'Senador Alexandre Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111763, 'MA', 'Senador La Rocque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111789, 'MA', 'Serrano do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111805, 'MA', 'Sítio Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111904, 'MA', 'Sucupira do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2111953, 'MA', 'Sucupira do Riachão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112001, 'MA', 'Tasso Fragoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112100, 'MA', 'Timbiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112209, 'MA', 'Timon');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112233, 'MA', 'Trizidela do Vale');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112274, 'MA', 'Tufilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112308, 'MA', 'Tuntum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112407, 'MA', 'Turiaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112456, 'MA', 'Turilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112506, 'MA', 'Tutóia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112605, 'MA', 'Urbano Santos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112704, 'MA', 'Vargem Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112803, 'MA', 'Viana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112852, 'MA', 'Vila Nova dos Martírios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2112902, 'MA', 'Vitória do Mearim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2113009, 'MA', 'Vitorino Freire');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2114007, 'MA', 'Zé Doca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200053, 'PI', 'Acauã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200103, 'PI', 'Agricolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200202, 'PI', 'Água Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200251, 'PI', 'Alagoinha do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200277, 'PI', 'Alegrete do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200301, 'PI', 'Alto Longá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200400, 'PI', 'Altos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200459, 'PI', 'Alvorada do Gurguéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200509, 'PI', 'Amarante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200608, 'PI', 'Angical do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200707, 'PI', 'Anísio de Abreu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200806, 'PI', 'Antônio Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200905, 'PI', 'Aroazes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2200954, 'PI', 'Aroeiras do Itaim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201002, 'PI', 'Arraial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201051, 'PI', 'Assunção do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201101, 'PI', 'Avelino Lopes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201150, 'PI', 'Baixa Grande do Ribeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201176, 'PI', 'Barra D''Alcântara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201200, 'PI', 'Barras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201309, 'PI', 'Barreiras do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201408, 'PI', 'Barro Duro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201507, 'PI', 'Batalha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201556, 'PI', 'Bela Vista do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201572, 'PI', 'Belém do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201606, 'PI', 'Beneditinos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201705, 'PI', 'Bertolínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201739, 'PI', 'Betânia do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201770, 'PI', 'Boa Hora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201804, 'PI', 'Bocaina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201903, 'PI', 'Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201919, 'PI', 'Bom Princípio do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201929, 'PI', 'Bonfim do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201945, 'PI', 'Boqueirão do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201960, 'PI', 'Brasileira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2201988, 'PI', 'Brejo do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202000, 'PI', 'Buriti dos Lopes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202026, 'PI', 'Buriti dos Montes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202059, 'PI', 'Cabeceiras do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202075, 'PI', 'Cajazeiras do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202083, 'PI', 'Cajueiro da Praia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202091, 'PI', 'Caldeirão Grande do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202109, 'PI', 'Campinas do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202117, 'PI', 'Campo Alegre do Fidalgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202133, 'PI', 'Campo Grande do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202174, 'PI', 'Campo Largo do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202208, 'PI', 'Campo Maior');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202251, 'PI', 'Canavieira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202307, 'PI', 'Canto do Buriti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202406, 'PI', 'Capitão de Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202455, 'PI', 'Capitão Gervásio Oliveira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202505, 'PI', 'Caracol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202539, 'PI', 'Caraúbas do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202554, 'PI', 'Caridade do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202604, 'PI', 'Castelo do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202653, 'PI', 'Caxingó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202703, 'PI', 'Cocal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202711, 'PI', 'Cocal de Telha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202729, 'PI', 'Cocal dos Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202737, 'PI', 'Coivaras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202752, 'PI', 'Colônia do Gurguéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202778, 'PI', 'Colônia do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202802, 'PI', 'Conceição do Canindé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202851, 'PI', 'Coronel José Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2202901, 'PI', 'Corrente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203008, 'PI', 'Cristalândia do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203107, 'PI', 'Cristino Castro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203206, 'PI', 'Curimatá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203230, 'PI', 'Currais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203255, 'PI', 'Curralinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203271, 'PI', 'Curral Novo do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203305, 'PI', 'Demerval Lobão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203354, 'PI', 'Dirceu Arcoverde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203404, 'PI', 'Dom Expedito Lopes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203420, 'PI', 'Domingos Mourão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203453, 'PI', 'Dom Inocêncio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203503, 'PI', 'Elesbão Veloso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203602, 'PI', 'Eliseu Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203701, 'PI', 'Esperantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203750, 'PI', 'Fartura do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203800, 'PI', 'Flores do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203859, 'PI', 'Floresta do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2203909, 'PI', 'Floriano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204006, 'PI', 'Francinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204105, 'PI', 'Francisco Ayres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204154, 'PI', 'Francisco Macedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204204, 'PI', 'Francisco Santos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204303, 'PI', 'Fronteiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204352, 'PI', 'Geminiano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204402, 'PI', 'Gilbués');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204501, 'PI', 'Guadalupe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204550, 'PI', 'Guaribas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204600, 'PI', 'Hugo Napoleão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204659, 'PI', 'Ilha Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204709, 'PI', 'Inhuma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204808, 'PI', 'Ipiranga do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2204907, 'PI', 'Isaías Coelho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205003, 'PI', 'Itainópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205102, 'PI', 'Itaueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205151, 'PI', 'Jacobina do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205201, 'PI', 'Jaicós');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205250, 'PI', 'Jardim do Mulato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205276, 'PI', 'Jatobá do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205300, 'PI', 'Jerumenha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205359, 'PI', 'João Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205409, 'PI', 'Joaquim Pires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205458, 'PI', 'Joca Marques');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205508, 'PI', 'José de Freitas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205516, 'PI', 'Juazeiro do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205524, 'PI', 'Júlio Borges');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205532, 'PI', 'Jurema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205540, 'PI', 'Lagoinha do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205557, 'PI', 'Lagoa Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205565, 'PI', 'Lagoa do Barro do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205573, 'PI', 'Lagoa de São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205581, 'PI', 'Lagoa do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205599, 'PI', 'Lagoa do Sítio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205607, 'PI', 'Landri Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205706, 'PI', 'Luís Correia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205805, 'PI', 'Luzilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205854, 'PI', 'Madeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205904, 'PI', 'Manoel Emídio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2205953, 'PI', 'Marcolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206001, 'PI', 'Marcos Parente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206050, 'PI', 'Massapê do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206100, 'PI', 'Matias Olímpio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206209, 'PI', 'Miguel Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206308, 'PI', 'Miguel Leão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206357, 'PI', 'Milton Brandão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206407, 'PI', 'Monsenhor Gil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206506, 'PI', 'Monsenhor Hipólito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206605, 'PI', 'Monte Alegre do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206654, 'PI', 'Morro Cabeça no Tempo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206670, 'PI', 'Morro do Chapéu do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206696, 'PI', 'Murici dos Portelas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206704, 'PI', 'Nazaré do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206720, 'PI', 'Nazária');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206753, 'PI', 'Nossa Senhora de Nazaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206803, 'PI', 'Nossa Senhora dos Remédios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206902, 'PI', 'Novo Oriente do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2206951, 'PI', 'Novo Santo Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207009, 'PI', 'Oeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207108, 'PI', 'Olho D''Água do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207207, 'PI', 'Padre Marcos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207306, 'PI', 'Paes Landim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207355, 'PI', 'Pajeú do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207405, 'PI', 'Palmeira do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207504, 'PI', 'Palmeirais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207553, 'PI', 'Paquetá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207603, 'PI', 'Parnaguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207702, 'PI', 'Parnaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207751, 'PI', 'Passagem Franca do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207777, 'PI', 'Patos do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207793, 'PI', 'Pau D''Arco do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207801, 'PI', 'Paulistana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207850, 'PI', 'Pavussu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207900, 'PI', 'Pedro II');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207934, 'PI', 'Pedro Laurentino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2207959, 'PI', 'Nova Santa Rita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208007, 'PI', 'Picos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208106, 'PI', 'Pimenteiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208205, 'PI', 'Pio IX');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208304, 'PI', 'Piracuruca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208403, 'PI', 'Piripiri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208502, 'PI', 'Porto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208551, 'PI', 'Porto Alegre do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208601, 'PI', 'Prata do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208650, 'PI', 'Queimada Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208700, 'PI', 'Redenção do Gurguéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208809, 'PI', 'Regeneração');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208858, 'PI', 'Riacho Frio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208874, 'PI', 'Ribeira do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2208908, 'PI', 'Ribeiro Gonçalves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209005, 'PI', 'Rio Grande do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209104, 'PI', 'Santa Cruz do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209153, 'PI', 'Santa Cruz dos Milagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209203, 'PI', 'Santa Filomena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209302, 'PI', 'Santa Luz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209351, 'PI', 'Santana do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209377, 'PI', 'Santa Rosa do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209401, 'PI', 'Santo Antônio de Lisboa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209450, 'PI', 'Santo Antônio dos Milagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209500, 'PI', 'Santo Inácio do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209559, 'PI', 'São Braz do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209609, 'PI', 'São Félix do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209658, 'PI', 'São Francisco de Assis do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209708, 'PI', 'São Francisco do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209757, 'PI', 'São Gonçalo do Gurguéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209807, 'PI', 'São Gonçalo do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209856, 'PI', 'São João da Canabrava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209872, 'PI', 'São João da Fronteira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209906, 'PI', 'São João da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209955, 'PI', 'São João da Varjota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2209971, 'PI', 'São João do Arraial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210003, 'PI', 'São João do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210052, 'PI', 'São José do Divino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210102, 'PI', 'São José do Peixe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210201, 'PI', 'São José do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210300, 'PI', 'São Julião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210359, 'PI', 'São Lourenço do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210375, 'PI', 'São Luis do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210383, 'PI', 'São Miguel da Baixa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210391, 'PI', 'São Miguel do Fidalgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210409, 'PI', 'São Miguel do Tapuio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210508, 'PI', 'São Pedro do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210607, 'PI', 'São Raimundo Nonato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210623, 'PI', 'Sebastião Barros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210631, 'PI', 'Sebastião Leal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210656, 'PI', 'Sigefredo Pacheco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210706, 'PI', 'Simões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210805, 'PI', 'Simplício Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210904, 'PI', 'Socorro do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210938, 'PI', 'Sussuapara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210953, 'PI', 'Tamboril do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2210979, 'PI', 'Tanque do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211001, 'PI', 'Teresina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211100, 'PI', 'União');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211209, 'PI', 'Uruçuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211308, 'PI', 'Valença do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211357, 'PI', 'Várzea Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211407, 'PI', 'Várzea Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211506, 'PI', 'Vera Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211605, 'PI', 'Vila Nova do Piauí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2211704, 'PI', 'Wall Ferraz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300101, 'CE', 'Abaiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300150, 'CE', 'Acarape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300200, 'CE', 'Acaraú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300309, 'CE', 'Acopiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300408, 'CE', 'Aiuaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300507, 'CE', 'Alcântaras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300606, 'CE', 'Altaneira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300705, 'CE', 'Alto Santo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300754, 'CE', 'Amontada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300804, 'CE', 'Antonina do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2300903, 'CE', 'Apuiarés');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301000, 'CE', 'Aquiraz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301109, 'CE', 'Aracati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301208, 'CE', 'Aracoiaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301257, 'CE', 'Ararendá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301307, 'CE', 'Araripe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301406, 'CE', 'Aratuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301505, 'CE', 'Arneiroz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301604, 'CE', 'Assaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301703, 'CE', 'Aurora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301802, 'CE', 'Baixio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301851, 'CE', 'Banabuiú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301901, 'CE', 'Barbalha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2301950, 'CE', 'Barreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302008, 'CE', 'Barro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302057, 'CE', 'Barroquinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302107, 'CE', 'Baturité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302206, 'CE', 'Beberibe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302305, 'CE', 'Bela Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302404, 'CE', 'Boa Viagem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302503, 'CE', 'Brejo Santo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302602, 'CE', 'Camocim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302701, 'CE', 'Campos Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302800, 'CE', 'Canindé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2302909, 'CE', 'Capistrano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303006, 'CE', 'Caridade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303105, 'CE', 'Cariré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303204, 'CE', 'Caririaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303303, 'CE', 'Cariús');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303402, 'CE', 'Carnaubal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303501, 'CE', 'Cascavel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303600, 'CE', 'Catarina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303659, 'CE', 'Catunda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303709, 'CE', 'Caucaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303808, 'CE', 'Cedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303907, 'CE', 'Chaval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303931, 'CE', 'Choró');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2303956, 'CE', 'Chorozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304004, 'CE', 'Coreaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304103, 'CE', 'Crateús');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304202, 'CE', 'Crato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304236, 'CE', 'Croatá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304251, 'CE', 'Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304269, 'CE', 'Deputado Irapuan Pinheiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304277, 'CE', 'Ereré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304285, 'CE', 'Eusébio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304301, 'CE', 'Farias Brito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304350, 'CE', 'Forquilha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304400, 'CE', 'Fortaleza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304459, 'CE', 'Fortim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304509, 'CE', 'Frecheirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304608, 'CE', 'General Sampaio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304657, 'CE', 'Graça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304707, 'CE', 'Granja');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304806, 'CE', 'Granjeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304905, 'CE', 'Groaíras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2304954, 'CE', 'Guaiúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305001, 'CE', 'Guaraciaba do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305100, 'CE', 'Guaramiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305209, 'CE', 'Hidrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305233, 'CE', 'Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305266, 'CE', 'Ibaretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305308, 'CE', 'Ibiapina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305332, 'CE', 'Ibicuitinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305357, 'CE', 'Icapuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305407, 'CE', 'Icó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305506, 'CE', 'Iguatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305605, 'CE', 'Independência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305654, 'CE', 'Ipaporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305704, 'CE', 'Ipaumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305803, 'CE', 'Ipu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2305902, 'CE', 'Ipueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306009, 'CE', 'Iracema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306108, 'CE', 'Irauçuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306207, 'CE', 'Itaiçaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306256, 'CE', 'Itaitinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306306, 'CE', 'Itapajé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306405, 'CE', 'Itapipoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306504, 'CE', 'Itapiúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306553, 'CE', 'Itarema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306603, 'CE', 'Itatira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306702, 'CE', 'Jaguaretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306801, 'CE', 'Jaguaribara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2306900, 'CE', 'Jaguaribe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307007, 'CE', 'Jaguaruana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307106, 'CE', 'Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307205, 'CE', 'Jati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307254, 'CE', 'Jijoca de Jericoacoara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307304, 'CE', 'Juazeiro do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307403, 'CE', 'Jucás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307502, 'CE', 'Lavras da Mangabeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307601, 'CE', 'Limoeiro do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307635, 'CE', 'Madalena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307650, 'CE', 'Maracanaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307700, 'CE', 'Maranguape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307809, 'CE', 'Marco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2307908, 'CE', 'Martinópole');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308005, 'CE', 'Massapê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308104, 'CE', 'Mauriti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308203, 'CE', 'Meruoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308302, 'CE', 'Milagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308351, 'CE', 'Milhã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308377, 'CE', 'Miraíma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308401, 'CE', 'Missão Velha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308500, 'CE', 'Mombaça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308609, 'CE', 'Monsenhor Tabosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308708, 'CE', 'Morada Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308807, 'CE', 'Moraújo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2308906, 'CE', 'Morrinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309003, 'CE', 'Mucambo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309102, 'CE', 'Mulungu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309201, 'CE', 'Nova Olinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309300, 'CE', 'Nova Russas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309409, 'CE', 'Novo Oriente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309458, 'CE', 'Ocara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309508, 'CE', 'Orós');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309607, 'CE', 'Pacajus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309706, 'CE', 'Pacatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309805, 'CE', 'Pacoti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2309904, 'CE', 'Pacujá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310001, 'CE', 'Palhano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310100, 'CE', 'Palmácia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310209, 'CE', 'Paracuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310258, 'CE', 'Paraipaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310308, 'CE', 'Parambu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310407, 'CE', 'Paramoti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310506, 'CE', 'Pedra Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310605, 'CE', 'Penaforte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310704, 'CE', 'Pentecoste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310803, 'CE', 'Pereiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310852, 'CE', 'Pindoretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310902, 'CE', 'Piquet Carneiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2310951, 'CE', 'Pires Ferreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311009, 'CE', 'Poranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311108, 'CE', 'Porteiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311207, 'CE', 'Potengi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311231, 'CE', 'Potiretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311264, 'CE', 'Quiterianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311306, 'CE', 'Quixadá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311355, 'CE', 'Quixelô');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311405, 'CE', 'Quixeramobim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311504, 'CE', 'Quixeré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311603, 'CE', 'Redenção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311702, 'CE', 'Reriutaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311801, 'CE', 'Russas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311900, 'CE', 'Saboeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2311959, 'CE', 'Salitre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312007, 'CE', 'Santana do Acaraú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312106, 'CE', 'Santana do Cariri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312205, 'CE', 'Santa Quitéria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312304, 'CE', 'São Benedito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312403, 'CE', 'São Gonçalo do Amarante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312502, 'CE', 'São João do Jaguaribe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312601, 'CE', 'São Luís do Curu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312700, 'CE', 'Senador Pompeu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312809, 'CE', 'Senador Sá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2312908, 'CE', 'Sobral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313005, 'CE', 'Solonópole');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313104, 'CE', 'Tabuleiro do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313203, 'CE', 'Tamboril');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313252, 'CE', 'Tarrafas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313302, 'CE', 'Tauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313351, 'CE', 'Tejuçuoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313401, 'CE', 'Tianguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313500, 'CE', 'Trairi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313559, 'CE', 'Tururu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313609, 'CE', 'Ubajara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313708, 'CE', 'Umari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313757, 'CE', 'Umirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313807, 'CE', 'Uruburetama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313906, 'CE', 'Uruoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2313955, 'CE', 'Varjota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2314003, 'CE', 'Várzea Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2314102, 'CE', 'Viçosa do Ceará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400109, 'RN', 'Acari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400208, 'RN', 'Assú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400307, 'RN', 'Afonso Bezerra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400406, 'RN', 'Água Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400505, 'RN', 'Alexandria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400604, 'RN', 'Almino Afonso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400703, 'RN', 'Alto do Rodrigues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400802, 'RN', 'Angicos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2400901, 'RN', 'Antônio Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401008, 'RN', 'Apodi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401107, 'RN', 'Areia Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401206, 'RN', 'Arez');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401305, 'RN', 'Campo Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401404, 'RN', 'Baía Formosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401453, 'RN', 'Baraúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401503, 'RN', 'Barcelona');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401602, 'RN', 'Bento Fernandes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401651, 'RN', 'Bodó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401701, 'RN', 'Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401800, 'RN', 'Brejinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401859, 'RN', 'Caiçara do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2401909, 'RN', 'Caiçara do Rio do Vento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402006, 'RN', 'Caicó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402105, 'RN', 'Campo Redondo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402204, 'RN', 'Canguaretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402303, 'RN', 'Caraúbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402402, 'RN', 'Carnaúba dos Dantas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402501, 'RN', 'Carnaubais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402600, 'RN', 'Ceará-Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402709, 'RN', 'Cerro Corá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402808, 'RN', 'Coronel Ezequiel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2402907, 'RN', 'Coronel João Pessoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403004, 'RN', 'Cruzeta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403103, 'RN', 'Currais Novos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403202, 'RN', 'Doutor Severiano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403251, 'RN', 'Parnamirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403301, 'RN', 'Encanto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403400, 'RN', 'Equador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403509, 'RN', 'Espírito Santo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403608, 'RN', 'Extremoz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403707, 'RN', 'Felipe Guerra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403756, 'RN', 'Fernando Pedroza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403806, 'RN', 'Florânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2403905, 'RN', 'Francisco Dantas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404002, 'RN', 'Frutuoso Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404101, 'RN', 'Galinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404200, 'RN', 'Goianinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404309, 'RN', 'Governador Dix-Sept Rosado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404408, 'RN', 'Grossos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404507, 'RN', 'Guamaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404606, 'RN', 'Ielmo Marinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404705, 'RN', 'Ipanguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404804, 'RN', 'Ipueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404853, 'RN', 'Itajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2404903, 'RN', 'Itaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405009, 'RN', 'Jaçanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405108, 'RN', 'Jandaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405207, 'RN', 'Janduís');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405306, 'RN', 'Januário Cicco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405405, 'RN', 'Japi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405504, 'RN', 'Jardim de Angicos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405603, 'RN', 'Jardim de Piranhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405702, 'RN', 'Jardim do Seridó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405801, 'RN', 'João Câmara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2405900, 'RN', 'João Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406007, 'RN', 'José da Penha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406106, 'RN', 'Jucurutu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406155, 'RN', 'Jundiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406205, 'RN', 'Lagoa d''Anta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406304, 'RN', 'Lagoa de Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406403, 'RN', 'Lagoa de Velhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406502, 'RN', 'Lagoa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406601, 'RN', 'Lagoa Salgada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406700, 'RN', 'Lajes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406809, 'RN', 'Lajes Pintadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2406908, 'RN', 'Lucrécia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407005, 'RN', 'Luís Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407104, 'RN', 'Macaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407203, 'RN', 'Macau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407252, 'RN', 'Major Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407302, 'RN', 'Marcelino Vieira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407401, 'RN', 'Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407500, 'RN', 'Maxaranguape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407609, 'RN', 'Messias Targino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407708, 'RN', 'Montanhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407807, 'RN', 'Monte Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2407906, 'RN', 'Monte das Gameleiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408003, 'RN', 'Mossoró');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408102, 'RN', 'Natal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408201, 'RN', 'Nísia Floresta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408300, 'RN', 'Nova Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408409, 'RN', 'Olho d''Água do Borges');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408508, 'RN', 'Ouro Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408607, 'RN', 'Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408706, 'RN', 'Paraú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408805, 'RN', 'Parazinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408904, 'RN', 'Parelhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2408953, 'RN', 'Rio do Fogo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409100, 'RN', 'Passa e Fica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409209, 'RN', 'Passagem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409308, 'RN', 'Patu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409332, 'RN', 'Santa Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409407, 'RN', 'Pau dos Ferros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409506, 'RN', 'Pedra Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409605, 'RN', 'Pedra Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409704, 'RN', 'Pedro Avelino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409803, 'RN', 'Pedro Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2409902, 'RN', 'Pendências');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410009, 'RN', 'Pilões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410108, 'RN', 'Poço Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410207, 'RN', 'Portalegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410256, 'RN', 'Porto do Mangue');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410306, 'RN', 'Serra Caiada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410405, 'RN', 'Pureza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410504, 'RN', 'Rafael Fernandes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410603, 'RN', 'Rafael Godeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410702, 'RN', 'Riacho da Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410801, 'RN', 'Riacho de Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2410900, 'RN', 'Riachuelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411007, 'RN', 'Rodolfo Fernandes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411056, 'RN', 'Tibau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411106, 'RN', 'Ruy Barbosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411205, 'RN', 'Santa Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411403, 'RN', 'Santana do Matos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411429, 'RN', 'Santana do Seridó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411502, 'RN', 'Santo Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411601, 'RN', 'São Bento do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411700, 'RN', 'São Bento do Trairí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411809, 'RN', 'São Fernando');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2411908, 'RN', 'São Francisco do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412005, 'RN', 'São Gonçalo do Amarante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412104, 'RN', 'São João do Sabugi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412203, 'RN', 'São José de Mipibu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412302, 'RN', 'São José do Campestre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412401, 'RN', 'São José do Seridó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412500, 'RN', 'São Miguel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412559, 'RN', 'São Miguel do Gostoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412609, 'RN', 'São Paulo do Potengi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412708, 'RN', 'São Pedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412807, 'RN', 'São Rafael');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2412906, 'RN', 'São Tomé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413003, 'RN', 'São Vicente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413102, 'RN', 'Senador Elói de Souza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413201, 'RN', 'Senador Georgino Avelino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413300, 'RN', 'Serra de São Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413359, 'RN', 'Serra do Mel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413409, 'RN', 'Serra Negra do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413508, 'RN', 'Serrinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413557, 'RN', 'Serrinha dos Pintos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413607, 'RN', 'Severiano Melo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413706, 'RN', 'Sítio Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413805, 'RN', 'Taboleiro Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2413904, 'RN', 'Taipu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414001, 'RN', 'Tangará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414100, 'RN', 'Tenente Ananias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414159, 'RN', 'Tenente Laurentino Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414209, 'RN', 'Tibau do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414308, 'RN', 'Timbaúba dos Batistas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414407, 'RN', 'Touros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414456, 'RN', 'Triunfo Potiguar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414506, 'RN', 'Umarizal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414605, 'RN', 'Upanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414704, 'RN', 'Várzea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414753, 'RN', 'Venha-Ver');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414803, 'RN', 'Vera Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2414902, 'RN', 'Viçosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2415008, 'RN', 'Vila Flor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500106, 'PB', 'Água Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500205, 'PB', 'Aguiar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500304, 'PB', 'Alagoa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500403, 'PB', 'Alagoa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500502, 'PB', 'Alagoinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500536, 'PB', 'Alcantil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500577, 'PB', 'Algodão de Jandaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500601, 'PB', 'Alhandra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500700, 'PB', 'São João do Rio do Peixe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500734, 'PB', 'Amparo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500775, 'PB', 'Aparecida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500809, 'PB', 'Araçagi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2500908, 'PB', 'Arara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501005, 'PB', 'Araruna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501104, 'PB', 'Areia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501153, 'PB', 'Areia de Baraúnas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501203, 'PB', 'Areial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501302, 'PB', 'Aroeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501351, 'PB', 'Assunção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501401, 'PB', 'Baía da Traição');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501500, 'PB', 'Bananeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501534, 'PB', 'Baraúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501575, 'PB', 'Barra de Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501609, 'PB', 'Barra de Santa Rosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501708, 'PB', 'Barra de São Miguel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501807, 'PB', 'Bayeux');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2501906, 'PB', 'Belém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502003, 'PB', 'Belém do Brejo do Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502052, 'PB', 'Bernardino Batista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502102, 'PB', 'Boa Ventura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502151, 'PB', 'Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502201, 'PB', 'Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502300, 'PB', 'Bom Sucesso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502409, 'PB', 'Bonito de Santa Fé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502508, 'PB', 'Boqueirão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502607, 'PB', 'Igaracy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502706, 'PB', 'Borborema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502805, 'PB', 'Brejo do Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2502904, 'PB', 'Brejo dos Santos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503001, 'PB', 'Caaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503100, 'PB', 'Cabaceiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503209, 'PB', 'Cabedelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503308, 'PB', 'Cachoeira dos Índios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503407, 'PB', 'Cacimba de Areia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503506, 'PB', 'Cacimba de Dentro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503555, 'PB', 'Cacimbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503605, 'PB', 'Caiçara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503704, 'PB', 'Cajazeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503753, 'PB', 'Cajazeirinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503803, 'PB', 'Caldas Brandão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2503902, 'PB', 'Camalaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504009, 'PB', 'Campina Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504033, 'PB', 'Capim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504074, 'PB', 'Caraúbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504108, 'PB', 'Carrapateira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504157, 'PB', 'Casserengue');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504207, 'PB', 'Catingueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504306, 'PB', 'Catolé do Rocha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504355, 'PB', 'Caturité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504405, 'PB', 'Conceição');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504504, 'PB', 'Condado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504603, 'PB', 'Conde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504702, 'PB', 'Congo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504801, 'PB', 'Coremas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504850, 'PB', 'Coxixola');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2504900, 'PB', 'Cruz do Espírito Santo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505006, 'PB', 'Cubati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505105, 'PB', 'Cuité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505204, 'PB', 'Cuitegi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505238, 'PB', 'Cuité de Mamanguape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505279, 'PB', 'Curral de Cima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505303, 'PB', 'Curral Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505352, 'PB', 'Damião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505402, 'PB', 'Desterro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505501, 'PB', 'Vista Serrana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505600, 'PB', 'Diamante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505709, 'PB', 'Dona Inês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505808, 'PB', 'Duas Estradas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2505907, 'PB', 'Emas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506004, 'PB', 'Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506103, 'PB', 'Fagundes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506202, 'PB', 'Frei Martinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506251, 'PB', 'Gado Bravo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506301, 'PB', 'Guarabira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506400, 'PB', 'Gurinhém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506509, 'PB', 'Gurjão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506608, 'PB', 'Ibiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506707, 'PB', 'Imaculada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506806, 'PB', 'Ingá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2506905, 'PB', 'Itabaiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507002, 'PB', 'Itaporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507101, 'PB', 'Itapororoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507200, 'PB', 'Itatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507309, 'PB', 'Jacaraú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507408, 'PB', 'Jericó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507507, 'PB', 'João Pessoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507606, 'PB', 'Juarez Távora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507705, 'PB', 'Juazeirinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507804, 'PB', 'Junco do Seridó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2507903, 'PB', 'Juripiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508000, 'PB', 'Juru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508109, 'PB', 'Lagoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508208, 'PB', 'Lagoa de Dentro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508307, 'PB', 'Lagoa Seca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508406, 'PB', 'Lastro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508505, 'PB', 'Livramento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508554, 'PB', 'Logradouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508604, 'PB', 'Lucena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508703, 'PB', 'Mãe d''Água');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508802, 'PB', 'Malta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2508901, 'PB', 'Mamanguape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509008, 'PB', 'Manaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509057, 'PB', 'Marcação');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509107, 'PB', 'Mari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509156, 'PB', 'Marizópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509206, 'PB', 'Massaranduba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509305, 'PB', 'Mataraca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509339, 'PB', 'Matinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509370, 'PB', 'Mato Grosso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509396, 'PB', 'Maturéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509404, 'PB', 'Mogeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509503, 'PB', 'Montadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509602, 'PB', 'Monte Horebe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509701, 'PB', 'Monteiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509800, 'PB', 'Mulungu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2509909, 'PB', 'Natuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510006, 'PB', 'Nazarezinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510105, 'PB', 'Nova Floresta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510204, 'PB', 'Nova Olinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510303, 'PB', 'Nova Palmeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510402, 'PB', 'Olho d''Água');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510501, 'PB', 'Olivedos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510600, 'PB', 'Ouro Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510659, 'PB', 'Parari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510709, 'PB', 'Passagem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510808, 'PB', 'Patos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2510907, 'PB', 'Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511004, 'PB', 'Pedra Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511103, 'PB', 'Pedra Lavrada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511202, 'PB', 'Pedras de Fogo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511301, 'PB', 'Piancó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511400, 'PB', 'Picuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511509, 'PB', 'Pilar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511608, 'PB', 'Pilões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511707, 'PB', 'Pilõezinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511806, 'PB', 'Pirpirituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2511905, 'PB', 'Pitimbu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512002, 'PB', 'Pocinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512036, 'PB', 'Poço Dantas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512077, 'PB', 'Poço de José de Moura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512101, 'PB', 'Pombal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512200, 'PB', 'Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512309, 'PB', 'Princesa Isabel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512408, 'PB', 'Puxinanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512507, 'PB', 'Queimadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512606, 'PB', 'Quixaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512705, 'PB', 'Remígio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512721, 'PB', 'Pedro Régis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512747, 'PB', 'Riachão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512754, 'PB', 'Riachão do Bacamarte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512762, 'PB', 'Riachão do Poço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512788, 'PB', 'Riacho de Santo Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512804, 'PB', 'Riacho dos Cavalos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2512903, 'PB', 'Rio Tinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513000, 'PB', 'Salgadinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513109, 'PB', 'Salgado de São Félix');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513158, 'PB', 'Santa Cecília');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513208, 'PB', 'Santa Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513307, 'PB', 'Santa Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513356, 'PB', 'Santa Inês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513406, 'PB', 'Santa Luzia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513505, 'PB', 'Santana de Mangueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513604, 'PB', 'Santana dos Garrotes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513653, 'PB', 'Joca Claudino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513703, 'PB', 'Santa Rita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513802, 'PB', 'Santa Teresinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513851, 'PB', 'Santo André');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513901, 'PB', 'São Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513927, 'PB', 'São Bentinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513943, 'PB', 'São Domingos do Cariri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513968, 'PB', 'São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2513984, 'PB', 'São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514008, 'PB', 'São João do Cariri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514107, 'PB', 'São João do Tigre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514206, 'PB', 'São José da Lagoa Tapada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514305, 'PB', 'São José de Caiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514404, 'PB', 'São José de Espinharas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514453, 'PB', 'São José dos Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514503, 'PB', 'São José de Piranhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514552, 'PB', 'São José de Princesa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514602, 'PB', 'São José do Bonfim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514651, 'PB', 'São José do Brejo do Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514701, 'PB', 'São José do Sabugi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514800, 'PB', 'São José dos Cordeiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2514909, 'PB', 'São Mamede');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515005, 'PB', 'São Miguel de Taipu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515104, 'PB', 'São Sebastião de Lagoa de Roça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515203, 'PB', 'São Sebastião do Umbuzeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515302, 'PB', 'Sapé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515401, 'PB', 'São Vicente do Seridó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515500, 'PB', 'Serra Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515609, 'PB', 'Serra da Raiz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515708, 'PB', 'Serra Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515807, 'PB', 'Serra Redonda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515906, 'PB', 'Serraria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515930, 'PB', 'Sertãozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2515971, 'PB', 'Sobrado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516003, 'PB', 'Solânea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516102, 'PB', 'Soledade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516151, 'PB', 'Sossêgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516201, 'PB', 'Sousa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516300, 'PB', 'Sumé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516409, 'PB', 'Tacima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516508, 'PB', 'Taperoá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516607, 'PB', 'Tavares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516706, 'PB', 'Teixeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516755, 'PB', 'Tenório');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516805, 'PB', 'Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2516904, 'PB', 'Uiraúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2517001, 'PB', 'Umbuzeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2517100, 'PB', 'Várzea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2517209, 'PB', 'Vieirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2517407, 'PB', 'Zabelê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600054, 'PE', 'Abreu e Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600104, 'PE', 'Afogados da Ingazeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600203, 'PE', 'Afrânio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600302, 'PE', 'Agrestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600401, 'PE', 'Água Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600500, 'PE', 'Águas Belas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600609, 'PE', 'Alagoinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600708, 'PE', 'Aliança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600807, 'PE', 'Altinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2600906, 'PE', 'Amaraji');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601003, 'PE', 'Angelim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601052, 'PE', 'Araçoiaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601102, 'PE', 'Araripina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601201, 'PE', 'Arcoverde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601300, 'PE', 'Barra de Guabiraba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601409, 'PE', 'Barreiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601508, 'PE', 'Belém de Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601607, 'PE', 'Belém do São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601706, 'PE', 'Belo Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601805, 'PE', 'Betânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2601904, 'PE', 'Bezerros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602001, 'PE', 'Bodocó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602100, 'PE', 'Bom Conselho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602209, 'PE', 'Bom Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602308, 'PE', 'Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602407, 'PE', 'Brejão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602506, 'PE', 'Brejinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602605, 'PE', 'Brejo da Madre de Deus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602704, 'PE', 'Buenos Aires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602803, 'PE', 'Buíque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2602902, 'PE', 'Cabo de Santo Agostinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603009, 'PE', 'Cabrobó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603108, 'PE', 'Cachoeirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603207, 'PE', 'Caetés');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603306, 'PE', 'Calçado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603405, 'PE', 'Calumbi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603454, 'PE', 'Camaragibe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603504, 'PE', 'Camocim de São Félix');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603603, 'PE', 'Camutanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603702, 'PE', 'Canhotinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603801, 'PE', 'Capoeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603900, 'PE', 'Carnaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2603926, 'PE', 'Carnaubeira da Penha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604007, 'PE', 'Carpina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604106, 'PE', 'Caruaru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604155, 'PE', 'Casinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604205, 'PE', 'Catende');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604304, 'PE', 'Cedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604403, 'PE', 'Chã de Alegria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604502, 'PE', 'Chã Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604601, 'PE', 'Condado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604700, 'PE', 'Correntes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604809, 'PE', 'Cortês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2604908, 'PE', 'Cumaru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605004, 'PE', 'Cupira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605103, 'PE', 'Custódia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605152, 'PE', 'Dormentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605202, 'PE', 'Escada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605301, 'PE', 'Exu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605400, 'PE', 'Feira Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605459, 'PE', 'Fernando de Noronha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605509, 'PE', 'Ferreiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605608, 'PE', 'Flores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605707, 'PE', 'Floresta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605806, 'PE', 'Frei Miguelinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2605905, 'PE', 'Gameleira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606002, 'PE', 'Garanhuns');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606101, 'PE', 'Glória do Goitá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606200, 'PE', 'Goiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606309, 'PE', 'Granito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606408, 'PE', 'Gravatá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606507, 'PE', 'Iati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606606, 'PE', 'Ibimirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606705, 'PE', 'Ibirajuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606804, 'PE', 'Igarassu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2606903, 'PE', 'Iguaracy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607000, 'PE', 'Inajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607109, 'PE', 'Ingazeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607208, 'PE', 'Ipojuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607307, 'PE', 'Ipubi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607406, 'PE', 'Itacuruba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607505, 'PE', 'Itaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607604, 'PE', 'Ilha de Itamaracá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607653, 'PE', 'Itambé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607703, 'PE', 'Itapetim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607752, 'PE', 'Itapissuma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607802, 'PE', 'Itaquitinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607901, 'PE', 'Jaboatão dos Guararapes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2607950, 'PE', 'Jaqueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608008, 'PE', 'Jataúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608057, 'PE', 'Jatobá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608107, 'PE', 'João Alfredo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608206, 'PE', 'Joaquim Nabuco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608255, 'PE', 'Jucati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608305, 'PE', 'Jupi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608404, 'PE', 'Jurema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608453, 'PE', 'Lagoa do Carro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608503, 'PE', 'Lagoa de Itaenga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608602, 'PE', 'Lagoa do Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608701, 'PE', 'Lagoa dos Gatos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608750, 'PE', 'Lagoa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608800, 'PE', 'Lajedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2608909, 'PE', 'Limoeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609006, 'PE', 'Macaparana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609105, 'PE', 'Machados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609154, 'PE', 'Manari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609204, 'PE', 'Maraial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609303, 'PE', 'Mirandiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609402, 'PE', 'Moreno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609501, 'PE', 'Nazaré da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609600, 'PE', 'Olinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609709, 'PE', 'Orobó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609808, 'PE', 'Orocó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2609907, 'PE', 'Ouricuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610004, 'PE', 'Palmares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610103, 'PE', 'Palmeirina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610202, 'PE', 'Panelas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610301, 'PE', 'Paranatama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610400, 'PE', 'Parnamirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610509, 'PE', 'Passira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610608, 'PE', 'Paudalho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610707, 'PE', 'Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610806, 'PE', 'Pedra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2610905, 'PE', 'Pesqueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611002, 'PE', 'Petrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611101, 'PE', 'Petrolina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611200, 'PE', 'Poção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611309, 'PE', 'Pombos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611408, 'PE', 'Primavera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611507, 'PE', 'Quipapá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611533, 'PE', 'Quixaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611606, 'PE', 'Recife');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611705, 'PE', 'Riacho das Almas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611804, 'PE', 'Ribeirão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2611903, 'PE', 'Rio Formoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612000, 'PE', 'Sairé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612109, 'PE', 'Salgadinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612208, 'PE', 'Salgueiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612307, 'PE', 'Saloá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612406, 'PE', 'Sanharó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612455, 'PE', 'Santa Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612471, 'PE', 'Santa Cruz da Baixa Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612505, 'PE', 'Santa Cruz do Capibaribe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612554, 'PE', 'Santa Filomena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612604, 'PE', 'Santa Maria da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612703, 'PE', 'Santa Maria do Cambucá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612802, 'PE', 'Santa Terezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2612901, 'PE', 'São Benedito do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613008, 'PE', 'São Bento do Una');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613107, 'PE', 'São Caitano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613206, 'PE', 'São João');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613305, 'PE', 'São Joaquim do Monte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613404, 'PE', 'São José da Coroa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613503, 'PE', 'São José do Belmonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613602, 'PE', 'São José do Egito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613701, 'PE', 'São Lourenço da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613800, 'PE', 'São Vicente Férrer');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2613909, 'PE', 'Serra Talhada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614006, 'PE', 'Serrita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614105, 'PE', 'Sertânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614204, 'PE', 'Sirinhaém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614303, 'PE', 'Moreilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614402, 'PE', 'Solidão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614501, 'PE', 'Surubim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614600, 'PE', 'Tabira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614709, 'PE', 'Tacaimbó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614808, 'PE', 'Tacaratu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2614857, 'PE', 'Tamandaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615003, 'PE', 'Taquaritinga do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615102, 'PE', 'Terezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615201, 'PE', 'Terra Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615300, 'PE', 'Timbaúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615409, 'PE', 'Toritama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615508, 'PE', 'Tracunhaém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615607, 'PE', 'Trindade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615706, 'PE', 'Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615805, 'PE', 'Tupanatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2615904, 'PE', 'Tuparetama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616001, 'PE', 'Venturosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616100, 'PE', 'Verdejante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616183, 'PE', 'Vertente do Lério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616209, 'PE', 'Vertentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616308, 'PE', 'Vicência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616407, 'PE', 'Vitória de Santo Antão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2616506, 'PE', 'Xexéu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700102, 'AL', 'Água Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700201, 'AL', 'Anadia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700300, 'AL', 'Arapiraca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700409, 'AL', 'Atalaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700508, 'AL', 'Barra de Santo Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700607, 'AL', 'Barra de São Miguel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700706, 'AL', 'Batalha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700805, 'AL', 'Belém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2700904, 'AL', 'Belo Monte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701001, 'AL', 'Boca da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701100, 'AL', 'Branquinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701209, 'AL', 'Cacimbinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701308, 'AL', 'Cajueiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701357, 'AL', 'Campestre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701407, 'AL', 'Campo Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701506, 'AL', 'Campo Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701605, 'AL', 'Canapi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701704, 'AL', 'Capela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701803, 'AL', 'Carneiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2701902, 'AL', 'Chã Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702009, 'AL', 'Coité do Nóia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702108, 'AL', 'Colônia Leopoldina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702207, 'AL', 'Coqueiro Seco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702306, 'AL', 'Coruripe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702355, 'AL', 'Craíbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702405, 'AL', 'Delmiro Gouveia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702504, 'AL', 'Dois Riachos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702553, 'AL', 'Estrela de Alagoas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702603, 'AL', 'Feira Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702702, 'AL', 'Feliz Deserto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702801, 'AL', 'Flexeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2702900, 'AL', 'Girau do Ponciano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703007, 'AL', 'Ibateguara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703106, 'AL', 'Igaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703205, 'AL', 'Igreja Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703304, 'AL', 'Inhapi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703403, 'AL', 'Jacaré dos Homens');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703502, 'AL', 'Jacuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703601, 'AL', 'Japaratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703700, 'AL', 'Jaramataia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703759, 'AL', 'Jequiá da Praia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703809, 'AL', 'Joaquim Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2703908, 'AL', 'Jundiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704005, 'AL', 'Junqueiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704104, 'AL', 'Lagoa da Canoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704203, 'AL', 'Limoeiro de Anadia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704302, 'AL', 'Maceió');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704401, 'AL', 'Major Isidoro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704500, 'AL', 'Maragogi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704609, 'AL', 'Maravilha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704708, 'AL', 'Marechal Deodoro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704807, 'AL', 'Maribondo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2704906, 'AL', 'Mar Vermelho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705002, 'AL', 'Mata Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705101, 'AL', 'Matriz de Camaragibe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705200, 'AL', 'Messias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705309, 'AL', 'Minador do Negrão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705408, 'AL', 'Monteirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705507, 'AL', 'Murici');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705606, 'AL', 'Novo Lino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705705, 'AL', 'Olho d''Água das Flores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705804, 'AL', 'Olho d''Água do Casado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2705903, 'AL', 'Olho d''Água Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706000, 'AL', 'Olivença');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706109, 'AL', 'Ouro Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706208, 'AL', 'Palestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706307, 'AL', 'Palmeira dos Índios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706406, 'AL', 'Pão de Açúcar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706422, 'AL', 'Pariconha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706448, 'AL', 'Paripueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706505, 'AL', 'Passo de Camaragibe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706604, 'AL', 'Paulo Jacinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706703, 'AL', 'Penedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706802, 'AL', 'Piaçabuçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2706901, 'AL', 'Pilar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707008, 'AL', 'Pindoba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707107, 'AL', 'Piranhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707206, 'AL', 'Poço das Trincheiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707305, 'AL', 'Porto Calvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707404, 'AL', 'Porto de Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707503, 'AL', 'Porto Real do Colégio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707602, 'AL', 'Quebrangulo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707701, 'AL', 'Rio Largo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707800, 'AL', 'Roteiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2707909, 'AL', 'Santa Luzia do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708006, 'AL', 'Santana do Ipanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708105, 'AL', 'Santana do Mundaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708204, 'AL', 'São Brás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708303, 'AL', 'São José da Laje');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708402, 'AL', 'São José da Tapera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708501, 'AL', 'São Luís do Quitunde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708600, 'AL', 'São Miguel dos Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708709, 'AL', 'São Miguel dos Milagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708808, 'AL', 'São Sebastião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708907, 'AL', 'Satuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2708956, 'AL', 'Senador Rui Palmeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709004, 'AL', 'Tanque d''Arca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709103, 'AL', 'Taquarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709152, 'AL', 'Teotônio Vilela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709202, 'AL', 'Traipu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709301, 'AL', 'União dos Palmares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2709400, 'AL', 'Viçosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800100, 'SE', 'Amparo do São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800209, 'SE', 'Aquidabã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800308, 'SE', 'Aracaju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800407, 'SE', 'Arauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800506, 'SE', 'Areia Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800605, 'SE', 'Barra dos Coqueiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800670, 'SE', 'Boquim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2800704, 'SE', 'Brejo Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801009, 'SE', 'Campo do Brito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801108, 'SE', 'Canhoba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801207, 'SE', 'Canindé de São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801306, 'SE', 'Capela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801405, 'SE', 'Carira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801504, 'SE', 'Carmópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801603, 'SE', 'Cedro de São João');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801702, 'SE', 'Cristinápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2801900, 'SE', 'Cumbe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802007, 'SE', 'Divina Pastora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802106, 'SE', 'Estância');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802205, 'SE', 'Feira Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802304, 'SE', 'Frei Paulo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802403, 'SE', 'Gararu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802502, 'SE', 'General Maynard');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802601, 'SE', 'Graccho Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802700, 'SE', 'Ilha das Flores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802809, 'SE', 'Indiaroba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2802908, 'SE', 'Itabaiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803005, 'SE', 'Itabaianinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803104, 'SE', 'Itabi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803203, 'SE', 'Itaporanga d''Ajuda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803302, 'SE', 'Japaratuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803401, 'SE', 'Japoatã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803500, 'SE', 'Lagarto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803609, 'SE', 'Laranjeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803708, 'SE', 'Macambira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803807, 'SE', 'Malhada dos Bois');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2803906, 'SE', 'Malhador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804003, 'SE', 'Maruim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804102, 'SE', 'Moita Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804201, 'SE', 'Monte Alegre de Sergipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804300, 'SE', 'Muribeca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804409, 'SE', 'Neópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804458, 'SE', 'Nossa Senhora Aparecida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804508, 'SE', 'Nossa Senhora da Glória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804607, 'SE', 'Nossa Senhora das Dores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804706, 'SE', 'Nossa Senhora de Lourdes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804805, 'SE', 'Nossa Senhora do Socorro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2804904, 'SE', 'Pacatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805000, 'SE', 'Pedra Mole');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805109, 'SE', 'Pedrinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805208, 'SE', 'Pinhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805307, 'SE', 'Pirambu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805406, 'SE', 'Poço Redondo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805505, 'SE', 'Poço Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805604, 'SE', 'Porto da Folha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805703, 'SE', 'Propriá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805802, 'SE', 'Riachão do Dantas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2805901, 'SE', 'Riachuelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806008, 'SE', 'Ribeirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806107, 'SE', 'Rosário do Catete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806206, 'SE', 'Salgado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806305, 'SE', 'Santa Luzia do Itanhy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806404, 'SE', 'Santana do São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806503, 'SE', 'Santa Rosa de Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806602, 'SE', 'Santo Amaro das Brotas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806701, 'SE', 'São Cristóvão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806800, 'SE', 'São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2806909, 'SE', 'São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807006, 'SE', 'São Miguel do Aleixo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807105, 'SE', 'Simão Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807204, 'SE', 'Siriri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807303, 'SE', 'Telha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807402, 'SE', 'Tobias Barreto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807501, 'SE', 'Tomar do Geru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2807600, 'SE', 'Umbaúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900108, 'BA', 'Abaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900207, 'BA', 'Abaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900306, 'BA', 'Acajutiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900355, 'BA', 'Adustina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900405, 'BA', 'Água Fria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900504, 'BA', 'Érico Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900603, 'BA', 'Aiquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900702, 'BA', 'Alagoinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900801, 'BA', 'Alcobaça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2900900, 'BA', 'Almadina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901007, 'BA', 'Amargosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901106, 'BA', 'Amélia Rodrigues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901155, 'BA', 'América Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901205, 'BA', 'Anagé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901304, 'BA', 'Andaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901353, 'BA', 'Andorinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901403, 'BA', 'Angical');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901502, 'BA', 'Anguera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901601, 'BA', 'Antas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901700, 'BA', 'Antônio Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901809, 'BA', 'Antônio Gonçalves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901908, 'BA', 'Aporá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2901957, 'BA', 'Apuarema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902005, 'BA', 'Aracatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902054, 'BA', 'Araçás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902104, 'BA', 'Araci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902203, 'BA', 'Aramari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902252, 'BA', 'Arataca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902302, 'BA', 'Aratuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902401, 'BA', 'Aurelino Leal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902500, 'BA', 'Baianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902609, 'BA', 'Baixa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902658, 'BA', 'Banzaê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902708, 'BA', 'Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902807, 'BA', 'Barra da Estiva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2902906, 'BA', 'Barra do Choça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903003, 'BA', 'Barra do Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903102, 'BA', 'Barra do Rocha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903201, 'BA', 'Barreiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903235, 'BA', 'Barro Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903276, 'BA', 'Barrocas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903300, 'BA', 'Barro Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903409, 'BA', 'Belmonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903508, 'BA', 'Belo Campo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903607, 'BA', 'Biritinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903706, 'BA', 'Boa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903805, 'BA', 'Boa Vista do Tupim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903904, 'BA', 'Bom Jesus da Lapa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2903953, 'BA', 'Bom Jesus da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904001, 'BA', 'Boninal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904050, 'BA', 'Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904100, 'BA', 'Boquira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904209, 'BA', 'Botuporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904308, 'BA', 'Brejões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904407, 'BA', 'Brejolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904506, 'BA', 'Brotas de Macaúbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904605, 'BA', 'Brumado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904704, 'BA', 'Buerarema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904753, 'BA', 'Buritirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904803, 'BA', 'Caatiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904852, 'BA', 'Cabaceiras do Paraguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2904902, 'BA', 'Cachoeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905008, 'BA', 'Caculé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905107, 'BA', 'Caém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905156, 'BA', 'Caetanos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905206, 'BA', 'Caetité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905305, 'BA', 'Cafarnaum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905404, 'BA', 'Cairu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905503, 'BA', 'Caldeirão Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905602, 'BA', 'Camacan');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905701, 'BA', 'Camaçari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905800, 'BA', 'Camamu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2905909, 'BA', 'Campo Alegre de Lourdes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906006, 'BA', 'Campo Formoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906105, 'BA', 'Canápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906204, 'BA', 'Canarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906303, 'BA', 'Canavieiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906402, 'BA', 'Candeal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906501, 'BA', 'Candeias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906600, 'BA', 'Candiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906709, 'BA', 'Cândido Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906808, 'BA', 'Cansanção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906824, 'BA', 'Canudos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906857, 'BA', 'Capela do Alto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906873, 'BA', 'Capim Grosso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906899, 'BA', 'Caraíbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2906907, 'BA', 'Caravelas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907004, 'BA', 'Cardeal da Silva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907103, 'BA', 'Carinhanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907202, 'BA', 'Casa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907301, 'BA', 'Castro Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907400, 'BA', 'Catolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907509, 'BA', 'Catu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907558, 'BA', 'Caturama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907608, 'BA', 'Central');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907707, 'BA', 'Chorrochó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907806, 'BA', 'Cícero Dantas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2907905, 'BA', 'Cipó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908002, 'BA', 'Coaraci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908101, 'BA', 'Cocos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908200, 'BA', 'Conceição da Feira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908309, 'BA', 'Conceição do Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908408, 'BA', 'Conceição do Coité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908507, 'BA', 'Conceição do Jacuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908606, 'BA', 'Conde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908705, 'BA', 'Condeúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908804, 'BA', 'Contendas do Sincorá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2908903, 'BA', 'Coração de Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909000, 'BA', 'Cordeiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909109, 'BA', 'Coribe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909208, 'BA', 'Coronel João Sá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909307, 'BA', 'Correntina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909406, 'BA', 'Cotegipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909505, 'BA', 'Cravolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909604, 'BA', 'Crisópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909703, 'BA', 'Cristópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909802, 'BA', 'Cruz das Almas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2909901, 'BA', 'Curaçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910008, 'BA', 'Dário Meira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910057, 'BA', 'Dias d''Ávila');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910107, 'BA', 'Dom Basílio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910206, 'BA', 'Dom Macedo Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910305, 'BA', 'Elísio Medrado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910404, 'BA', 'Encruzilhada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910503, 'BA', 'Entre Rios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910602, 'BA', 'Esplanada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910701, 'BA', 'Euclides da Cunha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910727, 'BA', 'Eunápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910750, 'BA', 'Fátima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910776, 'BA', 'Feira da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910800, 'BA', 'Feira de Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910859, 'BA', 'Filadélfia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2910909, 'BA', 'Firmino Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911006, 'BA', 'Floresta Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911105, 'BA', 'Formosa do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911204, 'BA', 'Gandu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911253, 'BA', 'Gavião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911303, 'BA', 'Gentio do Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911402, 'BA', 'Glória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911501, 'BA', 'Gongogi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911600, 'BA', 'Governador Mangabeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911659, 'BA', 'Guajeru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911709, 'BA', 'Guanambi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911808, 'BA', 'Guaratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911857, 'BA', 'Heliópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2911907, 'BA', 'Iaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912004, 'BA', 'Ibiassucê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912103, 'BA', 'Ibicaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912202, 'BA', 'Ibicoara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912301, 'BA', 'Ibicuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912400, 'BA', 'Ibipeba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912509, 'BA', 'Ibipitanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912608, 'BA', 'Ibiquera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912707, 'BA', 'Ibirapitanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912806, 'BA', 'Ibirapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2912905, 'BA', 'Ibirataia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913002, 'BA', 'Ibitiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913101, 'BA', 'Ibititá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913200, 'BA', 'Ibotirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913309, 'BA', 'Ichu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913408, 'BA', 'Igaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913457, 'BA', 'Igrapiúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913507, 'BA', 'Iguaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913606, 'BA', 'Ilhéus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913705, 'BA', 'Inhambupe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913804, 'BA', 'Ipecaetá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2913903, 'BA', 'Ipiaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914000, 'BA', 'Ipirá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914109, 'BA', 'Ipupiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914208, 'BA', 'Irajuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914307, 'BA', 'Iramaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914406, 'BA', 'Iraquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914505, 'BA', 'Irará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914604, 'BA', 'Irecê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914653, 'BA', 'Itabela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914703, 'BA', 'Itaberaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914802, 'BA', 'Itabuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2914901, 'BA', 'Itacaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915007, 'BA', 'Itaeté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915106, 'BA', 'Itagi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915205, 'BA', 'Itagibá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915304, 'BA', 'Itagimirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915353, 'BA', 'Itaguaçu da Bahia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915403, 'BA', 'Itaju do Colônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915502, 'BA', 'Itajuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915601, 'BA', 'Itamaraju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915700, 'BA', 'Itamari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915809, 'BA', 'Itambé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2915908, 'BA', 'Itanagra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916005, 'BA', 'Itanhém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916104, 'BA', 'Itaparica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916203, 'BA', 'Itapé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916302, 'BA', 'Itapebi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916401, 'BA', 'Itapetinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916500, 'BA', 'Itapicuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916609, 'BA', 'Itapitanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916708, 'BA', 'Itaquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916807, 'BA', 'Itarantim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916856, 'BA', 'Itatim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2916906, 'BA', 'Itiruçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917003, 'BA', 'Itiúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917102, 'BA', 'Itororó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917201, 'BA', 'Ituaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917300, 'BA', 'Ituberá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917334, 'BA', 'Iuiu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917359, 'BA', 'Jaborandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917409, 'BA', 'Jacaraci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917508, 'BA', 'Jacobina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917607, 'BA', 'Jaguaquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917706, 'BA', 'Jaguarari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917805, 'BA', 'Jaguaripe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2917904, 'BA', 'Jandaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918001, 'BA', 'Jequié');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918100, 'BA', 'Jeremoabo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918209, 'BA', 'Jiquiriçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918308, 'BA', 'Jitaúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918357, 'BA', 'João Dourado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918407, 'BA', 'Juazeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918456, 'BA', 'Jucuruçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918506, 'BA', 'Jussara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918555, 'BA', 'Jussari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918605, 'BA', 'Jussiape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918704, 'BA', 'Lafaiete Coutinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918753, 'BA', 'Lagoa Real');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918803, 'BA', 'Laje');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2918902, 'BA', 'Lajedão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919009, 'BA', 'Lajedinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919058, 'BA', 'Lajedo do Tabocal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919108, 'BA', 'Lamarão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919157, 'BA', 'Lapão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919207, 'BA', 'Lauro de Freitas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919306, 'BA', 'Lençóis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919405, 'BA', 'Licínio de Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919504, 'BA', 'Livramento de Nossa Senhora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919553, 'BA', 'Luís Eduardo Magalhães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919603, 'BA', 'Macajuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919702, 'BA', 'Macarani');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919801, 'BA', 'Macaúbas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919900, 'BA', 'Macururé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919926, 'BA', 'Madre de Deus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2919959, 'BA', 'Maetinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920007, 'BA', 'Maiquinique');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920106, 'BA', 'Mairi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920205, 'BA', 'Malhada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920304, 'BA', 'Malhada de Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920403, 'BA', 'Manoel Vitorino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920452, 'BA', 'Mansidão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920502, 'BA', 'Maracás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920601, 'BA', 'Maragogipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920700, 'BA', 'Maraú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920809, 'BA', 'Marcionílio Souza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2920908, 'BA', 'Mascote');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921005, 'BA', 'Mata de São João');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921054, 'BA', 'Matina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921104, 'BA', 'Medeiros Neto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921203, 'BA', 'Miguel Calmon');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921302, 'BA', 'Milagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921401, 'BA', 'Mirangaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921450, 'BA', 'Mirante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921500, 'BA', 'Monte Santo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921609, 'BA', 'Morpará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921708, 'BA', 'Morro do Chapéu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921807, 'BA', 'Mortugaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2921906, 'BA', 'Mucugê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922003, 'BA', 'Mucuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922052, 'BA', 'Mulungu do Morro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922102, 'BA', 'Mundo Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922201, 'BA', 'Muniz Ferreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922250, 'BA', 'Muquém do São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922300, 'BA', 'Muritiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922409, 'BA', 'Mutuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922508, 'BA', 'Nazaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922607, 'BA', 'Nilo Peçanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922656, 'BA', 'Nordestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922706, 'BA', 'Nova Canaã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922730, 'BA', 'Nova Fátima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922755, 'BA', 'Nova Ibiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922805, 'BA', 'Nova Itarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922854, 'BA', 'Nova Redenção');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2922904, 'BA', 'Nova Soure');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923001, 'BA', 'Nova Viçosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923035, 'BA', 'Novo Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923050, 'BA', 'Novo Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923100, 'BA', 'Olindina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923209, 'BA', 'Oliveira dos Brejinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923308, 'BA', 'Ouriçangas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923357, 'BA', 'Ourolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923407, 'BA', 'Palmas de Monte Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923506, 'BA', 'Palmeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923605, 'BA', 'Paramirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923704, 'BA', 'Paratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923803, 'BA', 'Paripiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2923902, 'BA', 'Pau Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924009, 'BA', 'Paulo Afonso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924058, 'BA', 'Pé de Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924108, 'BA', 'Pedrão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924207, 'BA', 'Pedro Alexandre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924306, 'BA', 'Piatã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924405, 'BA', 'Pilão Arcado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924504, 'BA', 'Pindaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924603, 'BA', 'Pindobaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924652, 'BA', 'Pintadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924678, 'BA', 'Piraí do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924702, 'BA', 'Piripá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924801, 'BA', 'Piritiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2924900, 'BA', 'Planaltino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925006, 'BA', 'Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925105, 'BA', 'Poções');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925204, 'BA', 'Pojuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925253, 'BA', 'Ponto Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925303, 'BA', 'Porto Seguro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925402, 'BA', 'Potiraguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925501, 'BA', 'Prado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925600, 'BA', 'Presidente Dutra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925709, 'BA', 'Presidente Jânio Quadros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925758, 'BA', 'Presidente Tancredo Neves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925808, 'BA', 'Queimadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925907, 'BA', 'Quijingue');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925931, 'BA', 'Quixabeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2925956, 'BA', 'Rafael Jambeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926004, 'BA', 'Remanso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926103, 'BA', 'Retirolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926202, 'BA', 'Riachão das Neves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926301, 'BA', 'Riachão do Jacuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926400, 'BA', 'Riacho de Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926509, 'BA', 'Ribeira do Amparo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926608, 'BA', 'Ribeira do Pombal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926657, 'BA', 'Ribeirão do Largo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926707, 'BA', 'Rio de Contas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926806, 'BA', 'Rio do Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2926905, 'BA', 'Rio do Pires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927002, 'BA', 'Rio Real');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927101, 'BA', 'Rodelas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927200, 'BA', 'Ruy Barbosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927309, 'BA', 'Salinas da Margarida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927408, 'BA', 'Salvador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927507, 'BA', 'Santa Bárbara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927606, 'BA', 'Santa Brígida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927705, 'BA', 'Santa Cruz Cabrália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927804, 'BA', 'Santa Cruz da Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2927903, 'BA', 'Santa Inês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928000, 'BA', 'Santaluz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928059, 'BA', 'Santa Luzia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928109, 'BA', 'Santa Maria da Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928208, 'BA', 'Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928307, 'BA', 'Santanópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928406, 'BA', 'Santa Rita de Cássia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928505, 'BA', 'Santa Terezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928604, 'BA', 'Santo Amaro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928703, 'BA', 'Santo Antônio de Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928802, 'BA', 'Santo Estêvão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928901, 'BA', 'São Desidério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2928950, 'BA', 'São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929008, 'BA', 'São Félix');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929057, 'BA', 'São Félix do Coribe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929107, 'BA', 'São Felipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929206, 'BA', 'São Francisco do Conde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929255, 'BA', 'São Gabriel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929305, 'BA', 'São Gonçalo dos Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929354, 'BA', 'São José da Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929370, 'BA', 'São José do Jacuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929404, 'BA', 'São Miguel das Matas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929503, 'BA', 'São Sebastião do Passé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929602, 'BA', 'Sapeaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929701, 'BA', 'Sátiro Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929750, 'BA', 'Saubara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929800, 'BA', 'Saúde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2929909, 'BA', 'Seabra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930006, 'BA', 'Sebastião Laranjeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930105, 'BA', 'Senhor do Bonfim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930154, 'BA', 'Serra do Ramalho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930204, 'BA', 'Sento Sé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930303, 'BA', 'Serra Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930402, 'BA', 'Serra Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930501, 'BA', 'Serrinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930600, 'BA', 'Serrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930709, 'BA', 'Simões Filho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930758, 'BA', 'Sítio do Mato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930766, 'BA', 'Sítio do Quinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930774, 'BA', 'Sobradinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930808, 'BA', 'Souto Soares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2930907, 'BA', 'Tabocas do Brejo Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931004, 'BA', 'Tanhaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931053, 'BA', 'Tanque Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931103, 'BA', 'Tanquinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931202, 'BA', 'Taperoá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931301, 'BA', 'Tapiramutá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931350, 'BA', 'Teixeira de Freitas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931400, 'BA', 'Teodoro Sampaio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931509, 'BA', 'Teofilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931608, 'BA', 'Teolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931707, 'BA', 'Terra Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931806, 'BA', 'Tremedal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2931905, 'BA', 'Tucano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932002, 'BA', 'Uauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932101, 'BA', 'Ubaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932200, 'BA', 'Ubaitaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932309, 'BA', 'Ubatã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932408, 'BA', 'Uibaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932457, 'BA', 'Umburanas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932507, 'BA', 'Una');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932606, 'BA', 'Urandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932705, 'BA', 'Uruçuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932804, 'BA', 'Utinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2932903, 'BA', 'Valença');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933000, 'BA', 'Valente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933059, 'BA', 'Várzea da Roça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933109, 'BA', 'Várzea do Poço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933158, 'BA', 'Várzea Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933174, 'BA', 'Varzedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933208, 'BA', 'Vera Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933257, 'BA', 'Vereda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933307, 'BA', 'Vitória da Conquista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933406, 'BA', 'Wagner');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933455, 'BA', 'Wanderley');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933505, 'BA', 'Wenceslau Guimarães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (2933604, 'BA', 'Xique-Xique');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100104, 'MG', 'Abadia dos Dourados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100203, 'MG', 'Abaeté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100302, 'MG', 'Abre Campo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100401, 'MG', 'Acaiaca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100500, 'MG', 'Açucena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100609, 'MG', 'Água Boa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100708, 'MG', 'Água Comprida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100807, 'MG', 'Aguanil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3100906, 'MG', 'Águas Formosas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101003, 'MG', 'Águas Vermelhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101102, 'MG', 'Aimorés');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101201, 'MG', 'Aiuruoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101300, 'MG', 'Alagoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101409, 'MG', 'Albertina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101508, 'MG', 'Além Paraíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101607, 'MG', 'Alfenas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101631, 'MG', 'Alfredo Vasconcelos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101706, 'MG', 'Almenara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101805, 'MG', 'Alpercata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3101904, 'MG', 'Alpinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102001, 'MG', 'Alterosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102050, 'MG', 'Alto Caparaó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102100, 'MG', 'Alto Rio Doce');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102209, 'MG', 'Alvarenga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102308, 'MG', 'Alvinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102407, 'MG', 'Alvorada de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102506, 'MG', 'Amparo do Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102605, 'MG', 'Andradas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102704, 'MG', 'Cachoeira de Pajeú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102803, 'MG', 'Andrelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102852, 'MG', 'Angelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3102902, 'MG', 'Antônio Carlos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103009, 'MG', 'Antônio Dias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103108, 'MG', 'Antônio Prado de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103207, 'MG', 'Araçaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103306, 'MG', 'Aracitaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103405, 'MG', 'Araçuaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103504, 'MG', 'Araguari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103603, 'MG', 'Arantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103702, 'MG', 'Araponga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103751, 'MG', 'Araporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103801, 'MG', 'Arapuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3103900, 'MG', 'Araújos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104007, 'MG', 'Araxá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104106, 'MG', 'Arceburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104205, 'MG', 'Arcos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104304, 'MG', 'Areado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104403, 'MG', 'Argirita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104452, 'MG', 'Aricanduva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104502, 'MG', 'Arinos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104601, 'MG', 'Astolfo Dutra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104700, 'MG', 'Ataléia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104809, 'MG', 'Augusto de Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3104908, 'MG', 'Baependi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105004, 'MG', 'Baldim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105103, 'MG', 'Bambuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105202, 'MG', 'Bandeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105301, 'MG', 'Bandeira do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105400, 'MG', 'Barão de Cocais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105509, 'MG', 'Barão do Monte Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105608, 'MG', 'Barbacena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105707, 'MG', 'Barra Longa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3105905, 'MG', 'Barroso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106002, 'MG', 'Bela Vista de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106101, 'MG', 'Belmiro Braga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106200, 'MG', 'Belo Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106309, 'MG', 'Belo Oriente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106408, 'MG', 'Belo Vale');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106507, 'MG', 'Berilo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106606, 'MG', 'Bertópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106655, 'MG', 'Berizal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106705, 'MG', 'Betim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106804, 'MG', 'Bias Fortes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3106903, 'MG', 'Bicas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107000, 'MG', 'Biquinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107109, 'MG', 'Boa Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107208, 'MG', 'Bocaina de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107307, 'MG', 'Bocaiúva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107406, 'MG', 'Bom Despacho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107505, 'MG', 'Bom Jardim de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107604, 'MG', 'Bom Jesus da Penha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107703, 'MG', 'Bom Jesus do Amparo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107802, 'MG', 'Bom Jesus do Galho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3107901, 'MG', 'Bom Repouso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108008, 'MG', 'Bom Sucesso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108107, 'MG', 'Bonfim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108206, 'MG', 'Bonfinópolis de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108255, 'MG', 'Bonito de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108305, 'MG', 'Borda da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108404, 'MG', 'Botelhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108503, 'MG', 'Botumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108552, 'MG', 'Brasilândia de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108602, 'MG', 'Brasília de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108701, 'MG', 'Brás Pires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108800, 'MG', 'Braúnas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3108909, 'MG', 'Brazópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109006, 'MG', 'Brumadinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109105, 'MG', 'Bueno Brandão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109204, 'MG', 'Buenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109253, 'MG', 'Bugre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109303, 'MG', 'Buritis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109402, 'MG', 'Buritizeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109451, 'MG', 'Cabeceira Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109501, 'MG', 'Cabo Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109600, 'MG', 'Cachoeira da Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109709, 'MG', 'Cachoeira de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109808, 'MG', 'Cachoeira Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3109907, 'MG', 'Caetanópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110004, 'MG', 'Caeté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110103, 'MG', 'Caiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110202, 'MG', 'Cajuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110301, 'MG', 'Caldas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110400, 'MG', 'Camacho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110509, 'MG', 'Camanducaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110608, 'MG', 'Cambuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110707, 'MG', 'Cambuquira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110806, 'MG', 'Campanário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3110905, 'MG', 'Campanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111002, 'MG', 'Campestre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111101, 'MG', 'Campina Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111150, 'MG', 'Campo Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111200, 'MG', 'Campo Belo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111309, 'MG', 'Campo do Meio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111408, 'MG', 'Campo Florido');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111507, 'MG', 'Campos Altos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111606, 'MG', 'Campos Gerais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111705, 'MG', 'Canaã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111804, 'MG', 'Canápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3111903, 'MG', 'Cana Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112000, 'MG', 'Candeias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112059, 'MG', 'Cantagalo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112109, 'MG', 'Caparaó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112208, 'MG', 'Capela Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112307, 'MG', 'Capelinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112406, 'MG', 'Capetinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112505, 'MG', 'Capim Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112604, 'MG', 'Capinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112653, 'MG', 'Capitão Andrade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112703, 'MG', 'Capitão Enéas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112802, 'MG', 'Capitólio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3112901, 'MG', 'Caputira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113008, 'MG', 'Caraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113107, 'MG', 'Caranaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113206, 'MG', 'Carandaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113305, 'MG', 'Carangola');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113404, 'MG', 'Caratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113503, 'MG', 'Carbonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113602, 'MG', 'Careaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113701, 'MG', 'Carlos Chagas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113800, 'MG', 'Carmésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3113909, 'MG', 'Carmo da Cachoeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114006, 'MG', 'Carmo da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114105, 'MG', 'Carmo de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114204, 'MG', 'Carmo do Cajuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114303, 'MG', 'Carmo do Paranaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114402, 'MG', 'Carmo do Rio Claro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114501, 'MG', 'Carmópolis de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114550, 'MG', 'Carneirinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114600, 'MG', 'Carrancas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114709, 'MG', 'Carvalhópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114808, 'MG', 'Carvalhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3114907, 'MG', 'Casa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115003, 'MG', 'Cascalho Rico');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115102, 'MG', 'Cássia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115201, 'MG', 'Conceição da Barra de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115300, 'MG', 'Cataguases');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115359, 'MG', 'Catas Altas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115409, 'MG', 'Catas Altas da Noruega');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115458, 'MG', 'Catuji');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115474, 'MG', 'Catuti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115508, 'MG', 'Caxambu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115607, 'MG', 'Cedro do Abaeté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115706, 'MG', 'Central de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115805, 'MG', 'Centralina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3115904, 'MG', 'Chácara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116001, 'MG', 'Chalé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116100, 'MG', 'Chapada do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116159, 'MG', 'Chapada Gaúcha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116209, 'MG', 'Chiador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116308, 'MG', 'Cipotânea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116407, 'MG', 'Claraval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116506, 'MG', 'Claro dos Poções');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116605, 'MG', 'Cláudio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116704, 'MG', 'Coimbra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116803, 'MG', 'Coluna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3116902, 'MG', 'Comendador Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117009, 'MG', 'Comercinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117108, 'MG', 'Conceição da Aparecida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117207, 'MG', 'Conceição das Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117306, 'MG', 'Conceição das Alagoas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117405, 'MG', 'Conceição de Ipanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117504, 'MG', 'Conceição do Mato Dentro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117603, 'MG', 'Conceição do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117702, 'MG', 'Conceição do Rio Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117801, 'MG', 'Conceição dos Ouros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117836, 'MG', 'Cônego Marinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117876, 'MG', 'Confins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3117900, 'MG', 'Congonhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118007, 'MG', 'Congonhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118106, 'MG', 'Congonhas do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118205, 'MG', 'Conquista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118304, 'MG', 'Conselheiro Lafaiete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118403, 'MG', 'Conselheiro Pena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118502, 'MG', 'Consolação');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118601, 'MG', 'Contagem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118700, 'MG', 'Coqueiral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118809, 'MG', 'Coração de Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3118908, 'MG', 'Cordisburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119005, 'MG', 'Cordislândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119104, 'MG', 'Corinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119203, 'MG', 'Coroaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119302, 'MG', 'Coromandel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119401, 'MG', 'Coronel Fabriciano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119500, 'MG', 'Coronel Murta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119609, 'MG', 'Coronel Pacheco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119708, 'MG', 'Coronel Xavier Chaves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119807, 'MG', 'Córrego Danta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119906, 'MG', 'Córrego do Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3119955, 'MG', 'Córrego Fundo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120003, 'MG', 'Córrego Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120102, 'MG', 'Couto de Magalhães de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120151, 'MG', 'Crisólita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120201, 'MG', 'Cristais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120300, 'MG', 'Cristália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120409, 'MG', 'Cristiano Otoni');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120508, 'MG', 'Cristina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120607, 'MG', 'Crucilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120706, 'MG', 'Cruzeiro da Fortaleza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120805, 'MG', 'Cruzília');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120839, 'MG', 'Cuparaque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120870, 'MG', 'Curral de Dentro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3120904, 'MG', 'Curvelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121001, 'MG', 'Datas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121100, 'MG', 'Delfim Moreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121209, 'MG', 'Delfinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121258, 'MG', 'Delta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121308, 'MG', 'Descoberto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121407, 'MG', 'Desterro de Entre Rios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121506, 'MG', 'Desterro do Melo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121605, 'MG', 'Diamantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121704, 'MG', 'Diogo de Vasconcelos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121803, 'MG', 'Dionísio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3121902, 'MG', 'Divinésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122009, 'MG', 'Divino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122108, 'MG', 'Divino das Laranjeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122207, 'MG', 'Divinolândia de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122306, 'MG', 'Divinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122355, 'MG', 'Divisa Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122405, 'MG', 'Divisa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122454, 'MG', 'Divisópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122470, 'MG', 'Dom Bosco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122504, 'MG', 'Dom Cavati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122603, 'MG', 'Dom Joaquim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122702, 'MG', 'Dom Silvério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122801, 'MG', 'Dom Viçoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3122900, 'MG', 'Dona Euzébia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123007, 'MG', 'Dores de Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123106, 'MG', 'Dores de Guanhães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123205, 'MG', 'Dores do Indaiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123304, 'MG', 'Dores do Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123403, 'MG', 'Doresópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123502, 'MG', 'Douradoquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123528, 'MG', 'Durandé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123601, 'MG', 'Elói Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123700, 'MG', 'Engenheiro Caldas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123809, 'MG', 'Engenheiro Navarro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123858, 'MG', 'Entre Folhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3123908, 'MG', 'Entre Rios de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124005, 'MG', 'Ervália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124104, 'MG', 'Esmeraldas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124203, 'MG', 'Espera Feliz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124302, 'MG', 'Espinosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124401, 'MG', 'Espírito Santo do Dourado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124500, 'MG', 'Estiva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124609, 'MG', 'Estrela Dalva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124708, 'MG', 'Estrela do Indaiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124807, 'MG', 'Estrela do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3124906, 'MG', 'Eugenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125002, 'MG', 'Ewbank da Câmara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125101, 'MG', 'Extrema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125200, 'MG', 'Fama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125309, 'MG', 'Faria Lemos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125408, 'MG', 'Felício dos Santos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125507, 'MG', 'São Gonçalo do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125606, 'MG', 'Felisburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125705, 'MG', 'Felixlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125804, 'MG', 'Fernandes Tourinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125903, 'MG', 'Ferros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3125952, 'MG', 'Fervedouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126000, 'MG', 'Florestal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126109, 'MG', 'Formiga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126208, 'MG', 'Formoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126307, 'MG', 'Fortaleza de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126406, 'MG', 'Fortuna de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126505, 'MG', 'Francisco Badaró');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126604, 'MG', 'Francisco Dumont');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126703, 'MG', 'Francisco Sá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126752, 'MG', 'Franciscópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126802, 'MG', 'Frei Gaspar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126901, 'MG', 'Frei Inocêncio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3126950, 'MG', 'Frei Lagonegro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127008, 'MG', 'Fronteira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127057, 'MG', 'Fronteira dos Vales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127073, 'MG', 'Fruta de Leite');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127107, 'MG', 'Frutal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127206, 'MG', 'Funilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127305, 'MG', 'Galiléia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127339, 'MG', 'Gameleiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127354, 'MG', 'Glaucilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127370, 'MG', 'Goiabeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127388, 'MG', 'Goianá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127404, 'MG', 'Gonçalves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127503, 'MG', 'Gonzaga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127602, 'MG', 'Gouveia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127701, 'MG', 'Governador Valadares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127800, 'MG', 'Grão Mogol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3127909, 'MG', 'Grupiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128006, 'MG', 'Guanhães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128105, 'MG', 'Guapé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128204, 'MG', 'Guaraciaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128253, 'MG', 'Guaraciama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128303, 'MG', 'Guaranésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128402, 'MG', 'Guarani');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128501, 'MG', 'Guarará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128600, 'MG', 'Guarda-Mor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128709, 'MG', 'Guaxupé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128808, 'MG', 'Guidoval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3128907, 'MG', 'Guimarânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129004, 'MG', 'Guiricema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129103, 'MG', 'Gurinhatã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129202, 'MG', 'Heliodora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129301, 'MG', 'Iapu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129400, 'MG', 'Ibertioga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129509, 'MG', 'Ibiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129608, 'MG', 'Ibiaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129657, 'MG', 'Ibiracatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129707, 'MG', 'Ibiraci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129806, 'MG', 'Ibirité');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3129905, 'MG', 'Ibitiúra de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130002, 'MG', 'Ibituruna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130051, 'MG', 'Icaraí de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130101, 'MG', 'Igarapé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130200, 'MG', 'Igaratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130309, 'MG', 'Iguatama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130408, 'MG', 'Ijaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130507, 'MG', 'Ilicínea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130556, 'MG', 'Imbé de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130606, 'MG', 'Inconfidentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130655, 'MG', 'Indaiabira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130705, 'MG', 'Indianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130804, 'MG', 'Ingaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3130903, 'MG', 'Inhapim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131000, 'MG', 'Inhaúma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131109, 'MG', 'Inimutaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131158, 'MG', 'Ipaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131208, 'MG', 'Ipanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131307, 'MG', 'Ipatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131406, 'MG', 'Ipiaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131505, 'MG', 'Ipuiúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131604, 'MG', 'Iraí de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131703, 'MG', 'Itabira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131802, 'MG', 'Itabirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3131901, 'MG', 'Itabirito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132008, 'MG', 'Itacambira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132107, 'MG', 'Itacarambi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132206, 'MG', 'Itaguara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132305, 'MG', 'Itaipé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132404, 'MG', 'Itajubá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132503, 'MG', 'Itamarandiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132602, 'MG', 'Itamarati de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132701, 'MG', 'Itambacuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132800, 'MG', 'Itambé do Mato Dentro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3132909, 'MG', 'Itamogi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133006, 'MG', 'Itamonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133105, 'MG', 'Itanhandu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133204, 'MG', 'Itanhomi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133303, 'MG', 'Itaobim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133402, 'MG', 'Itapagipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133501, 'MG', 'Itapecerica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133600, 'MG', 'Itapeva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133709, 'MG', 'Itatiaiuçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133758, 'MG', 'Itaú de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133808, 'MG', 'Itaúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3133907, 'MG', 'Itaverava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134004, 'MG', 'Itinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134103, 'MG', 'Itueta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134202, 'MG', 'Ituiutaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134301, 'MG', 'Itumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134400, 'MG', 'Iturama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134509, 'MG', 'Itutinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134608, 'MG', 'Jaboticatubas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134707, 'MG', 'Jacinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134806, 'MG', 'Jacuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3134905, 'MG', 'Jacutinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135001, 'MG', 'Jaguaraçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135050, 'MG', 'Jaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135076, 'MG', 'Jampruca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135100, 'MG', 'Janaúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135209, 'MG', 'Januária');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135308, 'MG', 'Japaraíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135357, 'MG', 'Japonvar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135407, 'MG', 'Jeceaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135456, 'MG', 'Jenipapo de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135506, 'MG', 'Jequeri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135605, 'MG', 'Jequitaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135704, 'MG', 'Jequitibá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135803, 'MG', 'Jequitinhonha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3135902, 'MG', 'Jesuânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136009, 'MG', 'Joaíma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136108, 'MG', 'Joanésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136207, 'MG', 'João Monlevade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136306, 'MG', 'João Pinheiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136405, 'MG', 'Joaquim Felício');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136504, 'MG', 'Jordânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136520, 'MG', 'José Gonçalves de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136553, 'MG', 'José Raydan');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136579, 'MG', 'Josenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136603, 'MG', 'Nova União');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136652, 'MG', 'Juatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136702, 'MG', 'Juiz de Fora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136801, 'MG', 'Juramento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136900, 'MG', 'Juruaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3136959, 'MG', 'Juvenília');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137007, 'MG', 'Ladainha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137106, 'MG', 'Lagamar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137205, 'MG', 'Lagoa da Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137304, 'MG', 'Lagoa dos Patos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137403, 'MG', 'Lagoa Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137502, 'MG', 'Lagoa Formosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137536, 'MG', 'Lagoa Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137601, 'MG', 'Lagoa Santa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137700, 'MG', 'Lajinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137809, 'MG', 'Lambari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3137908, 'MG', 'Lamim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138005, 'MG', 'Laranjal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138104, 'MG', 'Lassance');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138203, 'MG', 'Lavras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138302, 'MG', 'Leandro Ferreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138351, 'MG', 'Leme do Prado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138401, 'MG', 'Leopoldina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138500, 'MG', 'Liberdade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138609, 'MG', 'Lima Duarte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138625, 'MG', 'Limeira do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138658, 'MG', 'Lontra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138674, 'MG', 'Luisburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138682, 'MG', 'Luislândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138708, 'MG', 'Luminárias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138807, 'MG', 'Luz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3138906, 'MG', 'Machacalis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139003, 'MG', 'Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139102, 'MG', 'Madre de Deus de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139201, 'MG', 'Malacacheta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139250, 'MG', 'Mamonas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139300, 'MG', 'Manga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139409, 'MG', 'Manhuaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139508, 'MG', 'Manhumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139607, 'MG', 'Mantena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139706, 'MG', 'Maravilhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139805, 'MG', 'Mar de Espanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3139904, 'MG', 'Maria da Fé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140001, 'MG', 'Mariana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140100, 'MG', 'Marilac');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140159, 'MG', 'Mário Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140209, 'MG', 'Maripá de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140308, 'MG', 'Marliéria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140407, 'MG', 'Marmelópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140506, 'MG', 'Martinho Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140530, 'MG', 'Martins Soares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140555, 'MG', 'Mata Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140605, 'MG', 'Materlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140704, 'MG', 'Mateus Leme');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140803, 'MG', 'Matias Barbosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140852, 'MG', 'Matias Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3140902, 'MG', 'Matipó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141009, 'MG', 'Mato Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141108, 'MG', 'Matozinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141207, 'MG', 'Matutina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141306, 'MG', 'Medeiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141405, 'MG', 'Medina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141504, 'MG', 'Mendes Pimentel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141603, 'MG', 'Mercês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141702, 'MG', 'Mesquita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141801, 'MG', 'Minas Novas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3141900, 'MG', 'Minduri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142007, 'MG', 'Mirabela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142106, 'MG', 'Miradouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142205, 'MG', 'Miraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142254, 'MG', 'Miravânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142304, 'MG', 'Moeda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142403, 'MG', 'Moema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142502, 'MG', 'Monjolos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142601, 'MG', 'Monsenhor Paulo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142700, 'MG', 'Montalvânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142809, 'MG', 'Monte Alegre de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3142908, 'MG', 'Monte Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143005, 'MG', 'Monte Belo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143104, 'MG', 'Monte Carmelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143153, 'MG', 'Monte Formoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143203, 'MG', 'Monte Santo de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143302, 'MG', 'Montes Claros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143401, 'MG', 'Monte Sião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143450, 'MG', 'Montezuma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143500, 'MG', 'Morada Nova de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143609, 'MG', 'Morro da Garça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143708, 'MG', 'Morro do Pilar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143807, 'MG', 'Munhoz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3143906, 'MG', 'Muriaé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144003, 'MG', 'Mutum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144102, 'MG', 'Muzambinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144201, 'MG', 'Nacip Raydan');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144300, 'MG', 'Nanuque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144359, 'MG', 'Naque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144375, 'MG', 'Natalândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144409, 'MG', 'Natércia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144508, 'MG', 'Nazareno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144607, 'MG', 'Nepomuceno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144656, 'MG', 'Ninheira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144672, 'MG', 'Nova Belém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144706, 'MG', 'Nova Era');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144805, 'MG', 'Nova Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3144904, 'MG', 'Nova Módica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145000, 'MG', 'Nova Ponte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145059, 'MG', 'Nova Porteirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145109, 'MG', 'Nova Resende');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145208, 'MG', 'Nova Serrana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145307, 'MG', 'Novo Cruzeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145356, 'MG', 'Novo Oriente de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145372, 'MG', 'Novorizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145406, 'MG', 'Olaria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145455, 'MG', 'Olhos-d''Água');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145505, 'MG', 'Olímpio Noronha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145604, 'MG', 'Oliveira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145703, 'MG', 'Oliveira Fortes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145802, 'MG', 'Onça de Pitangui');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145851, 'MG', 'Oratórios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145877, 'MG', 'Orizânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3145901, 'MG', 'Ouro Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146008, 'MG', 'Ouro Fino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146107, 'MG', 'Ouro Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146206, 'MG', 'Ouro Verde de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146255, 'MG', 'Padre Carvalho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146305, 'MG', 'Padre Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146404, 'MG', 'Paineiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146503, 'MG', 'Pains');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146552, 'MG', 'Pai Pedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146602, 'MG', 'Paiva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146701, 'MG', 'Palma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146750, 'MG', 'Palmópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3146909, 'MG', 'Papagaios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147006, 'MG', 'Paracatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147105, 'MG', 'Pará de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147204, 'MG', 'Paraguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147303, 'MG', 'Paraisópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147402, 'MG', 'Paraopeba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147501, 'MG', 'Passabém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147600, 'MG', 'Passa Quatro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147709, 'MG', 'Passa Tempo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147808, 'MG', 'Passa Vinte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147907, 'MG', 'Passos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3147956, 'MG', 'Patis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148004, 'MG', 'Patos de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148103, 'MG', 'Patrocínio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148202, 'MG', 'Patrocínio do Muriaé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148301, 'MG', 'Paula Cândido');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148400, 'MG', 'Paulistas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148509, 'MG', 'Pavão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148608, 'MG', 'Peçanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148707, 'MG', 'Pedra Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148756, 'MG', 'Pedra Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148806, 'MG', 'Pedra do Anta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3148905, 'MG', 'Pedra do Indaiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149002, 'MG', 'Pedra Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149101, 'MG', 'Pedralva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149150, 'MG', 'Pedras de Maria da Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149200, 'MG', 'Pedrinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149309, 'MG', 'Pedro Leopoldo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149408, 'MG', 'Pedro Teixeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149507, 'MG', 'Pequeri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149606, 'MG', 'Pequi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149705, 'MG', 'Perdigão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149804, 'MG', 'Perdizes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149903, 'MG', 'Perdões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3149952, 'MG', 'Periquito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150000, 'MG', 'Pescador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150109, 'MG', 'Piau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150158, 'MG', 'Piedade de Caratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150208, 'MG', 'Piedade de Ponte Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150307, 'MG', 'Piedade do Rio Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150406, 'MG', 'Piedade dos Gerais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150505, 'MG', 'Pimenta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150539, 'MG', 'Pingo-d''Água');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150570, 'MG', 'Pintópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150604, 'MG', 'Piracema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150703, 'MG', 'Pirajuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150802, 'MG', 'Piranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3150901, 'MG', 'Piranguçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151008, 'MG', 'Piranguinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151107, 'MG', 'Pirapetinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151206, 'MG', 'Pirapora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151305, 'MG', 'Piraúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151404, 'MG', 'Pitangui');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151503, 'MG', 'Piumhi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151602, 'MG', 'Planura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151701, 'MG', 'Poço Fundo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151800, 'MG', 'Poços de Caldas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3151909, 'MG', 'Pocrane');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152006, 'MG', 'Pompéu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152105, 'MG', 'Ponte Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152131, 'MG', 'Ponto Chique');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152170, 'MG', 'Ponto dos Volantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152204, 'MG', 'Porteirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152303, 'MG', 'Porto Firme');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152402, 'MG', 'Poté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152501, 'MG', 'Pouso Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152600, 'MG', 'Pouso Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152709, 'MG', 'Prados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152808, 'MG', 'Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3152907, 'MG', 'Pratápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153004, 'MG', 'Pratinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153103, 'MG', 'Presidente Bernardes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153202, 'MG', 'Presidente Juscelino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153301, 'MG', 'Presidente Kubitschek');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153400, 'MG', 'Presidente Olegário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153509, 'MG', 'Alto Jequitibá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153608, 'MG', 'Prudente de Morais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153707, 'MG', 'Quartel Geral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153806, 'MG', 'Queluzito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3153905, 'MG', 'Raposos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154002, 'MG', 'Raul Soares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154101, 'MG', 'Recreio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154150, 'MG', 'Reduto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154200, 'MG', 'Resende Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154309, 'MG', 'Resplendor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154408, 'MG', 'Ressaquinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154457, 'MG', 'Riachinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154507, 'MG', 'Riacho dos Machados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154606, 'MG', 'Ribeirão das Neves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154705, 'MG', 'Ribeirão Vermelho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154804, 'MG', 'Rio Acima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3154903, 'MG', 'Rio Casca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155009, 'MG', 'Rio Doce');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155108, 'MG', 'Rio do Prado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155207, 'MG', 'Rio Espera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155306, 'MG', 'Rio Manso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155405, 'MG', 'Rio Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155504, 'MG', 'Rio Paranaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155603, 'MG', 'Rio Pardo de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155702, 'MG', 'Rio Piracicaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155801, 'MG', 'Rio Pomba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3155900, 'MG', 'Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156007, 'MG', 'Rio Vermelho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156106, 'MG', 'Ritápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156205, 'MG', 'Rochedo de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156304, 'MG', 'Rodeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156403, 'MG', 'Romaria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156452, 'MG', 'Rosário da Limeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156502, 'MG', 'Rubelita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156601, 'MG', 'Rubim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156700, 'MG', 'Sabará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156809, 'MG', 'Sabinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3156908, 'MG', 'Sacramento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157005, 'MG', 'Salinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157104, 'MG', 'Salto da Divisa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157203, 'MG', 'Santa Bárbara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157252, 'MG', 'Santa Bárbara do Leste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157278, 'MG', 'Santa Bárbara do Monte Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157302, 'MG', 'Santa Bárbara do Tugúrio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157336, 'MG', 'Santa Cruz de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157377, 'MG', 'Santa Cruz de Salinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157401, 'MG', 'Santa Cruz do Escalvado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157500, 'MG', 'Santa Efigênia de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157609, 'MG', 'Santa Fé de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157658, 'MG', 'Santa Helena de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157708, 'MG', 'Santa Juliana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157807, 'MG', 'Santa Luzia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3157906, 'MG', 'Santa Margarida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158003, 'MG', 'Santa Maria de Itabira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158102, 'MG', 'Santa Maria do Salto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158201, 'MG', 'Santa Maria do Suaçuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158300, 'MG', 'Santana da Vargem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158409, 'MG', 'Santana de Cataguases');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158508, 'MG', 'Santana de Pirapama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158607, 'MG', 'Santana do Deserto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158706, 'MG', 'Santana do Garambéu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158805, 'MG', 'Santana do Jacaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158904, 'MG', 'Santana do Manhuaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3158953, 'MG', 'Santana do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159001, 'MG', 'Santana do Riacho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159100, 'MG', 'Santana dos Montes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159209, 'MG', 'Santa Rita de Caldas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159308, 'MG', 'Santa Rita de Jacutinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159357, 'MG', 'Santa Rita de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159407, 'MG', 'Santa Rita de Ibitipoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159506, 'MG', 'Santa Rita do Itueto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159605, 'MG', 'Santa Rita do Sapucaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159704, 'MG', 'Santa Rosa da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159803, 'MG', 'Santa Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3159902, 'MG', 'Santo Antônio do Amparo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160009, 'MG', 'Santo Antônio do Aventureiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160108, 'MG', 'Santo Antônio do Grama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160207, 'MG', 'Santo Antônio do Itambé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160306, 'MG', 'Santo Antônio do Jacinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160405, 'MG', 'Santo Antônio do Monte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160454, 'MG', 'Santo Antônio do Retiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160504, 'MG', 'Santo Antônio do Rio Abaixo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160603, 'MG', 'Santo Hipólito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160702, 'MG', 'Santos Dumont');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160801, 'MG', 'São Bento Abade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160900, 'MG', 'São Brás do Suaçuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3160959, 'MG', 'São Domingos das Dores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161007, 'MG', 'São Domingos do Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161056, 'MG', 'São Félix de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161106, 'MG', 'São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161205, 'MG', 'São Francisco de Paula');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161304, 'MG', 'São Francisco de Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161403, 'MG', 'São Francisco do Glória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161502, 'MG', 'São Geraldo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161601, 'MG', 'São Geraldo da Piedade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161650, 'MG', 'São Geraldo do Baixio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161700, 'MG', 'São Gonçalo do Abaeté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161809, 'MG', 'São Gonçalo do Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3161908, 'MG', 'São Gonçalo do Rio Abaixo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162005, 'MG', 'São Gonçalo do Sapucaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162104, 'MG', 'São Gotardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162203, 'MG', 'São João Batista do Glória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162252, 'MG', 'São João da Lagoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162302, 'MG', 'São João da Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162401, 'MG', 'São João da Ponte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162450, 'MG', 'São João das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162500, 'MG', 'São João del Rei');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162559, 'MG', 'São João do Manhuaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162575, 'MG', 'São João do Manteninha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162609, 'MG', 'São João do Oriente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162658, 'MG', 'São João do Pacuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162708, 'MG', 'São João do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162807, 'MG', 'São João Evangelista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162906, 'MG', 'São João Nepomuceno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162922, 'MG', 'São Joaquim de Bicas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162948, 'MG', 'São José da Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3162955, 'MG', 'São José da Lapa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163003, 'MG', 'São José da Safira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163102, 'MG', 'São José da Varginha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163201, 'MG', 'São José do Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163300, 'MG', 'São José do Divino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163409, 'MG', 'São José do Goiabal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163508, 'MG', 'São José do Jacuri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163607, 'MG', 'São José do Mantimento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163706, 'MG', 'São Lourenço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163805, 'MG', 'São Miguel do Anta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3163904, 'MG', 'São Pedro da União');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164001, 'MG', 'São Pedro dos Ferros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164100, 'MG', 'São Pedro do Suaçuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164209, 'MG', 'São Romão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164308, 'MG', 'São Roque de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164407, 'MG', 'São Sebastião da Bela Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164431, 'MG', 'São Sebastião da Vargem Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164472, 'MG', 'São Sebastião do Anta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164506, 'MG', 'São Sebastião do Maranhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164605, 'MG', 'São Sebastião do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164704, 'MG', 'São Sebastião do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164803, 'MG', 'São Sebastião do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3164902, 'MG', 'São Sebastião do Rio Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165008, 'MG', 'São Tiago');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165107, 'MG', 'São Tomás de Aquino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165206, 'MG', 'São Tomé das Letras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165305, 'MG', 'São Vicente de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165404, 'MG', 'Sapucaí-Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165503, 'MG', 'Sardoá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165537, 'MG', 'Sarzedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165552, 'MG', 'Setubinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165560, 'MG', 'Sem-Peixe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165578, 'MG', 'Senador Amaral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165602, 'MG', 'Senador Cortes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165701, 'MG', 'Senador Firmino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165800, 'MG', 'Senador José Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3165909, 'MG', 'Senador Modestino Gonçalves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166006, 'MG', 'Senhora de Oliveira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166105, 'MG', 'Senhora do Porto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166204, 'MG', 'Senhora dos Remédios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166303, 'MG', 'Sericita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166402, 'MG', 'Seritinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166501, 'MG', 'Serra Azul de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166600, 'MG', 'Serra da Saudade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166709, 'MG', 'Serra dos Aimorés');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166808, 'MG', 'Serra do Salitre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166907, 'MG', 'Serrania');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3166956, 'MG', 'Serranópolis de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167004, 'MG', 'Serranos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167103, 'MG', 'Serro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167202, 'MG', 'Sete Lagoas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167301, 'MG', 'Silveirânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167400, 'MG', 'Silvianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167509, 'MG', 'Simão Pereira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167608, 'MG', 'Simonésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167707, 'MG', 'Sobrália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167806, 'MG', 'Soledade de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3167905, 'MG', 'Tabuleiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168002, 'MG', 'Taiobeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168051, 'MG', 'Taparuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168101, 'MG', 'Tapira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168200, 'MG', 'Tapiraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168309, 'MG', 'Taquaraçu de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168408, 'MG', 'Tarumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168507, 'MG', 'Teixeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168606, 'MG', 'Teófilo Otoni');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168705, 'MG', 'Timóteo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168804, 'MG', 'Tiradentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3168903, 'MG', 'Tiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169000, 'MG', 'Tocantins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169059, 'MG', 'Tocos do Moji');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169109, 'MG', 'Toledo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169208, 'MG', 'Tombos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169307, 'MG', 'Três Corações');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169356, 'MG', 'Três Marias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169406, 'MG', 'Três Pontas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169505, 'MG', 'Tumiritinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169604, 'MG', 'Tupaciguara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169703, 'MG', 'Turmalina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169802, 'MG', 'Turvolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3169901, 'MG', 'Ubá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170008, 'MG', 'Ubaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170057, 'MG', 'Ubaporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170107, 'MG', 'Uberaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170206, 'MG', 'Uberlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170305, 'MG', 'Umburatiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170404, 'MG', 'Unaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170438, 'MG', 'União de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170479, 'MG', 'Uruana de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170503, 'MG', 'Urucânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170529, 'MG', 'Urucuia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170578, 'MG', 'Vargem Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170602, 'MG', 'Vargem Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170651, 'MG', 'Vargem Grande do Rio Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170701, 'MG', 'Varginha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170750, 'MG', 'Varjão de Minas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170800, 'MG', 'Várzea da Palma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3170909, 'MG', 'Varzelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171006, 'MG', 'Vazante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171030, 'MG', 'Verdelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171071, 'MG', 'Veredinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171105, 'MG', 'Veríssimo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171154, 'MG', 'Vermelho Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171204, 'MG', 'Vespasiano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171303, 'MG', 'Viçosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171402, 'MG', 'Vieiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171501, 'MG', 'Mathias Lobato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171600, 'MG', 'Virgem da Lapa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171709, 'MG', 'Virgínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171808, 'MG', 'Virginópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3171907, 'MG', 'Virgolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3172004, 'MG', 'Visconde do Rio Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3172103, 'MG', 'Volta Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3172202, 'MG', 'Wenceslau Braz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200102, 'ES', 'Afonso Cláudio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200136, 'ES', 'Águia Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200169, 'ES', 'Água Doce do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200201, 'ES', 'Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200300, 'ES', 'Alfredo Chaves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200359, 'ES', 'Alto Rio Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200409, 'ES', 'Anchieta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200508, 'ES', 'Apiacá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200607, 'ES', 'Aracruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200706, 'ES', 'Atílio Vivácqua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200805, 'ES', 'Baixo Guandu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3200904, 'ES', 'Barra de São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201001, 'ES', 'Boa Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201100, 'ES', 'Bom Jesus do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201159, 'ES', 'Brejetuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201209, 'ES', 'Cachoeiro de Itapemirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201308, 'ES', 'Cariacica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201407, 'ES', 'Castelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201506, 'ES', 'Colatina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201605, 'ES', 'Conceição da Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201704, 'ES', 'Conceição do Castelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201803, 'ES', 'Divino de São Lourenço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3201902, 'ES', 'Domingos Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202009, 'ES', 'Dores do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202108, 'ES', 'Ecoporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202207, 'ES', 'Fundão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202256, 'ES', 'Governador Lindenberg');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202306, 'ES', 'Guaçuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202405, 'ES', 'Guarapari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202454, 'ES', 'Ibatiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202504, 'ES', 'Ibiraçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202553, 'ES', 'Ibitirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202603, 'ES', 'Iconha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202652, 'ES', 'Irupi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202702, 'ES', 'Itaguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202801, 'ES', 'Itapemirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3202900, 'ES', 'Itarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203007, 'ES', 'Iúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203056, 'ES', 'Jaguaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203106, 'ES', 'Jerônimo Monteiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203130, 'ES', 'João Neiva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203163, 'ES', 'Laranja da Terra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203205, 'ES', 'Linhares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203304, 'ES', 'Mantenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203320, 'ES', 'Marataízes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203346, 'ES', 'Marechal Floriano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203353, 'ES', 'Marilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203403, 'ES', 'Mimoso do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203502, 'ES', 'Montanha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203601, 'ES', 'Mucurici');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203700, 'ES', 'Muniz Freire');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203809, 'ES', 'Muqui');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3203908, 'ES', 'Nova Venécia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204005, 'ES', 'Pancas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204054, 'ES', 'Pedro Canário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204104, 'ES', 'Pinheiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204203, 'ES', 'Piúma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204252, 'ES', 'Ponto Belo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204302, 'ES', 'Presidente Kennedy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204351, 'ES', 'Rio Bananal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204401, 'ES', 'Rio Novo do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204500, 'ES', 'Santa Leopoldina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204559, 'ES', 'Santa Maria de Jetibá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204609, 'ES', 'Santa Teresa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204658, 'ES', 'São Domingos do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204708, 'ES', 'São Gabriel da Palha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204807, 'ES', 'São José do Calçado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204906, 'ES', 'São Mateus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3204955, 'ES', 'São Roque do Canaã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205002, 'ES', 'Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205010, 'ES', 'Sooretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205036, 'ES', 'Vargem Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205069, 'ES', 'Venda Nova do Imigrante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205101, 'ES', 'Viana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205150, 'ES', 'Vila Pavão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205176, 'ES', 'Vila Valério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205200, 'ES', 'Vila Velha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3205309, 'ES', 'Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300100, 'RJ', 'Angra dos Reis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300159, 'RJ', 'Aperibé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300209, 'RJ', 'Araruama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300225, 'RJ', 'Areal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300233, 'RJ', 'Armação dos Búzios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300258, 'RJ', 'Arraial do Cabo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300308, 'RJ', 'Barra do Piraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300407, 'RJ', 'Barra Mansa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300456, 'RJ', 'Belford Roxo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300506, 'RJ', 'Bom Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300605, 'RJ', 'Bom Jesus do Itabapoana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300704, 'RJ', 'Cabo Frio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300803, 'RJ', 'Cachoeiras de Macacu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300902, 'RJ', 'Cambuci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300936, 'RJ', 'Carapebus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3300951, 'RJ', 'Comendador Levy Gasparian');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301009, 'RJ', 'Campos dos Goytacazes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301108, 'RJ', 'Cantagalo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301157, 'RJ', 'Cardoso Moreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301207, 'RJ', 'Carmo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301306, 'RJ', 'Casimiro de Abreu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301405, 'RJ', 'Conceição de Macabu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301504, 'RJ', 'Cordeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301603, 'RJ', 'Duas Barras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301702, 'RJ', 'Duque de Caxias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301801, 'RJ', 'Engenheiro Paulo de Frontin');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301850, 'RJ', 'Guapimirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301876, 'RJ', 'Iguaba Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3301900, 'RJ', 'Itaboraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302007, 'RJ', 'Itaguaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302056, 'RJ', 'Italva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302106, 'RJ', 'Itaocara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302205, 'RJ', 'Itaperuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302254, 'RJ', 'Itatiaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302270, 'RJ', 'Japeri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302304, 'RJ', 'Laje do Muriaé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302403, 'RJ', 'Macaé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302452, 'RJ', 'Macuco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302502, 'RJ', 'Magé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302601, 'RJ', 'Mangaratiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302700, 'RJ', 'Maricá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302809, 'RJ', 'Mendes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302858, 'RJ', 'Mesquita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3302908, 'RJ', 'Miguel Pereira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303005, 'RJ', 'Miracema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303104, 'RJ', 'Natividade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303203, 'RJ', 'Nilópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303302, 'RJ', 'Niterói');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303401, 'RJ', 'Nova Friburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303500, 'RJ', 'Nova Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303609, 'RJ', 'Paracambi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303708, 'RJ', 'Paraíba do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303807, 'RJ', 'Paraty');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303856, 'RJ', 'Paty do Alferes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303906, 'RJ', 'Petrópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3303955, 'RJ', 'Pinheiral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304003, 'RJ', 'Piraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304102, 'RJ', 'Porciúncula');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304110, 'RJ', 'Porto Real');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304128, 'RJ', 'Quatis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304144, 'RJ', 'Queimados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304151, 'RJ', 'Quissamã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304201, 'RJ', 'Resende');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304300, 'RJ', 'Rio Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304409, 'RJ', 'Rio Claro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304508, 'RJ', 'Rio das Flores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304524, 'RJ', 'Rio das Ostras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304557, 'RJ', 'Rio de Janeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304607, 'RJ', 'Santa Maria Madalena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304706, 'RJ', 'Santo Antônio de Pádua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304755, 'RJ', 'São Francisco de Itabapoana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304805, 'RJ', 'São Fidélis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3304904, 'RJ', 'São Gonçalo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305000, 'RJ', 'São João da Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305109, 'RJ', 'São João de Meriti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305133, 'RJ', 'São José de Ubá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305158, 'RJ', 'São José do Vale do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305208, 'RJ', 'São Pedro da Aldeia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305307, 'RJ', 'São Sebastião do Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305406, 'RJ', 'Sapucaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305505, 'RJ', 'Saquarema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305554, 'RJ', 'Seropédica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305604, 'RJ', 'Silva Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305703, 'RJ', 'Sumidouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305752, 'RJ', 'Tanguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305802, 'RJ', 'Teresópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3305901, 'RJ', 'Trajano de Moraes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3306008, 'RJ', 'Três Rios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3306107, 'RJ', 'Valença');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3306156, 'RJ', 'Varre-Sai');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3306206, 'RJ', 'Vassouras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3306305, 'RJ', 'Volta Redonda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500105, 'SP', 'Adamantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500204, 'SP', 'Adolfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500303, 'SP', 'Aguaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500402, 'SP', 'Águas da Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500501, 'SP', 'Águas de Lindóia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500550, 'SP', 'Águas de Santa Bárbara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500600, 'SP', 'Águas de São Pedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500709, 'SP', 'Agudos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500758, 'SP', 'Alambari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500808, 'SP', 'Alfredo Marcondes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3500907, 'SP', 'Altair');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501004, 'SP', 'Altinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501103, 'SP', 'Alto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501152, 'SP', 'Alumínio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501202, 'SP', 'Álvares Florence');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501301, 'SP', 'Álvares Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501400, 'SP', 'Álvaro de Carvalho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501509, 'SP', 'Alvinlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501608, 'SP', 'Americana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501707, 'SP', 'Américo Brasiliense');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501806, 'SP', 'Américo de Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3501905, 'SP', 'Amparo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502002, 'SP', 'Analândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502101, 'SP', 'Andradina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502200, 'SP', 'Angatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502309, 'SP', 'Anhembi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502408, 'SP', 'Anhumas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502507, 'SP', 'Aparecida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502606, 'SP', 'Aparecida d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502705, 'SP', 'Apiaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502754, 'SP', 'Araçariguama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502804, 'SP', 'Araçatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3502903, 'SP', 'Araçoiaba da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503000, 'SP', 'Aramina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503109, 'SP', 'Arandu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503158, 'SP', 'Arapeí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503208, 'SP', 'Araraquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503307, 'SP', 'Araras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503356, 'SP', 'Arco-Íris');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503406, 'SP', 'Arealva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503505, 'SP', 'Areias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503604, 'SP', 'Areiópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503703, 'SP', 'Ariranha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503802, 'SP', 'Artur Nogueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503901, 'SP', 'Arujá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3503950, 'SP', 'Aspásia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504008, 'SP', 'Assis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504107, 'SP', 'Atibaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504206, 'SP', 'Auriflama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504305, 'SP', 'Avaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504404, 'SP', 'Avanhandava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504503, 'SP', 'Avaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504602, 'SP', 'Bady Bassitt');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504701, 'SP', 'Balbinos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504800, 'SP', 'Bálsamo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3504909, 'SP', 'Bananal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505005, 'SP', 'Barão de Antonina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505104, 'SP', 'Barbosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505203, 'SP', 'Bariri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505302, 'SP', 'Barra Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505351, 'SP', 'Barra do Chapéu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505401, 'SP', 'Barra do Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505500, 'SP', 'Barretos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505609, 'SP', 'Barrinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505708, 'SP', 'Barueri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505807, 'SP', 'Bastos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3505906, 'SP', 'Batatais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506003, 'SP', 'Bauru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506102, 'SP', 'Bebedouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506201, 'SP', 'Bento de Abreu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506300, 'SP', 'Bernardino de Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506359, 'SP', 'Bertioga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506409, 'SP', 'Bilac');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506508, 'SP', 'Birigui');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506607, 'SP', 'Biritiba Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506706, 'SP', 'Boa Esperança do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506805, 'SP', 'Bocaina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3506904, 'SP', 'Bofete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507001, 'SP', 'Boituva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507100, 'SP', 'Bom Jesus dos Perdões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507159, 'SP', 'Bom Sucesso de Itararé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507209, 'SP', 'Borá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507308, 'SP', 'Boracéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507407, 'SP', 'Borborema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507456, 'SP', 'Borebi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507506, 'SP', 'Botucatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507605, 'SP', 'Bragança Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507704, 'SP', 'Braúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507753, 'SP', 'Brejo Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507803, 'SP', 'Brodowski');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3507902, 'SP', 'Brotas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508009, 'SP', 'Buri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508108, 'SP', 'Buritama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508207, 'SP', 'Buritizal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508306, 'SP', 'Cabrália Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508405, 'SP', 'Cabreúva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508504, 'SP', 'Caçapava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508603, 'SP', 'Cachoeira Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508702, 'SP', 'Caconde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508801, 'SP', 'Cafelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3508900, 'SP', 'Caiabu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509007, 'SP', 'Caieiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509106, 'SP', 'Caiuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509205, 'SP', 'Cajamar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509254, 'SP', 'Cajati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509304, 'SP', 'Cajobi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509403, 'SP', 'Cajuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509452, 'SP', 'Campina do Monte Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509502, 'SP', 'Campinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509601, 'SP', 'Campo Limpo Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509700, 'SP', 'Campos do Jordão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509809, 'SP', 'Campos Novos Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509908, 'SP', 'Cananéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3509957, 'SP', 'Canas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510005, 'SP', 'Cândido Mota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510104, 'SP', 'Cândido Rodrigues');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510153, 'SP', 'Canitar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510203, 'SP', 'Capão Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510302, 'SP', 'Capela do Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510401, 'SP', 'Capivari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510500, 'SP', 'Caraguatatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510609, 'SP', 'Carapicuíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510708, 'SP', 'Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510807, 'SP', 'Casa Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3510906, 'SP', 'Cássia dos Coqueiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511003, 'SP', 'Castilho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511102, 'SP', 'Catanduva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511201, 'SP', 'Catiguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511300, 'SP', 'Cedral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511409, 'SP', 'Cerqueira César');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511508, 'SP', 'Cerquilho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511607, 'SP', 'Cesário Lange');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511706, 'SP', 'Charqueada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3511904, 'SP', 'Clementina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512001, 'SP', 'Colina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512100, 'SP', 'Colômbia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512209, 'SP', 'Conchal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512308, 'SP', 'Conchas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512407, 'SP', 'Cordeirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512506, 'SP', 'Coroados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512605, 'SP', 'Coronel Macedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512704, 'SP', 'Corumbataí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512803, 'SP', 'Cosmópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3512902, 'SP', 'Cosmorama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513009, 'SP', 'Cotia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513108, 'SP', 'Cravinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513207, 'SP', 'Cristais Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513306, 'SP', 'Cruzália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513405, 'SP', 'Cruzeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513504, 'SP', 'Cubatão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513603, 'SP', 'Cunha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513702, 'SP', 'Descalvado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513801, 'SP', 'Diadema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513850, 'SP', 'Dirce Reis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3513900, 'SP', 'Divinolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514007, 'SP', 'Dobrada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514106, 'SP', 'Dois Córregos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514205, 'SP', 'Dolcinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514304, 'SP', 'Dourado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514403, 'SP', 'Dracena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514502, 'SP', 'Duartina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514601, 'SP', 'Dumont');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514700, 'SP', 'Echaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514809, 'SP', 'Eldorado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514908, 'SP', 'Elias Fausto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514924, 'SP', 'Elisiário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3514957, 'SP', 'Embaúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515004, 'SP', 'Embu das Artes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515103, 'SP', 'Embu-Guaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515129, 'SP', 'Emilianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515152, 'SP', 'Engenheiro Coelho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515186, 'SP', 'Espírito Santo do Pinhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515194, 'SP', 'Espírito Santo do Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515202, 'SP', 'Estrela d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515301, 'SP', 'Estrela do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515350, 'SP', 'Euclides da Cunha Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515400, 'SP', 'Fartura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515509, 'SP', 'Fernandópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515608, 'SP', 'Fernando Prestes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515657, 'SP', 'Fernão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515707, 'SP', 'Ferraz de Vasconcelos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515806, 'SP', 'Flora Rica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3515905, 'SP', 'Floreal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516002, 'SP', 'Flórida Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516101, 'SP', 'Florínea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516200, 'SP', 'Franca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516309, 'SP', 'Francisco Morato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516408, 'SP', 'Franco da Rocha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516507, 'SP', 'Gabriel Monteiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516606, 'SP', 'Gália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516705, 'SP', 'Garça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516804, 'SP', 'Gastão Vidigal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516853, 'SP', 'Gavião Peixoto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3516903, 'SP', 'General Salgado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517000, 'SP', 'Getulina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517109, 'SP', 'Glicério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517208, 'SP', 'Guaiçara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517307, 'SP', 'Guaimbê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517406, 'SP', 'Guaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517505, 'SP', 'Guapiaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517604, 'SP', 'Guapiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517703, 'SP', 'Guará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517802, 'SP', 'Guaraçaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3517901, 'SP', 'Guaraci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518008, 'SP', 'Guarani d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518107, 'SP', 'Guarantã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518206, 'SP', 'Guararapes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518305, 'SP', 'Guararema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518404, 'SP', 'Guaratinguetá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518503, 'SP', 'Guareí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518602, 'SP', 'Guariba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518701, 'SP', 'Guarujá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518800, 'SP', 'Guarulhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518859, 'SP', 'Guatapará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3518909, 'SP', 'Guzolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519006, 'SP', 'Herculândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519055, 'SP', 'Holambra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519071, 'SP', 'Hortolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519105, 'SP', 'Iacanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519204, 'SP', 'Iacri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519253, 'SP', 'Iaras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519303, 'SP', 'Ibaté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519402, 'SP', 'Ibirá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519501, 'SP', 'Ibirarema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519600, 'SP', 'Ibitinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519709, 'SP', 'Ibiúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519808, 'SP', 'Icém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3519907, 'SP', 'Iepê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520004, 'SP', 'Igaraçu do Tietê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520103, 'SP', 'Igarapava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520202, 'SP', 'Igaratá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520301, 'SP', 'Iguape');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520400, 'SP', 'Ilhabela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520426, 'SP', 'Ilha Comprida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520442, 'SP', 'Ilha Solteira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520509, 'SP', 'Indaiatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520608, 'SP', 'Indiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520707, 'SP', 'Indiaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520806, 'SP', 'Inúbia Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3520905, 'SP', 'Ipaussu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521002, 'SP', 'Iperó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521101, 'SP', 'Ipeúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521150, 'SP', 'Ipiguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521200, 'SP', 'Iporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521309, 'SP', 'Ipuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521408, 'SP', 'Iracemápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521507, 'SP', 'Irapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521606, 'SP', 'Irapuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521705, 'SP', 'Itaberá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521804, 'SP', 'Itaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3521903, 'SP', 'Itajobi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522000, 'SP', 'Itaju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522109, 'SP', 'Itanhaém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522158, 'SP', 'Itaoca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522208, 'SP', 'Itapecerica da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522307, 'SP', 'Itapetininga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522406, 'SP', 'Itapeva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522505, 'SP', 'Itapevi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522604, 'SP', 'Itapira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522653, 'SP', 'Itapirapuã Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522703, 'SP', 'Itápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522802, 'SP', 'Itaporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3522901, 'SP', 'Itapuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523008, 'SP', 'Itapura');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523107, 'SP', 'Itaquaquecetuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523206, 'SP', 'Itararé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523305, 'SP', 'Itariri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523404, 'SP', 'Itatiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523503, 'SP', 'Itatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523602, 'SP', 'Itirapina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523701, 'SP', 'Itirapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523800, 'SP', 'Itobi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3523909, 'SP', 'Itu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524006, 'SP', 'Itupeva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524105, 'SP', 'Ituverava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524204, 'SP', 'Jaborandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524303, 'SP', 'Jaboticabal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524402, 'SP', 'Jacareí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524501, 'SP', 'Jaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524600, 'SP', 'Jacupiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524709, 'SP', 'Jaguariúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524808, 'SP', 'Jales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3524907, 'SP', 'Jambeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525003, 'SP', 'Jandira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525102, 'SP', 'Jardinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525201, 'SP', 'Jarinu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525300, 'SP', 'Jaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525409, 'SP', 'Jeriquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525508, 'SP', 'Joanópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525607, 'SP', 'João Ramalho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525706, 'SP', 'José Bonifácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525805, 'SP', 'Júlio Mesquita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525854, 'SP', 'Jumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3525904, 'SP', 'Jundiaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526001, 'SP', 'Junqueirópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526100, 'SP', 'Juquiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526209, 'SP', 'Juquitiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526308, 'SP', 'Lagoinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526407, 'SP', 'Laranjal Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526506, 'SP', 'Lavínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526605, 'SP', 'Lavrinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526704, 'SP', 'Leme');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526803, 'SP', 'Lençóis Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3526902, 'SP', 'Limeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527009, 'SP', 'Lindóia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527108, 'SP', 'Lins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527207, 'SP', 'Lorena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527256, 'SP', 'Lourdes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527306, 'SP', 'Louveira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527405, 'SP', 'Lucélia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527504, 'SP', 'Lucianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527603, 'SP', 'Luís Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527702, 'SP', 'Luiziânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527801, 'SP', 'Lupércio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3527900, 'SP', 'Lutécia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528007, 'SP', 'Macatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528106, 'SP', 'Macaubal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528205, 'SP', 'Macedônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528304, 'SP', 'Magda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528403, 'SP', 'Mairinque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528502, 'SP', 'Mairiporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528601, 'SP', 'Manduri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528700, 'SP', 'Marabá Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528809, 'SP', 'Maracaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528858, 'SP', 'Marapoama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3528908, 'SP', 'Mariápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529005, 'SP', 'Marília');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529104, 'SP', 'Marinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529203, 'SP', 'Martinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529302, 'SP', 'Matão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529401, 'SP', 'Mauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529500, 'SP', 'Mendonça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529609, 'SP', 'Meridiano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529658, 'SP', 'Mesópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529708, 'SP', 'Miguelópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529807, 'SP', 'Mineiros do Tietê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3529906, 'SP', 'Miracatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530003, 'SP', 'Mira Estrela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530102, 'SP', 'Mirandópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530201, 'SP', 'Mirante do Paranapanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530300, 'SP', 'Mirassol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530409, 'SP', 'Mirassolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530508, 'SP', 'Mococa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530607, 'SP', 'Mogi das Cruzes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530706, 'SP', 'Mogi Guaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530805, 'SP', 'Mogi Mirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3530904, 'SP', 'Mombuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531001, 'SP', 'Monções');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531100, 'SP', 'Mongaguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531209, 'SP', 'Monte Alegre do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531308, 'SP', 'Monte Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531407, 'SP', 'Monte Aprazível');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531506, 'SP', 'Monte Azul Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531605, 'SP', 'Monte Castelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531704, 'SP', 'Monteiro Lobato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531803, 'SP', 'Monte Mor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3531902, 'SP', 'Morro Agudo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532009, 'SP', 'Morungaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532058, 'SP', 'Motuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532108, 'SP', 'Murutinga do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532157, 'SP', 'Nantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532207, 'SP', 'Narandiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532306, 'SP', 'Natividade da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532405, 'SP', 'Nazaré Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532504, 'SP', 'Neves Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532603, 'SP', 'Nhandeara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532702, 'SP', 'Nipoã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532801, 'SP', 'Nova Aliança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532827, 'SP', 'Nova Campina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532843, 'SP', 'Nova Canaã Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532868, 'SP', 'Nova Castilho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3532900, 'SP', 'Nova Europa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533007, 'SP', 'Nova Granada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533106, 'SP', 'Nova Guataporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533205, 'SP', 'Nova Independência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533254, 'SP', 'Novais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533304, 'SP', 'Nova Luzitânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533403, 'SP', 'Nova Odessa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533502, 'SP', 'Novo Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533601, 'SP', 'Nuporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533700, 'SP', 'Ocauçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533809, 'SP', 'Óleo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3533908, 'SP', 'Olímpia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534005, 'SP', 'Onda Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534104, 'SP', 'Oriente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534203, 'SP', 'Orindiúva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534302, 'SP', 'Orlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534401, 'SP', 'Osasco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534500, 'SP', 'Oscar Bressane');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534609, 'SP', 'Osvaldo Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534708, 'SP', 'Ourinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534757, 'SP', 'Ouroeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534807, 'SP', 'Ouro Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3534906, 'SP', 'Pacaembu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535002, 'SP', 'Palestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535101, 'SP', 'Palmares Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535200, 'SP', 'Palmeira d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535309, 'SP', 'Palmital');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535408, 'SP', 'Panorama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535507, 'SP', 'Paraguaçu Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535606, 'SP', 'Paraibuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535705, 'SP', 'Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535804, 'SP', 'Paranapanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3535903, 'SP', 'Paranapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536000, 'SP', 'Parapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536109, 'SP', 'Pardinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536208, 'SP', 'Pariquera-Açu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536257, 'SP', 'Parisi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536307, 'SP', 'Patrocínio Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536406, 'SP', 'Paulicéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536505, 'SP', 'Paulínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536570, 'SP', 'Paulistânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536604, 'SP', 'Paulo de Faria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536703, 'SP', 'Pederneiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536802, 'SP', 'Pedra Bela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3536901, 'SP', 'Pedranópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537008, 'SP', 'Pedregulho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537107, 'SP', 'Pedreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537156, 'SP', 'Pedrinhas Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537206, 'SP', 'Pedro de Toledo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537305, 'SP', 'Penápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537404, 'SP', 'Pereira Barreto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537503, 'SP', 'Pereiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537602, 'SP', 'Peruíbe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537701, 'SP', 'Piacatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537800, 'SP', 'Piedade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3537909, 'SP', 'Pilar do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538006, 'SP', 'Pindamonhangaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538105, 'SP', 'Pindorama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538204, 'SP', 'Pinhalzinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538303, 'SP', 'Piquerobi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538501, 'SP', 'Piquete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538600, 'SP', 'Piracaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538709, 'SP', 'Piracicaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538808, 'SP', 'Piraju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3538907, 'SP', 'Pirajuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539004, 'SP', 'Pirangi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539103, 'SP', 'Pirapora do Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539202, 'SP', 'Pirapozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539301, 'SP', 'Pirassununga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539400, 'SP', 'Piratininga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539509, 'SP', 'Pitangueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539608, 'SP', 'Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539707, 'SP', 'Platina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539806, 'SP', 'Poá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3539905, 'SP', 'Poloni');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540002, 'SP', 'Pompéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540101, 'SP', 'Pongaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540200, 'SP', 'Pontal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540259, 'SP', 'Pontalinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540309, 'SP', 'Pontes Gestal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540408, 'SP', 'Populina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540507, 'SP', 'Porangaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540606, 'SP', 'Porto Feliz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540705, 'SP', 'Porto Ferreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540754, 'SP', 'Potim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540804, 'SP', 'Potirendaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540853, 'SP', 'Pracinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3540903, 'SP', 'Pradópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541000, 'SP', 'Praia Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541059, 'SP', 'Pratânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541109, 'SP', 'Presidente Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541208, 'SP', 'Presidente Bernardes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541307, 'SP', 'Presidente Epitácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541406, 'SP', 'Presidente Prudente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541505, 'SP', 'Presidente Venceslau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541604, 'SP', 'Promissão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541653, 'SP', 'Quadra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541703, 'SP', 'Quatá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541802, 'SP', 'Queiroz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3541901, 'SP', 'Queluz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542008, 'SP', 'Quintana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542107, 'SP', 'Rafard');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542206, 'SP', 'Rancharia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542305, 'SP', 'Redenção da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542404, 'SP', 'Regente Feijó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542503, 'SP', 'Reginópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542602, 'SP', 'Registro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542701, 'SP', 'Restinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542800, 'SP', 'Ribeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3542909, 'SP', 'Ribeirão Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543006, 'SP', 'Ribeirão Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543105, 'SP', 'Ribeirão Corrente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543204, 'SP', 'Ribeirão do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543238, 'SP', 'Ribeirão dos Índios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543253, 'SP', 'Ribeirão Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543303, 'SP', 'Ribeirão Pires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543402, 'SP', 'Ribeirão Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543501, 'SP', 'Riversul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543600, 'SP', 'Rifaina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543709, 'SP', 'Rincão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543808, 'SP', 'Rinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3543907, 'SP', 'Rio Claro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544004, 'SP', 'Rio das Pedras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544103, 'SP', 'Rio Grande da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544202, 'SP', 'Riolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544251, 'SP', 'Rosana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544301, 'SP', 'Roseira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544400, 'SP', 'Rubiácea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544509, 'SP', 'Rubinéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544608, 'SP', 'Sabino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544707, 'SP', 'Sagres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544806, 'SP', 'Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3544905, 'SP', 'Sales Oliveira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545001, 'SP', 'Salesópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545100, 'SP', 'Salmourão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545159, 'SP', 'Saltinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545209, 'SP', 'Salto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545308, 'SP', 'Salto de Pirapora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545407, 'SP', 'Salto Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545506, 'SP', 'Sandovalina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545605, 'SP', 'Santa Adélia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545704, 'SP', 'Santa Albertina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3545803, 'SP', 'Santa Bárbara d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546009, 'SP', 'Santa Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546108, 'SP', 'Santa Clara d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546207, 'SP', 'Santa Cruz da Conceição');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546256, 'SP', 'Santa Cruz da Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546306, 'SP', 'Santa Cruz das Palmeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546405, 'SP', 'Santa Cruz do Rio Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546504, 'SP', 'Santa Ernestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546603, 'SP', 'Santa Fé do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546702, 'SP', 'Santa Gertrudes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546801, 'SP', 'Santa Isabel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3546900, 'SP', 'Santa Lúcia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547007, 'SP', 'Santa Maria da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547106, 'SP', 'Santa Mercedes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547205, 'SP', 'Santana da Ponte Pensa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547304, 'SP', 'Santana de Parnaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547403, 'SP', 'Santa Rita d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547502, 'SP', 'Santa Rita do Passa Quatro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547601, 'SP', 'Santa Rosa de Viterbo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547650, 'SP', 'Santa Salete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547700, 'SP', 'Santo Anastácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547809, 'SP', 'Santo André');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3547908, 'SP', 'Santo Antônio da Alegria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548005, 'SP', 'Santo Antônio de Posse');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548054, 'SP', 'Santo Antônio do Aracanguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548104, 'SP', 'Santo Antônio do Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548203, 'SP', 'Santo Antônio do Pinhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548302, 'SP', 'Santo Expedito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548401, 'SP', 'Santópolis do Aguapeí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548500, 'SP', 'Santos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548609, 'SP', 'São Bento do Sapucaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548708, 'SP', 'São Bernardo do Campo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548807, 'SP', 'São Caetano do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3548906, 'SP', 'São Carlos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549003, 'SP', 'São Francisco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549102, 'SP', 'São João da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549201, 'SP', 'São João das Duas Pontes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549250, 'SP', 'São João de Iracema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549300, 'SP', 'São João do Pau d''Alho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549409, 'SP', 'São Joaquim da Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549508, 'SP', 'São José da Bela Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549607, 'SP', 'São José do Barreiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549706, 'SP', 'São José do Rio Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549805, 'SP', 'São José do Rio Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549904, 'SP', 'São José dos Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3549953, 'SP', 'São Lourenço da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550001, 'SP', 'São Luiz do Paraitinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550100, 'SP', 'São Manuel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550209, 'SP', 'São Miguel Arcanjo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550308, 'SP', 'São Paulo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550407, 'SP', 'São Pedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550506, 'SP', 'São Pedro do Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550605, 'SP', 'São Roque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550704, 'SP', 'São Sebastião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550803, 'SP', 'São Sebastião da Grama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3550902, 'SP', 'São Simão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551009, 'SP', 'São Vicente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551108, 'SP', 'Sarapuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551207, 'SP', 'Sarutaiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551306, 'SP', 'Sebastianópolis do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551405, 'SP', 'Serra Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551504, 'SP', 'Serrana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551603, 'SP', 'Serra Negra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551702, 'SP', 'Sertãozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551801, 'SP', 'Sete Barras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3551900, 'SP', 'Severínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552007, 'SP', 'Silveiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552106, 'SP', 'Socorro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552205, 'SP', 'Sorocaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552304, 'SP', 'Sud Mennucci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552403, 'SP', 'Sumaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552502, 'SP', 'Suzano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552551, 'SP', 'Suzanápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552601, 'SP', 'Tabapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552700, 'SP', 'Tabatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552809, 'SP', 'Taboão da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3552908, 'SP', 'Taciba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553005, 'SP', 'Taguaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553104, 'SP', 'Taiaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553203, 'SP', 'Taiúva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553302, 'SP', 'Tambaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553401, 'SP', 'Tanabi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553500, 'SP', 'Tapiraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553609, 'SP', 'Tapiratiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553658, 'SP', 'Taquaral');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553708, 'SP', 'Taquaritinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553807, 'SP', 'Taquarituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553856, 'SP', 'Taquarivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553906, 'SP', 'Tarabai');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3553955, 'SP', 'Tarumã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554003, 'SP', 'Tatuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554102, 'SP', 'Taubaté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554201, 'SP', 'Tejupá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554300, 'SP', 'Teodoro Sampaio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554409, 'SP', 'Terra Roxa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554508, 'SP', 'Tietê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554607, 'SP', 'Timburi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554656, 'SP', 'Torre de Pedra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554706, 'SP', 'Torrinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554755, 'SP', 'Trabiju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554805, 'SP', 'Tremembé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554904, 'SP', 'Três Fronteiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3554953, 'SP', 'Tuiuti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555000, 'SP', 'Tupã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555109, 'SP', 'Tupi Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555208, 'SP', 'Turiúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555307, 'SP', 'Turmalina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555356, 'SP', 'Ubarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555406, 'SP', 'Ubatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555505, 'SP', 'Ubirajara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555604, 'SP', 'Uchoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555703, 'SP', 'União Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555802, 'SP', 'Urânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3555901, 'SP', 'Uru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556008, 'SP', 'Urupês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556107, 'SP', 'Valentim Gentil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556206, 'SP', 'Valinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556305, 'SP', 'Valparaíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556354, 'SP', 'Vargem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556404, 'SP', 'Vargem Grande do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556453, 'SP', 'Vargem Grande Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556503, 'SP', 'Várzea Paulista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556602, 'SP', 'Vera Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556701, 'SP', 'Vinhedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556800, 'SP', 'Viradouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556909, 'SP', 'Vista Alegre do Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3556958, 'SP', 'Vitória Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3557006, 'SP', 'Votorantim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3557105, 'SP', 'Votuporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3557154, 'SP', 'Zacarias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3557204, 'SP', 'Chavantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (3557303, 'SP', 'Estiva Gerbi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100103, 'PR', 'Abatiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100202, 'PR', 'Adrianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100301, 'PR', 'Agudos do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100400, 'PR', 'Almirante Tamandaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100459, 'PR', 'Altamira do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100509, 'PR', 'Altônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100608, 'PR', 'Alto Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100707, 'PR', 'Alto Piquiri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100806, 'PR', 'Alvorada do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4100905, 'PR', 'Amaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101002, 'PR', 'Ampére');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101051, 'PR', 'Anahy');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101101, 'PR', 'Andirá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101150, 'PR', 'Ângulo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101200, 'PR', 'Antonina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101309, 'PR', 'Antônio Olinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101408, 'PR', 'Apucarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101507, 'PR', 'Arapongas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101606, 'PR', 'Arapoti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101655, 'PR', 'Arapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101705, 'PR', 'Araruna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101804, 'PR', 'Araucária');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101853, 'PR', 'Ariranha do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4101903, 'PR', 'Assaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102000, 'PR', 'Assis Chateaubriand');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102109, 'PR', 'Astorga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102208, 'PR', 'Atalaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102307, 'PR', 'Balsa Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102406, 'PR', 'Bandeirantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102505, 'PR', 'Barbosa Ferraz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102604, 'PR', 'Barracão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102703, 'PR', 'Barra do Jacaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102752, 'PR', 'Bela Vista da Caroba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102802, 'PR', 'Bela Vista do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4102901, 'PR', 'Bituruna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103008, 'PR', 'Boa Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103024, 'PR', 'Boa Esperança do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103040, 'PR', 'Boa Ventura de São Roque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103057, 'PR', 'Boa Vista da Aparecida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103107, 'PR', 'Bocaiúva do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103156, 'PR', 'Bom Jesus do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103206, 'PR', 'Bom Sucesso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103222, 'PR', 'Bom Sucesso do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103305, 'PR', 'Borrazópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103354, 'PR', 'Braganey');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103370, 'PR', 'Brasilândia do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103404, 'PR', 'Cafeara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103453, 'PR', 'Cafelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103479, 'PR', 'Cafezal do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103503, 'PR', 'Califórnia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103602, 'PR', 'Cambará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103701, 'PR', 'Cambé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103800, 'PR', 'Cambira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103909, 'PR', 'Campina da Lagoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4103958, 'PR', 'Campina do Simão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104006, 'PR', 'Campina Grande do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104055, 'PR', 'Campo Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104105, 'PR', 'Campo do Tenente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104204, 'PR', 'Campo Largo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104253, 'PR', 'Campo Magro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104303, 'PR', 'Campo Mourão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104402, 'PR', 'Cândido de Abreu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104428, 'PR', 'Candói');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104451, 'PR', 'Cantagalo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104501, 'PR', 'Capanema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104600, 'PR', 'Capitão Leônidas Marques');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104659, 'PR', 'Carambeí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104709, 'PR', 'Carlópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104808, 'PR', 'Cascavel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4104907, 'PR', 'Castro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105003, 'PR', 'Catanduvas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105102, 'PR', 'Centenário do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105201, 'PR', 'Cerro Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105300, 'PR', 'Céu Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105409, 'PR', 'Chopinzinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105508, 'PR', 'Cianorte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105607, 'PR', 'Cidade Gaúcha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105706, 'PR', 'Clevelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105805, 'PR', 'Colombo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4105904, 'PR', 'Colorado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106001, 'PR', 'Congonhinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106100, 'PR', 'Conselheiro Mairinck');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106209, 'PR', 'Contenda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106308, 'PR', 'Corbélia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106407, 'PR', 'Cornélio Procópio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106456, 'PR', 'Coronel Domingos Soares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106506, 'PR', 'Coronel Vivida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106555, 'PR', 'Corumbataí do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106571, 'PR', 'Cruzeiro do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106605, 'PR', 'Cruzeiro do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106704, 'PR', 'Cruzeiro do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106803, 'PR', 'Cruz Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106852, 'PR', 'Cruzmaltina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4106902, 'PR', 'Curitiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107009, 'PR', 'Curiúva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107108, 'PR', 'Diamante do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107124, 'PR', 'Diamante do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107157, 'PR', 'Diamante D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107207, 'PR', 'Dois Vizinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107256, 'PR', 'Douradina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107306, 'PR', 'Doutor Camargo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107405, 'PR', 'Enéas Marques');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107504, 'PR', 'Engenheiro Beltrão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107520, 'PR', 'Esperança Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107538, 'PR', 'Entre Rios do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107546, 'PR', 'Espigão Alto do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107553, 'PR', 'Farol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107603, 'PR', 'Faxinal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107652, 'PR', 'Fazenda Rio Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107702, 'PR', 'Fênix');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107736, 'PR', 'Fernandes Pinheiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107751, 'PR', 'Figueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107801, 'PR', 'Floraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107850, 'PR', 'Flor da Serra do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4107900, 'PR', 'Floresta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108007, 'PR', 'Florestópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108106, 'PR', 'Flórida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108205, 'PR', 'Formosa do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108304, 'PR', 'Foz do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108320, 'PR', 'Francisco Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108403, 'PR', 'Francisco Beltrão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108452, 'PR', 'Foz do Jordão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108502, 'PR', 'General Carneiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108551, 'PR', 'Godoy Moreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108601, 'PR', 'Goioerê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108650, 'PR', 'Goioxim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108700, 'PR', 'Grandes Rios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108809, 'PR', 'Guaíra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108908, 'PR', 'Guairaçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4108957, 'PR', 'Guamiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109005, 'PR', 'Guapirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109104, 'PR', 'Guaporema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109203, 'PR', 'Guaraci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109302, 'PR', 'Guaraniaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109401, 'PR', 'Guarapuava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109500, 'PR', 'Guaraqueçaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109609, 'PR', 'Guaratuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109658, 'PR', 'Honório Serpa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109708, 'PR', 'Ibaiti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109757, 'PR', 'Ibema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109807, 'PR', 'Ibiporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4109906, 'PR', 'Icaraíma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110003, 'PR', 'Iguaraçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110052, 'PR', 'Iguatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110078, 'PR', 'Imbaú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110102, 'PR', 'Imbituva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110201, 'PR', 'Inácio Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110300, 'PR', 'Inajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110409, 'PR', 'Indianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110508, 'PR', 'Ipiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110607, 'PR', 'Iporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110656, 'PR', 'Iracema do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110706, 'PR', 'Irati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110805, 'PR', 'Iretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110904, 'PR', 'Itaguajé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4110953, 'PR', 'Itaipulândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111001, 'PR', 'Itambaracá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111100, 'PR', 'Itambé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111209, 'PR', 'Itapejara d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111258, 'PR', 'Itaperuçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111308, 'PR', 'Itaúna do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111407, 'PR', 'Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111506, 'PR', 'Ivaiporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111555, 'PR', 'Ivaté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111605, 'PR', 'Ivatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111704, 'PR', 'Jaboti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111803, 'PR', 'Jacarezinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4111902, 'PR', 'Jaguapitã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112009, 'PR', 'Jaguariaíva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112108, 'PR', 'Jandaia do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112207, 'PR', 'Janiópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112306, 'PR', 'Japira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112405, 'PR', 'Japurá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112504, 'PR', 'Jardim Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112603, 'PR', 'Jardim Olinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112702, 'PR', 'Jataizinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112751, 'PR', 'Jesuítas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112801, 'PR', 'Joaquim Távora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112900, 'PR', 'Jundiaí do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4112959, 'PR', 'Juranda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113007, 'PR', 'Jussara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113106, 'PR', 'Kaloré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113205, 'PR', 'Lapa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113254, 'PR', 'Laranjal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113304, 'PR', 'Laranjeiras do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113403, 'PR', 'Leópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113429, 'PR', 'Lidianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113452, 'PR', 'Lindoeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113502, 'PR', 'Loanda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113601, 'PR', 'Lobato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113700, 'PR', 'Londrina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113734, 'PR', 'Luiziana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113759, 'PR', 'Lunardelli');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113809, 'PR', 'Lupionópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4113908, 'PR', 'Mallet');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114005, 'PR', 'Mamborê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114104, 'PR', 'Mandaguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114203, 'PR', 'Mandaguari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114302, 'PR', 'Mandirituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114351, 'PR', 'Manfrinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114401, 'PR', 'Mangueirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114500, 'PR', 'Manoel Ribas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114609, 'PR', 'Marechal Cândido Rondon');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114708, 'PR', 'Maria Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114807, 'PR', 'Marialva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4114906, 'PR', 'Marilândia do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115002, 'PR', 'Marilena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115101, 'PR', 'Mariluz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115200, 'PR', 'Maringá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115309, 'PR', 'Mariópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115358, 'PR', 'Maripá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115408, 'PR', 'Marmeleiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115457, 'PR', 'Marquinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115507, 'PR', 'Marumbi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115606, 'PR', 'Matelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115705, 'PR', 'Matinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115739, 'PR', 'Mato Rico');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115754, 'PR', 'Mauá da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115804, 'PR', 'Medianeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115853, 'PR', 'Mercedes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4115903, 'PR', 'Mirador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116000, 'PR', 'Miraselva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116059, 'PR', 'Missal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116109, 'PR', 'Moreira Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116208, 'PR', 'Morretes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116307, 'PR', 'Munhoz de Melo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116406, 'PR', 'Nossa Senhora das Graças');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116505, 'PR', 'Nova Aliança do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116604, 'PR', 'Nova América da Colina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116703, 'PR', 'Nova Aurora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116802, 'PR', 'Nova Cantu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116901, 'PR', 'Nova Esperança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4116950, 'PR', 'Nova Esperança do Sudoeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117008, 'PR', 'Nova Fátima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117057, 'PR', 'Nova Laranjeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117107, 'PR', 'Nova Londrina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117206, 'PR', 'Nova Olímpia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117214, 'PR', 'Nova Santa Bárbara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117222, 'PR', 'Nova Santa Rosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117255, 'PR', 'Nova Prata do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117271, 'PR', 'Nova Tebas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117297, 'PR', 'Novo Itacolomi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117305, 'PR', 'Ortigueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117404, 'PR', 'Ourizona');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117453, 'PR', 'Ouro Verde do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117503, 'PR', 'Paiçandu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117602, 'PR', 'Palmas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117701, 'PR', 'Palmeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117800, 'PR', 'Palmital');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4117909, 'PR', 'Palotina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118006, 'PR', 'Paraíso do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118105, 'PR', 'Paranacity');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118204, 'PR', 'Paranaguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118303, 'PR', 'Paranapoema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118402, 'PR', 'Paranavaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118451, 'PR', 'Pato Bragado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118501, 'PR', 'Pato Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118600, 'PR', 'Paula Freitas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118709, 'PR', 'Paulo Frontin');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118808, 'PR', 'Peabiru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118857, 'PR', 'Perobal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4118907, 'PR', 'Pérola');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119004, 'PR', 'Pérola d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119103, 'PR', 'Piên');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119152, 'PR', 'Pinhais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119202, 'PR', 'Pinhalão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119251, 'PR', 'Pinhal de São Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119301, 'PR', 'Pinhão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119400, 'PR', 'Piraí do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119509, 'PR', 'Piraquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119608, 'PR', 'Pitanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119657, 'PR', 'Pitangueiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119707, 'PR', 'Planaltina do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119806, 'PR', 'Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119905, 'PR', 'Ponta Grossa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4119954, 'PR', 'Pontal do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120002, 'PR', 'Porecatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120101, 'PR', 'Porto Amazonas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120150, 'PR', 'Porto Barreiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120200, 'PR', 'Porto Rico');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120309, 'PR', 'Porto Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120333, 'PR', 'Prado Ferreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120358, 'PR', 'Pranchita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120408, 'PR', 'Presidente Castelo Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120507, 'PR', 'Primeiro de Maio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120606, 'PR', 'Prudentópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120655, 'PR', 'Quarto Centenário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120705, 'PR', 'Quatiguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120804, 'PR', 'Quatro Barras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120853, 'PR', 'Quatro Pontes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4120903, 'PR', 'Quedas do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121000, 'PR', 'Querência do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121109, 'PR', 'Quinta do Sol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121208, 'PR', 'Quitandinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121257, 'PR', 'Ramilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121307, 'PR', 'Rancho Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121356, 'PR', 'Rancho Alegre D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121406, 'PR', 'Realeza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121505, 'PR', 'Rebouças');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121604, 'PR', 'Renascença');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121703, 'PR', 'Reserva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121752, 'PR', 'Reserva do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121802, 'PR', 'Ribeirão Claro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4121901, 'PR', 'Ribeirão do Pinhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122008, 'PR', 'Rio Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122107, 'PR', 'Rio Bom');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122156, 'PR', 'Rio Bonito do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122172, 'PR', 'Rio Branco do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122206, 'PR', 'Rio Branco do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122305, 'PR', 'Rio Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122404, 'PR', 'Rolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122503, 'PR', 'Roncador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122602, 'PR', 'Rondon');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122651, 'PR', 'Rosário do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122701, 'PR', 'Sabáudia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122800, 'PR', 'Salgado Filho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4122909, 'PR', 'Salto do Itararé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123006, 'PR', 'Salto do Lontra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123105, 'PR', 'Santa Amélia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123204, 'PR', 'Santa Cecília do Pavão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123303, 'PR', 'Santa Cruz de Monte Castelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123402, 'PR', 'Santa Fé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123501, 'PR', 'Santa Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123600, 'PR', 'Santa Inês');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123709, 'PR', 'Santa Isabel do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123808, 'PR', 'Santa Izabel do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123824, 'PR', 'Santa Lúcia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123857, 'PR', 'Santa Maria do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123907, 'PR', 'Santa Mariana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4123956, 'PR', 'Santa Mônica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124004, 'PR', 'Santana do Itararé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124020, 'PR', 'Santa Tereza do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124053, 'PR', 'Santa Terezinha de Itaipu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124103, 'PR', 'Santo Antônio da Platina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124202, 'PR', 'Santo Antônio do Caiuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124301, 'PR', 'Santo Antônio do Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124400, 'PR', 'Santo Antônio do Sudoeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124509, 'PR', 'Santo Inácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124608, 'PR', 'São Carlos do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124707, 'PR', 'São Jerônimo da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124806, 'PR', 'São João');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4124905, 'PR', 'São João do Caiuá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125001, 'PR', 'São João do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125100, 'PR', 'São João do Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125209, 'PR', 'São Jorge d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125308, 'PR', 'São Jorge do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125357, 'PR', 'São Jorge do Patrocínio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125407, 'PR', 'São José da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125456, 'PR', 'São José das Palmeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125506, 'PR', 'São José dos Pinhais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125555, 'PR', 'São Manoel do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125605, 'PR', 'São Mateus do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125704, 'PR', 'São Miguel do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125753, 'PR', 'São Pedro do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125803, 'PR', 'São Pedro do Ivaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4125902, 'PR', 'São Pedro do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126009, 'PR', 'São Sebastião da Amoreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126108, 'PR', 'São Tomé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126207, 'PR', 'Sapopema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126256, 'PR', 'Sarandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126272, 'PR', 'Saudade do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126306, 'PR', 'Sengés');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126355, 'PR', 'Serranópolis do Iguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126405, 'PR', 'Sertaneja');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126504, 'PR', 'Sertanópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126603, 'PR', 'Siqueira Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126652, 'PR', 'Sulina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126678, 'PR', 'Tamarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126702, 'PR', 'Tamboara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126801, 'PR', 'Tapejara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4126900, 'PR', 'Tapira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127007, 'PR', 'Teixeira Soares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127106, 'PR', 'Telêmaco Borba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127205, 'PR', 'Terra Boa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127304, 'PR', 'Terra Rica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127403, 'PR', 'Terra Roxa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127502, 'PR', 'Tibagi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127601, 'PR', 'Tijucas do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127700, 'PR', 'Toledo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127809, 'PR', 'Tomazina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127858, 'PR', 'Três Barras do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127882, 'PR', 'Tunas do Paraná');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127908, 'PR', 'Tuneiras do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127957, 'PR', 'Tupãssi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4127965, 'PR', 'Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128005, 'PR', 'Ubiratã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128104, 'PR', 'Umuarama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128203, 'PR', 'União da Vitória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128302, 'PR', 'Uniflor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128401, 'PR', 'Uraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128500, 'PR', 'Wenceslau Braz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128534, 'PR', 'Ventania');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128559, 'PR', 'Vera Cruz do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128609, 'PR', 'Verê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128625, 'PR', 'Alto Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128633, 'PR', 'Doutor Ulysses');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128658, 'PR', 'Virmond');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128708, 'PR', 'Vitorino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4128807, 'PR', 'Xambrê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200051, 'SC', 'Abdon Batista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200101, 'SC', 'Abelardo Luz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200200, 'SC', 'Agrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200309, 'SC', 'Agronômica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200408, 'SC', 'Água Doce');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200507, 'SC', 'Águas de Chapecó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200556, 'SC', 'Águas Frias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200606, 'SC', 'Águas Mornas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200705, 'SC', 'Alfredo Wagner');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200754, 'SC', 'Alto Bela Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200804, 'SC', 'Anchieta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4200903, 'SC', 'Angelina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201000, 'SC', 'Anita Garibaldi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201109, 'SC', 'Anitápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201208, 'SC', 'Antônio Carlos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201257, 'SC', 'Apiúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201273, 'SC', 'Arabutã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201307, 'SC', 'Araquari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201406, 'SC', 'Araranguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201505, 'SC', 'Armazém');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201604, 'SC', 'Arroio Trinta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201653, 'SC', 'Arvoredo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201703, 'SC', 'Ascurra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201802, 'SC', 'Atalanta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201901, 'SC', 'Aurora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4201950, 'SC', 'Balneário Arroio do Silva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202008, 'SC', 'Balneário Camboriú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202057, 'SC', 'Balneário Barra do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202073, 'SC', 'Balneário Gaivota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202081, 'SC', 'Bandeirante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202099, 'SC', 'Barra Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202107, 'SC', 'Barra Velha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202131, 'SC', 'Bela Vista do Toldo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202156, 'SC', 'Belmonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202206, 'SC', 'Benedito Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202305, 'SC', 'Biguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202404, 'SC', 'Blumenau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202438, 'SC', 'Bocaina do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202453, 'SC', 'Bombinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202503, 'SC', 'Bom Jardim da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202537, 'SC', 'Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202578, 'SC', 'Bom Jesus do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202602, 'SC', 'Bom Retiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202701, 'SC', 'Botuverá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202800, 'SC', 'Braço do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202859, 'SC', 'Braço do Trombudo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202875, 'SC', 'Brunópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4202909, 'SC', 'Brusque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203006, 'SC', 'Caçador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203105, 'SC', 'Caibi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203154, 'SC', 'Calmon');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203204, 'SC', 'Camboriú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203253, 'SC', 'Capão Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203303, 'SC', 'Campo Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203402, 'SC', 'Campo Belo do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203501, 'SC', 'Campo Erê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203600, 'SC', 'Campos Novos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203709, 'SC', 'Canelinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203808, 'SC', 'Canoinhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203907, 'SC', 'Capinzal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4203956, 'SC', 'Capivari de Baixo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204004, 'SC', 'Catanduvas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204103, 'SC', 'Caxambu do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204152, 'SC', 'Celso Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204178, 'SC', 'Cerro Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204194, 'SC', 'Chapadão do Lageado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204202, 'SC', 'Chapecó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204251, 'SC', 'Cocal do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204301, 'SC', 'Concórdia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204350, 'SC', 'Cordilheira Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204400, 'SC', 'Coronel Freitas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204459, 'SC', 'Coronel Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204509, 'SC', 'Corupá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204558, 'SC', 'Correia Pinto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204608, 'SC', 'Criciúma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204707, 'SC', 'Cunha Porã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204756, 'SC', 'Cunhataí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204806, 'SC', 'Curitibanos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4204905, 'SC', 'Descanso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205001, 'SC', 'Dionísio Cerqueira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205100, 'SC', 'Dona Emma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205159, 'SC', 'Doutor Pedrinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205175, 'SC', 'Entre Rios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205191, 'SC', 'Ermo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205209, 'SC', 'Erval Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205308, 'SC', 'Faxinal dos Guedes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205357, 'SC', 'Flor do Sertão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205407, 'SC', 'Florianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205431, 'SC', 'Formosa do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205456, 'SC', 'Forquilhinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205506, 'SC', 'Fraiburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205555, 'SC', 'Frei Rogério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205605, 'SC', 'Galvão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205704, 'SC', 'Garopaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205803, 'SC', 'Garuva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4205902, 'SC', 'Gaspar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206009, 'SC', 'Governador Celso Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206108, 'SC', 'Grão-Pará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206207, 'SC', 'Gravatal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206306, 'SC', 'Guabiruba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206405, 'SC', 'Guaraciaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206504, 'SC', 'Guaramirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206603, 'SC', 'Guarujá do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206652, 'SC', 'Guatambú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206702, 'SC', 'Herval d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206751, 'SC', 'Ibiam');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206801, 'SC', 'Ibicaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4206900, 'SC', 'Ibirama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207007, 'SC', 'Içara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207106, 'SC', 'Ilhota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207205, 'SC', 'Imaruí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207304, 'SC', 'Imbituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207403, 'SC', 'Imbuia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207502, 'SC', 'Indaial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207577, 'SC', 'Iomerê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207601, 'SC', 'Ipira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207650, 'SC', 'Iporã do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207684, 'SC', 'Ipuaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207700, 'SC', 'Ipumirim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207759, 'SC', 'Iraceminha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207809, 'SC', 'Irani');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207858, 'SC', 'Irati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4207908, 'SC', 'Irineópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208005, 'SC', 'Itá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208104, 'SC', 'Itaiópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208203, 'SC', 'Itajaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208302, 'SC', 'Itapema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208401, 'SC', 'Itapiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208450, 'SC', 'Itapoá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208500, 'SC', 'Ituporanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208609, 'SC', 'Jaborá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208708, 'SC', 'Jacinto Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208807, 'SC', 'Jaguaruna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208906, 'SC', 'Jaraguá do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4208955, 'SC', 'Jardinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209003, 'SC', 'Joaçaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209102, 'SC', 'Joinville');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209151, 'SC', 'José Boiteux');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209177, 'SC', 'Jupiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209201, 'SC', 'Lacerdópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209300, 'SC', 'Lages');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209409, 'SC', 'Laguna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209458, 'SC', 'Lajeado Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209508, 'SC', 'Laurentino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209607, 'SC', 'Lauro Müller');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209706, 'SC', 'Lebon Régis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209805, 'SC', 'Leoberto Leal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209854, 'SC', 'Lindóia do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4209904, 'SC', 'Lontras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210001, 'SC', 'Luiz Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210035, 'SC', 'Luzerna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210050, 'SC', 'Macieira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210100, 'SC', 'Mafra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210209, 'SC', 'Major Gercino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210308, 'SC', 'Major Vieira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210407, 'SC', 'Maracajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210506, 'SC', 'Maravilha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210555, 'SC', 'Marema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210605, 'SC', 'Massaranduba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210704, 'SC', 'Matos Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210803, 'SC', 'Meleiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210852, 'SC', 'Mirim Doce');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4210902, 'SC', 'Modelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211009, 'SC', 'Mondaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211058, 'SC', 'Monte Carlo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211108, 'SC', 'Monte Castelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211207, 'SC', 'Morro da Fumaça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211256, 'SC', 'Morro Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211306, 'SC', 'Navegantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211405, 'SC', 'Nova Erechim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211454, 'SC', 'Nova Itaberaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211504, 'SC', 'Nova Trento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211603, 'SC', 'Nova Veneza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211652, 'SC', 'Novo Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211702, 'SC', 'Orleans');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211751, 'SC', 'Otacílio Costa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211801, 'SC', 'Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211850, 'SC', 'Ouro Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211876, 'SC', 'Paial');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211892, 'SC', 'Painel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4211900, 'SC', 'Palhoça');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212007, 'SC', 'Palma Sola');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212056, 'SC', 'Palmeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212106, 'SC', 'Palmitos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212205, 'SC', 'Papanduva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212239, 'SC', 'Paraíso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212254, 'SC', 'Passo de Torres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212270, 'SC', 'Passos Maia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212304, 'SC', 'Paulo Lopes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212403, 'SC', 'Pedras Grandes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212502, 'SC', 'Penha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212601, 'SC', 'Peritiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212650, 'SC', 'Pescaria Brava');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212700, 'SC', 'Petrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212809, 'SC', 'Balneário Piçarras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4212908, 'SC', 'Pinhalzinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213005, 'SC', 'Pinheiro Preto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213104, 'SC', 'Piratuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213153, 'SC', 'Planalto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213203, 'SC', 'Pomerode');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213302, 'SC', 'Ponte Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213351, 'SC', 'Ponte Alta do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213401, 'SC', 'Ponte Serrada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213500, 'SC', 'Porto Belo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213609, 'SC', 'Porto União');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213708, 'SC', 'Pouso Redondo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213807, 'SC', 'Praia Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4213906, 'SC', 'Presidente Castello Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214003, 'SC', 'Presidente Getúlio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214102, 'SC', 'Presidente Nereu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214151, 'SC', 'Princesa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214201, 'SC', 'Quilombo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214300, 'SC', 'Rancho Queimado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214409, 'SC', 'Rio das Antas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214508, 'SC', 'Rio do Campo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214607, 'SC', 'Rio do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214706, 'SC', 'Rio dos Cedros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214805, 'SC', 'Rio do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4214904, 'SC', 'Rio Fortuna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215000, 'SC', 'Rio Negrinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215059, 'SC', 'Rio Rufino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215075, 'SC', 'Riqueza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215109, 'SC', 'Rodeio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215208, 'SC', 'Romelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215307, 'SC', 'Salete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215356, 'SC', 'Saltinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215406, 'SC', 'Salto Veloso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215455, 'SC', 'Sangão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215505, 'SC', 'Santa Cecília');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215554, 'SC', 'Santa Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215604, 'SC', 'Santa Rosa de Lima');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215653, 'SC', 'Santa Rosa do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215679, 'SC', 'Santa Terezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215687, 'SC', 'Santa Terezinha do Progresso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215695, 'SC', 'Santiago do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215703, 'SC', 'Santo Amaro da Imperatriz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215752, 'SC', 'São Bernardino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215802, 'SC', 'São Bento do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4215901, 'SC', 'São Bonifácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216008, 'SC', 'São Carlos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216057, 'SC', 'São Cristóvão do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216107, 'SC', 'São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216206, 'SC', 'São Francisco do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216255, 'SC', 'São João do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216305, 'SC', 'São João Batista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216354, 'SC', 'São João do Itaperiú');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216404, 'SC', 'São João do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216503, 'SC', 'São Joaquim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216602, 'SC', 'São José');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216701, 'SC', 'São José do Cedro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216800, 'SC', 'São José do Cerrito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4216909, 'SC', 'São Lourenço do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217006, 'SC', 'São Ludgero');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217105, 'SC', 'São Martinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217154, 'SC', 'São Miguel da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217204, 'SC', 'São Miguel do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217253, 'SC', 'São Pedro de Alcântara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217303, 'SC', 'Saudades');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217402, 'SC', 'Schroeder');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217501, 'SC', 'Seara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217550, 'SC', 'Serra Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217600, 'SC', 'Siderópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217709, 'SC', 'Sombrio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217758, 'SC', 'Sul Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217808, 'SC', 'Taió');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217907, 'SC', 'Tangará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4217956, 'SC', 'Tigrinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218004, 'SC', 'Tijucas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218103, 'SC', 'Timbé do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218202, 'SC', 'Timbó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218251, 'SC', 'Timbó Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218301, 'SC', 'Três Barras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218350, 'SC', 'Treviso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218400, 'SC', 'Treze de Maio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218509, 'SC', 'Treze Tílias');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218608, 'SC', 'Trombudo Central');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218707, 'SC', 'Tubarão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218756, 'SC', 'Tunápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218806, 'SC', 'Turvo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218855, 'SC', 'União do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218905, 'SC', 'Urubici');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4218954, 'SC', 'Urupema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219002, 'SC', 'Urussanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219101, 'SC', 'Vargeão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219150, 'SC', 'Vargem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219176, 'SC', 'Vargem Bonita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219200, 'SC', 'Vidal Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219309, 'SC', 'Videira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219358, 'SC', 'Vitor Meireles');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219408, 'SC', 'Witmarsum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219507, 'SC', 'Xanxerê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219606, 'SC', 'Xavantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219705, 'SC', 'Xaxim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4219853, 'SC', 'Zortéa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4220000, 'SC', 'Balneário Rincão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300034, 'RS', 'Aceguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300059, 'RS', 'Água Santa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300109, 'RS', 'Agudo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300208, 'RS', 'Ajuricaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300307, 'RS', 'Alecrim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300406, 'RS', 'Alegrete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300455, 'RS', 'Alegria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300471, 'RS', 'Almirante Tamandaré do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300505, 'RS', 'Alpestre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300554, 'RS', 'Alto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300570, 'RS', 'Alto Feliz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300604, 'RS', 'Alvorada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300638, 'RS', 'Amaral Ferrador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300646, 'RS', 'Ametista do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300661, 'RS', 'André da Rocha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300703, 'RS', 'Anta Gorda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300802, 'RS', 'Antônio Prado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300851, 'RS', 'Arambaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300877, 'RS', 'Araricá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4300901, 'RS', 'Aratiba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301008, 'RS', 'Arroio do Meio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301057, 'RS', 'Arroio do Sal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301073, 'RS', 'Arroio do Padre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301107, 'RS', 'Arroio dos Ratos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301206, 'RS', 'Arroio do Tigre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301305, 'RS', 'Arroio Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301404, 'RS', 'Arvorezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301503, 'RS', 'Augusto Pestana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301552, 'RS', 'Áurea');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301602, 'RS', 'Bagé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301636, 'RS', 'Balneário Pinhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301651, 'RS', 'Barão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301701, 'RS', 'Barão de Cotegipe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301750, 'RS', 'Barão do Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301800, 'RS', 'Barracão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301859, 'RS', 'Barra do Guarita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301875, 'RS', 'Barra do Quaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301909, 'RS', 'Barra do Ribeiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301925, 'RS', 'Barra do Rio Azul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4301958, 'RS', 'Barra Funda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302006, 'RS', 'Barros Cassal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302055, 'RS', 'Benjamin Constant do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302105, 'RS', 'Bento Gonçalves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302154, 'RS', 'Boa Vista das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302204, 'RS', 'Boa Vista do Buricá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302220, 'RS', 'Boa Vista do Cadeado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302238, 'RS', 'Boa Vista do Incra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302253, 'RS', 'Boa Vista do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302303, 'RS', 'Bom Jesus');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302352, 'RS', 'Bom Princípio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302378, 'RS', 'Bom Progresso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302402, 'RS', 'Bom Retiro do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302451, 'RS', 'Boqueirão do Leão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302501, 'RS', 'Bossoroca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302584, 'RS', 'Bozano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302600, 'RS', 'Braga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302659, 'RS', 'Brochier');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302709, 'RS', 'Butiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302808, 'RS', 'Caçapava do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4302907, 'RS', 'Cacequi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303004, 'RS', 'Cachoeira do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303103, 'RS', 'Cachoeirinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303202, 'RS', 'Cacique Doble');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303301, 'RS', 'Caibaté');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303400, 'RS', 'Caiçara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303509, 'RS', 'Camaquã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303558, 'RS', 'Camargo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303608, 'RS', 'Cambará do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303673, 'RS', 'Campestre da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303707, 'RS', 'Campina das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303806, 'RS', 'Campinas do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4303905, 'RS', 'Campo Bom');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304002, 'RS', 'Campo Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304101, 'RS', 'Campos Borges');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304200, 'RS', 'Candelária');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304309, 'RS', 'Cândido Godói');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304358, 'RS', 'Candiota');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304408, 'RS', 'Canela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304507, 'RS', 'Canguçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304606, 'RS', 'Canoas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304614, 'RS', 'Canudos do Vale');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304622, 'RS', 'Capão Bonito do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304630, 'RS', 'Capão da Canoa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304655, 'RS', 'Capão do Cipó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304663, 'RS', 'Capão do Leão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304671, 'RS', 'Capivari do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304689, 'RS', 'Capela de Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304697, 'RS', 'Capitão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304705, 'RS', 'Carazinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304713, 'RS', 'Caraá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304804, 'RS', 'Carlos Barbosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304853, 'RS', 'Carlos Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304903, 'RS', 'Casca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4304952, 'RS', 'Caseiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305009, 'RS', 'Catuípe');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305108, 'RS', 'Caxias do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305116, 'RS', 'Centenário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305124, 'RS', 'Cerrito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305132, 'RS', 'Cerro Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305157, 'RS', 'Cerro Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305173, 'RS', 'Cerro Grande do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305207, 'RS', 'Cerro Largo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305306, 'RS', 'Chapada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305355, 'RS', 'Charqueadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305371, 'RS', 'Charrua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305405, 'RS', 'Chiapetta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305439, 'RS', 'Chuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305447, 'RS', 'Chuvisca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305454, 'RS', 'Cidreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305504, 'RS', 'Ciríaco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305587, 'RS', 'Colinas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305603, 'RS', 'Colorado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305702, 'RS', 'Condor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305801, 'RS', 'Constantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305835, 'RS', 'Coqueiro Baixo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305850, 'RS', 'Coqueiros do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305871, 'RS', 'Coronel Barros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305900, 'RS', 'Coronel Bicaco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305934, 'RS', 'Coronel Pilar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305959, 'RS', 'Cotiporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4305975, 'RS', 'Coxilha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306007, 'RS', 'Crissiumal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306056, 'RS', 'Cristal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306072, 'RS', 'Cristal do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306106, 'RS', 'Cruz Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306130, 'RS', 'Cruzaltense');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306205, 'RS', 'Cruzeiro do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306304, 'RS', 'David Canabarro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306320, 'RS', 'Derrubadas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306353, 'RS', 'Dezesseis de Novembro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306379, 'RS', 'Dilermando de Aguiar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306403, 'RS', 'Dois Irmãos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306429, 'RS', 'Dois Irmãos das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306452, 'RS', 'Dois Lajeados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306502, 'RS', 'Dom Feliciano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306551, 'RS', 'Dom Pedro de Alcântara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306601, 'RS', 'Dom Pedrito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306700, 'RS', 'Dona Francisca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306734, 'RS', 'Doutor Maurício Cardoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306759, 'RS', 'Doutor Ricardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306767, 'RS', 'Eldorado do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306809, 'RS', 'Encantado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306908, 'RS', 'Encruzilhada do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306924, 'RS', 'Engenho Velho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306932, 'RS', 'Entre-Ijuís');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306957, 'RS', 'Entre Rios do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4306973, 'RS', 'Erebango');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307005, 'RS', 'Erechim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307054, 'RS', 'Ernestina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307104, 'RS', 'Herval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307203, 'RS', 'Erval Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307302, 'RS', 'Erval Seco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307401, 'RS', 'Esmeralda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307450, 'RS', 'Esperança do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307500, 'RS', 'Espumoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307559, 'RS', 'Estação');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307609, 'RS', 'Estância Velha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307708, 'RS', 'Esteio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307807, 'RS', 'Estrela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307815, 'RS', 'Estrela Velha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307831, 'RS', 'Eugênio de Castro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307864, 'RS', 'Fagundes Varela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4307906, 'RS', 'Farroupilha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308003, 'RS', 'Faxinal do Soturno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308052, 'RS', 'Faxinalzinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308078, 'RS', 'Fazenda Vilanova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308102, 'RS', 'Feliz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308201, 'RS', 'Flores da Cunha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308250, 'RS', 'Floriano Peixoto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308300, 'RS', 'Fontoura Xavier');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308409, 'RS', 'Formigueiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308433, 'RS', 'Forquetinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308458, 'RS', 'Fortaleza dos Valos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308508, 'RS', 'Frederico Westphalen');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308607, 'RS', 'Garibaldi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308656, 'RS', 'Garruchos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308706, 'RS', 'Gaurama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308805, 'RS', 'General Câmara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308854, 'RS', 'Gentil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4308904, 'RS', 'Getúlio Vargas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309001, 'RS', 'Giruá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309050, 'RS', 'Glorinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309100, 'RS', 'Gramado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309126, 'RS', 'Gramado dos Loureiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309159, 'RS', 'Gramado Xavier');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309209, 'RS', 'Gravataí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309258, 'RS', 'Guabiju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309308, 'RS', 'Guaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309407, 'RS', 'Guaporé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309506, 'RS', 'Guarani das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309555, 'RS', 'Harmonia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309571, 'RS', 'Herveiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309605, 'RS', 'Horizontina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309654, 'RS', 'Hulha Negra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309704, 'RS', 'Humaitá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309753, 'RS', 'Ibarama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309803, 'RS', 'Ibiaçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309902, 'RS', 'Ibiraiaras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4309951, 'RS', 'Ibirapuitã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310009, 'RS', 'Ibirubá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310108, 'RS', 'Igrejinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310207, 'RS', 'Ijuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310306, 'RS', 'Ilópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310330, 'RS', 'Imbé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310363, 'RS', 'Imigrante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310405, 'RS', 'Independência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310413, 'RS', 'Inhacorá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310439, 'RS', 'Ipê');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310462, 'RS', 'Ipiranga do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310504, 'RS', 'Iraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310538, 'RS', 'Itaara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310553, 'RS', 'Itacurubi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310579, 'RS', 'Itapuca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310603, 'RS', 'Itaqui');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310652, 'RS', 'Itati');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310702, 'RS', 'Itatiba do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310751, 'RS', 'Ivorá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310801, 'RS', 'Ivoti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310850, 'RS', 'Jaboticaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310876, 'RS', 'Jacuizinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4310900, 'RS', 'Jacutinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311007, 'RS', 'Jaguarão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311106, 'RS', 'Jaguari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311122, 'RS', 'Jaquirana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311130, 'RS', 'Jari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311155, 'RS', 'Jóia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311205, 'RS', 'Júlio de Castilhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311239, 'RS', 'Lagoa Bonita do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311254, 'RS', 'Lagoão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311270, 'RS', 'Lagoa dos Três Cantos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311304, 'RS', 'Lagoa Vermelha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311403, 'RS', 'Lajeado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311429, 'RS', 'Lajeado do Bugre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311502, 'RS', 'Lavras do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311601, 'RS', 'Liberato Salzano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311627, 'RS', 'Lindolfo Collor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311643, 'RS', 'Linha Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311700, 'RS', 'Machadinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311718, 'RS', 'Maçambará');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311734, 'RS', 'Mampituba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311759, 'RS', 'Manoel Viana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311775, 'RS', 'Maquiné');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311791, 'RS', 'Maratá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311809, 'RS', 'Marau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311908, 'RS', 'Marcelino Ramos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4311981, 'RS', 'Mariana Pimentel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312005, 'RS', 'Mariano Moro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312054, 'RS', 'Marques de Souza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312104, 'RS', 'Mata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312138, 'RS', 'Mato Castelhano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312153, 'RS', 'Mato Leitão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312179, 'RS', 'Mato Queimado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312203, 'RS', 'Maximiliano de Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312252, 'RS', 'Minas do Leão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312302, 'RS', 'Miraguaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312351, 'RS', 'Montauri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312377, 'RS', 'Monte Alegre dos Campos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312385, 'RS', 'Monte Belo do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312401, 'RS', 'Montenegro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312427, 'RS', 'Mormaço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312443, 'RS', 'Morrinhos do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312450, 'RS', 'Morro Redondo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312476, 'RS', 'Morro Reuter');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312500, 'RS', 'Mostardas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312609, 'RS', 'Muçum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312617, 'RS', 'Muitos Capões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312625, 'RS', 'Muliterno');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312658, 'RS', 'Não-Me-Toque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312674, 'RS', 'Nicolau Vergueiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312708, 'RS', 'Nonoai');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312757, 'RS', 'Nova Alvorada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312807, 'RS', 'Nova Araçá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312906, 'RS', 'Nova Bassano');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4312955, 'RS', 'Nova Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313003, 'RS', 'Nova Bréscia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313011, 'RS', 'Nova Candelária');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313037, 'RS', 'Nova Esperança do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313060, 'RS', 'Nova Hartz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313086, 'RS', 'Nova Pádua');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313102, 'RS', 'Nova Palma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313201, 'RS', 'Nova Petrópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313300, 'RS', 'Nova Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313334, 'RS', 'Nova Ramada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313359, 'RS', 'Nova Roma do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313375, 'RS', 'Nova Santa Rita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313391, 'RS', 'Novo Cabrais');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313409, 'RS', 'Novo Hamburgo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313425, 'RS', 'Novo Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313441, 'RS', 'Novo Tiradentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313466, 'RS', 'Novo Xingu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313490, 'RS', 'Novo Barreiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313508, 'RS', 'Osório');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313607, 'RS', 'Paim Filho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313656, 'RS', 'Palmares do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313706, 'RS', 'Palmeira das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313805, 'RS', 'Palmitinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313904, 'RS', 'Panambi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4313953, 'RS', 'Pantano Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314001, 'RS', 'Paraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314027, 'RS', 'Paraíso do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314035, 'RS', 'Pareci Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314050, 'RS', 'Parobé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314068, 'RS', 'Passa Sete');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314076, 'RS', 'Passo do Sobrado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314100, 'RS', 'Passo Fundo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314134, 'RS', 'Paulo Bento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314159, 'RS', 'Paverama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314175, 'RS', 'Pedras Altas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314209, 'RS', 'Pedro Osório');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314308, 'RS', 'Pejuçara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314407, 'RS', 'Pelotas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314423, 'RS', 'Picada Café');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314456, 'RS', 'Pinhal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314464, 'RS', 'Pinhal da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314472, 'RS', 'Pinhal Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314498, 'RS', 'Pinheirinho do Vale');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314506, 'RS', 'Pinheiro Machado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314548, 'RS', 'Pinto Bandeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314555, 'RS', 'Pirapó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314605, 'RS', 'Piratini');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314704, 'RS', 'Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314753, 'RS', 'Poço das Antas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314779, 'RS', 'Pontão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314787, 'RS', 'Ponte Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314803, 'RS', 'Portão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4314902, 'RS', 'Porto Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315008, 'RS', 'Porto Lucena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315057, 'RS', 'Porto Mauá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315073, 'RS', 'Porto Vera Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315107, 'RS', 'Porto Xavier');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315131, 'RS', 'Pouso Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315149, 'RS', 'Presidente Lucena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315156, 'RS', 'Progresso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315172, 'RS', 'Protásio Alves');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315206, 'RS', 'Putinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315305, 'RS', 'Quaraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315313, 'RS', 'Quatro Irmãos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315321, 'RS', 'Quevedos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315354, 'RS', 'Quinze de Novembro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315404, 'RS', 'Redentora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315453, 'RS', 'Relvado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315503, 'RS', 'Restinga Sêca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315552, 'RS', 'Rio dos Índios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315602, 'RS', 'Rio Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315701, 'RS', 'Rio Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315750, 'RS', 'Riozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315800, 'RS', 'Roca Sales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315909, 'RS', 'Rodeio Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4315958, 'RS', 'Rolador');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316006, 'RS', 'Rolante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316105, 'RS', 'Ronda Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316204, 'RS', 'Rondinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316303, 'RS', 'Roque Gonzales');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316402, 'RS', 'Rosário do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316428, 'RS', 'Sagrada Família');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316436, 'RS', 'Saldanha Marinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316451, 'RS', 'Salto do Jacuí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316477, 'RS', 'Salvador das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316501, 'RS', 'Salvador do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316600, 'RS', 'Sananduva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316709, 'RS', 'Santa Bárbara do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316733, 'RS', 'Santa Cecília do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316758, 'RS', 'Santa Clara do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316808, 'RS', 'Santa Cruz do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316907, 'RS', 'Santa Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316956, 'RS', 'Santa Maria do Herval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4316972, 'RS', 'Santa Margarida do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317004, 'RS', 'Santana da Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317103, 'RS', 'Sant''Ana do Livramento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317202, 'RS', 'Santa Rosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317251, 'RS', 'Santa Tereza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317301, 'RS', 'Santa Vitória do Palmar');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317400, 'RS', 'Santiago');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317509, 'RS', 'Santo Ângelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317558, 'RS', 'Santo Antônio do Palma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317608, 'RS', 'Santo Antônio da Patrulha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317707, 'RS', 'Santo Antônio das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317756, 'RS', 'Santo Antônio do Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317806, 'RS', 'Santo Augusto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317905, 'RS', 'Santo Cristo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4317954, 'RS', 'Santo Expedito do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318002, 'RS', 'São Borja');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318051, 'RS', 'São Domingos do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318101, 'RS', 'São Francisco de Assis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318200, 'RS', 'São Francisco de Paula');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318309, 'RS', 'São Gabriel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318408, 'RS', 'São Jerônimo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318424, 'RS', 'São João da Urtiga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318432, 'RS', 'São João do Polêsine');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318440, 'RS', 'São Jorge');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318457, 'RS', 'São José das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318465, 'RS', 'São José do Herval');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318481, 'RS', 'São José do Hortêncio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318499, 'RS', 'São José do Inhacorá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318507, 'RS', 'São José do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318606, 'RS', 'São José do Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318614, 'RS', 'São José do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318622, 'RS', 'São José dos Ausentes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318705, 'RS', 'São Leopoldo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318804, 'RS', 'São Lourenço do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4318903, 'RS', 'São Luiz Gonzaga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319000, 'RS', 'São Marcos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319109, 'RS', 'São Martinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319125, 'RS', 'São Martinho da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319158, 'RS', 'São Miguel das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319208, 'RS', 'São Nicolau');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319307, 'RS', 'São Paulo das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319356, 'RS', 'São Pedro da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319364, 'RS', 'São Pedro das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319372, 'RS', 'São Pedro do Butiá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319406, 'RS', 'São Pedro do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319505, 'RS', 'São Sebastião do Caí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319604, 'RS', 'São Sepé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319703, 'RS', 'São Valentim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319711, 'RS', 'São Valentim do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319737, 'RS', 'São Valério do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319752, 'RS', 'São Vendelino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319802, 'RS', 'São Vicente do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4319901, 'RS', 'Sapiranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320008, 'RS', 'Sapucaia do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320107, 'RS', 'Sarandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320206, 'RS', 'Seberi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320230, 'RS', 'Sede Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320263, 'RS', 'Segredo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320305, 'RS', 'Selbach');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320321, 'RS', 'Senador Salgado Filho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320354, 'RS', 'Sentinela do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320404, 'RS', 'Serafina Corrêa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320453, 'RS', 'Sério');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320503, 'RS', 'Sertão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320552, 'RS', 'Sertão Santana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320578, 'RS', 'Sete de Setembro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320602, 'RS', 'Severiano de Almeida');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320651, 'RS', 'Silveira Martins');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320677, 'RS', 'Sinimbu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320701, 'RS', 'Sobradinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320800, 'RS', 'Soledade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320859, 'RS', 'Tabaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4320909, 'RS', 'Tapejara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321006, 'RS', 'Tapera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321105, 'RS', 'Tapes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321204, 'RS', 'Taquara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321303, 'RS', 'Taquari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321329, 'RS', 'Taquaruçu do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321352, 'RS', 'Tavares');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321402, 'RS', 'Tenente Portela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321436, 'RS', 'Terra de Areia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321451, 'RS', 'Teutônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321469, 'RS', 'Tio Hugo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321477, 'RS', 'Tiradentes do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321493, 'RS', 'Toropi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321501, 'RS', 'Torres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321600, 'RS', 'Tramandaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321626, 'RS', 'Travesseiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321634, 'RS', 'Três Arroios');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321667, 'RS', 'Três Cachoeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321709, 'RS', 'Três Coroas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321808, 'RS', 'Três de Maio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321832, 'RS', 'Três Forquilhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321857, 'RS', 'Três Palmeiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321907, 'RS', 'Três Passos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4321956, 'RS', 'Trindade do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322004, 'RS', 'Triunfo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322103, 'RS', 'Tucunduva');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322152, 'RS', 'Tunas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322186, 'RS', 'Tupanci do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322202, 'RS', 'Tupanciretã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322251, 'RS', 'Tupandi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322301, 'RS', 'Tuparendi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322327, 'RS', 'Turuçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322343, 'RS', 'Ubiretama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322350, 'RS', 'União da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322376, 'RS', 'Unistalda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322400, 'RS', 'Uruguaiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322509, 'RS', 'Vacaria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322525, 'RS', 'Vale Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322533, 'RS', 'Vale do Sol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322541, 'RS', 'Vale Real');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322558, 'RS', 'Vanini');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322608, 'RS', 'Venâncio Aires');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322707, 'RS', 'Vera Cruz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322806, 'RS', 'Veranópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322855, 'RS', 'Vespasiano Corrêa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4322905, 'RS', 'Viadutos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323002, 'RS', 'Viamão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323101, 'RS', 'Vicente Dutra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323200, 'RS', 'Victor Graeff');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323309, 'RS', 'Vila Flores');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323358, 'RS', 'Vila Lângaro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323408, 'RS', 'Vila Maria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323457, 'RS', 'Vila Nova do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323507, 'RS', 'Vista Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323606, 'RS', 'Vista Alegre do Prata');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323705, 'RS', 'Vista Gaúcha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323754, 'RS', 'Vitória das Missões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323770, 'RS', 'Westfália');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (4323804, 'RS', 'Xangri-lá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000203, 'MS', 'Água Clara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000252, 'MS', 'Alcinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000609, 'MS', 'Amambai');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000708, 'MS', 'Anastácio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000807, 'MS', 'Anaurilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000856, 'MS', 'Angélica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5000906, 'MS', 'Antônio João');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5001003, 'MS', 'Aparecida do Taboado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5001102, 'MS', 'Aquidauana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5001243, 'MS', 'Aral Moreira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5001508, 'MS', 'Bandeirantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5001904, 'MS', 'Bataguassu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002001, 'MS', 'Batayporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002100, 'MS', 'Bela Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002159, 'MS', 'Bodoquena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002209, 'MS', 'Bonito');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002308, 'MS', 'Brasilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002407, 'MS', 'Caarapó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002605, 'MS', 'Camapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002704, 'MS', 'Campo Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002803, 'MS', 'Caracol');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002902, 'MS', 'Cassilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5002951, 'MS', 'Chapadão do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003108, 'MS', 'Corguinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003157, 'MS', 'Coronel Sapucaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003207, 'MS', 'Corumbá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003256, 'MS', 'Costa Rica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003306, 'MS', 'Coxim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003454, 'MS', 'Deodápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003488, 'MS', 'Dois Irmãos do Buriti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003504, 'MS', 'Douradina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003702, 'MS', 'Dourados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003751, 'MS', 'Eldorado');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003801, 'MS', 'Fátima do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5003900, 'MS', 'Figueirão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004007, 'MS', 'Glória de Dourados');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004106, 'MS', 'Guia Lopes da Laguna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004304, 'MS', 'Iguatemi');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004403, 'MS', 'Inocência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004502, 'MS', 'Itaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004601, 'MS', 'Itaquiraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004700, 'MS', 'Ivinhema');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004809, 'MS', 'Japorã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5004908, 'MS', 'Jaraguari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005004, 'MS', 'Jardim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005103, 'MS', 'Jateí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005152, 'MS', 'Juti');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005202, 'MS', 'Ladário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005251, 'MS', 'Laguna Carapã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005400, 'MS', 'Maracaju');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005608, 'MS', 'Miranda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005681, 'MS', 'Mundo Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005707, 'MS', 'Naviraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5005806, 'MS', 'Nioaque');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006002, 'MS', 'Nova Alvorada do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006200, 'MS', 'Nova Andradina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006259, 'MS', 'Novo Horizonte do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006275, 'MS', 'Paraíso das Águas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006309, 'MS', 'Paranaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006358, 'MS', 'Paranhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006408, 'MS', 'Pedro Gomes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006606, 'MS', 'Ponta Porã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5006903, 'MS', 'Porto Murtinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007109, 'MS', 'Ribas do Rio Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007208, 'MS', 'Rio Brilhante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007307, 'MS', 'Rio Negro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007406, 'MS', 'Rio Verde de Mato Grosso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007505, 'MS', 'Rochedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007554, 'MS', 'Santa Rita do Pardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007695, 'MS', 'São Gabriel do Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007703, 'MS', 'Sete Quedas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007802, 'MS', 'Selvíria');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007901, 'MS', 'Sidrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007935, 'MS', 'Sonora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007950, 'MS', 'Tacuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5007976, 'MS', 'Taquarussu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5008008, 'MS', 'Terenos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5008305, 'MS', 'Três Lagoas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5008404, 'MS', 'Vicentina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100102, 'MT', 'Acorizal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100201, 'MT', 'Água Boa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100250, 'MT', 'Alta Floresta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100300, 'MT', 'Alto Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100359, 'MT', 'Alto Boa Vista');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100409, 'MT', 'Alto Garças');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100508, 'MT', 'Alto Paraguai');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100607, 'MT', 'Alto Taquari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5100805, 'MT', 'Apiacás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101001, 'MT', 'Araguaiana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101209, 'MT', 'Araguainha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101258, 'MT', 'Araputanga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101308, 'MT', 'Arenápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101407, 'MT', 'Aripuanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101605, 'MT', 'Barão de Melgaço');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101704, 'MT', 'Barra do Bugres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101803, 'MT', 'Barra do Garças');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101837, 'MT', 'Boa Esperança do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101852, 'MT', 'Bom Jesus do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5101902, 'MT', 'Brasnorte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102504, 'MT', 'Cáceres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102603, 'MT', 'Campinápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102637, 'MT', 'Campo Novo do Parecis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102678, 'MT', 'Campo Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102686, 'MT', 'Campos de Júlio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102694, 'MT', 'Canabrava do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102702, 'MT', 'Canarana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102793, 'MT', 'Carlinda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5102850, 'MT', 'Castanheira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103007, 'MT', 'Chapada dos Guimarães');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103056, 'MT', 'Cláudia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103106, 'MT', 'Cocalinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103205, 'MT', 'Colíder');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103254, 'MT', 'Colniza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103304, 'MT', 'Comodoro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103353, 'MT', 'Confresa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103361, 'MT', 'Conquista D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103379, 'MT', 'Cotriguaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103403, 'MT', 'Cuiabá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103437, 'MT', 'Curvelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103452, 'MT', 'Denise');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103502, 'MT', 'Diamantino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103601, 'MT', 'Dom Aquino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103700, 'MT', 'Feliz Natal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103809, 'MT', 'Figueirópolis D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103858, 'MT', 'Gaúcha do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103908, 'MT', 'General Carneiro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5103957, 'MT', 'Glória D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104104, 'MT', 'Guarantã do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104203, 'MT', 'Guiratinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104500, 'MT', 'Indiavaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104526, 'MT', 'Ipiranga do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104542, 'MT', 'Itanhangá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104559, 'MT', 'Itaúba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104609, 'MT', 'Itiquira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104807, 'MT', 'Jaciara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5104906, 'MT', 'Jangada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105002, 'MT', 'Jauru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105101, 'MT', 'Juara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105150, 'MT', 'Juína');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105176, 'MT', 'Juruena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105200, 'MT', 'Juscimeira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105234, 'MT', 'Lambari D''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105259, 'MT', 'Lucas do Rio Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105309, 'MT', 'Luciara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105507, 'MT', 'Vila Bela da Santíssima Trindade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105580, 'MT', 'Marcelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105606, 'MT', 'Matupá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105622, 'MT', 'Mirassol d''Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5105903, 'MT', 'Nobres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106000, 'MT', 'Nortelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106109, 'MT', 'Nossa Senhora do Livramento');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106158, 'MT', 'Nova Bandeirantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106174, 'MT', 'Nova Nazaré');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106182, 'MT', 'Nova Lacerda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106190, 'MT', 'Nova Santa Helena');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106208, 'MT', 'Nova Brasilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106216, 'MT', 'Nova Canaã do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106224, 'MT', 'Nova Mutum');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106232, 'MT', 'Nova Olímpia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106240, 'MT', 'Nova Ubiratã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106257, 'MT', 'Nova Xavantina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106265, 'MT', 'Novo Mundo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106273, 'MT', 'Novo Horizonte do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106281, 'MT', 'Novo São Joaquim');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106299, 'MT', 'Paranaíta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106307, 'MT', 'Paranatinga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106315, 'MT', 'Novo Santo Antônio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106372, 'MT', 'Pedra Preta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106422, 'MT', 'Peixoto de Azevedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106455, 'MT', 'Planalto da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106505, 'MT', 'Poconé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106653, 'MT', 'Pontal do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106703, 'MT', 'Ponte Branca');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106752, 'MT', 'Pontes e Lacerda');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106778, 'MT', 'Porto Alegre do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106802, 'MT', 'Porto dos Gaúchos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106828, 'MT', 'Porto Esperidião');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5106851, 'MT', 'Porto Estrela');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107008, 'MT', 'Poxoréu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107040, 'MT', 'Primavera do Leste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107065, 'MT', 'Querência');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107107, 'MT', 'São José dos Quatro Marcos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107156, 'MT', 'Reserva do Cabaçal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107180, 'MT', 'Ribeirão Cascalheira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107198, 'MT', 'Ribeirãozinho');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107206, 'MT', 'Rio Branco');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107248, 'MT', 'Santa Carmem');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107263, 'MT', 'Santo Afonso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107297, 'MT', 'São José do Povo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107305, 'MT', 'São José do Rio Claro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107354, 'MT', 'São José do Xingu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107404, 'MT', 'São Pedro da Cipa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107578, 'MT', 'Rondolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107602, 'MT', 'Rondonópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107701, 'MT', 'Rosário Oeste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107743, 'MT', 'Santa Cruz do Xingu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107750, 'MT', 'Salto do Céu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107768, 'MT', 'Santa Rita do Trivelato');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107776, 'MT', 'Santa Terezinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107792, 'MT', 'Santo Antônio do Leste');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107800, 'MT', 'Santo Antônio de Leverger');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107859, 'MT', 'São Félix do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107875, 'MT', 'Sapezal');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107883, 'MT', 'Serra Nova Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107909, 'MT', 'Sinop');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107925, 'MT', 'Sorriso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107941, 'MT', 'Tabaporã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5107958, 'MT', 'Tangará da Serra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108006, 'MT', 'Tapurah');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108055, 'MT', 'Terra Nova do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108105, 'MT', 'Tesouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108204, 'MT', 'Torixoréu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108303, 'MT', 'União do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108352, 'MT', 'Vale de São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108402, 'MT', 'Várzea Grande');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108501, 'MT', 'Vera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108600, 'MT', 'Vila Rica');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108808, 'MT', 'Nova Guarita');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108857, 'MT', 'Nova Marilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108907, 'MT', 'Nova Maringá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5108956, 'MT', 'Nova Monte Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200050, 'GO', 'Abadia de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200100, 'GO', 'Abadiânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200134, 'GO', 'Acreúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200159, 'GO', 'Adelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200175, 'GO', 'Água Fria de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200209, 'GO', 'Água Limpa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200258, 'GO', 'Águas Lindas de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200308, 'GO', 'Alexânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200506, 'GO', 'Aloândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200555, 'GO', 'Alto Horizonte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200605, 'GO', 'Alto Paraíso de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200803, 'GO', 'Alvorada do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200829, 'GO', 'Amaralina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200852, 'GO', 'Americano do Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5200902, 'GO', 'Amorinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201108, 'GO', 'Anápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201207, 'GO', 'Anhanguera');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201306, 'GO', 'Anicuns');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201405, 'GO', 'Aparecida de Goiânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201454, 'GO', 'Aparecida do Rio Doce');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201504, 'GO', 'Aporé');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201603, 'GO', 'Araçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201702, 'GO', 'Aragarças');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5201801, 'GO', 'Aragoiânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5202155, 'GO', 'Araguapaz');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5202353, 'GO', 'Arenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5202502, 'GO', 'Aruanã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5202601, 'GO', 'Aurilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5202809, 'GO', 'Avelinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203104, 'GO', 'Baliza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203203, 'GO', 'Barro Alto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203302, 'GO', 'Bela Vista de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203401, 'GO', 'Bom Jardim de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203500, 'GO', 'Bom Jesus de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203559, 'GO', 'Bonfinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203575, 'GO', 'Bonópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203609, 'GO', 'Brazabrantes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203807, 'GO', 'Britânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203906, 'GO', 'Buriti Alegre');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203939, 'GO', 'Buriti de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5203962, 'GO', 'Buritinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204003, 'GO', 'Cabeceiras');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204102, 'GO', 'Cachoeira Alta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204201, 'GO', 'Cachoeira de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204250, 'GO', 'Cachoeira Dourada');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204300, 'GO', 'Caçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204409, 'GO', 'Caiapônia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204508, 'GO', 'Caldas Novas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204557, 'GO', 'Caldazinha');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204607, 'GO', 'Campestre de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204656, 'GO', 'Campinaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204706, 'GO', 'Campinorte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204805, 'GO', 'Campo Alegre de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204854, 'GO', 'Campo Limpo de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204904, 'GO', 'Campos Belos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5204953, 'GO', 'Campos Verdes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205000, 'GO', 'Carmo do Rio Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205059, 'GO', 'Castelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205109, 'GO', 'Catalão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205208, 'GO', 'Caturaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205307, 'GO', 'Cavalcante');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205406, 'GO', 'Ceres');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205455, 'GO', 'Cezarina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205471, 'GO', 'Chapadão do Céu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205497, 'GO', 'Cidade Ocidental');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205513, 'GO', 'Cocalzinho de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205521, 'GO', 'Colinas do Sul');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205703, 'GO', 'Córrego do Ouro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205802, 'GO', 'Corumbá de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5205901, 'GO', 'Corumbaíba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206206, 'GO', 'Cristalina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206305, 'GO', 'Cristianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206404, 'GO', 'Crixás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206503, 'GO', 'Cromínia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206602, 'GO', 'Cumari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206701, 'GO', 'Damianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206800, 'GO', 'Damolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5206909, 'GO', 'Davinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207105, 'GO', 'Diorama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207253, 'GO', 'Doverlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207352, 'GO', 'Edealina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207402, 'GO', 'Edéia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207501, 'GO', 'Estrela do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207535, 'GO', 'Faina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207600, 'GO', 'Fazenda Nova');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207808, 'GO', 'Firminópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5207907, 'GO', 'Flores de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208004, 'GO', 'Formosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208103, 'GO', 'Formoso');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208152, 'GO', 'Gameleira de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208301, 'GO', 'Divinópolis de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208400, 'GO', 'Goianápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208509, 'GO', 'Goiandira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208608, 'GO', 'Goianésia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208707, 'GO', 'Goiânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208806, 'GO', 'Goianira');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5208905, 'GO', 'Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209101, 'GO', 'Goiatuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209150, 'GO', 'Gouvelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209200, 'GO', 'Guapó');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209291, 'GO', 'Guaraíta');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209408, 'GO', 'Guarani de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209457, 'GO', 'Guarinos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209606, 'GO', 'Heitoraí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209705, 'GO', 'Hidrolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209804, 'GO', 'Hidrolina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209903, 'GO', 'Iaciara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209937, 'GO', 'Inaciolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5209952, 'GO', 'Indiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210000, 'GO', 'Inhumas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210109, 'GO', 'Ipameri');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210158, 'GO', 'Ipiranga de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210208, 'GO', 'Iporá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210307, 'GO', 'Israelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210406, 'GO', 'Itaberaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210562, 'GO', 'Itaguari');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210604, 'GO', 'Itaguaru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210802, 'GO', 'Itajá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5210901, 'GO', 'Itapaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211008, 'GO', 'Itapirapuã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211206, 'GO', 'Itapuranga');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211305, 'GO', 'Itarumã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211404, 'GO', 'Itauçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211503, 'GO', 'Itumbiara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211602, 'GO', 'Ivolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211701, 'GO', 'Jandaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211800, 'GO', 'Jaraguá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5211909, 'GO', 'Jataí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212006, 'GO', 'Jaupaci');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212055, 'GO', 'Jesúpolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212105, 'GO', 'Joviânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212204, 'GO', 'Jussara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212253, 'GO', 'Lagoa Santa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212303, 'GO', 'Leopoldo de Bulhões');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212501, 'GO', 'Luziânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212600, 'GO', 'Mairipotaba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212709, 'GO', 'Mambaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212808, 'GO', 'Mara Rosa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212907, 'GO', 'Marzagão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5212956, 'GO', 'Matrinchã');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213004, 'GO', 'Maurilândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213053, 'GO', 'Mimoso de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213087, 'GO', 'Minaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213103, 'GO', 'Mineiros');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213400, 'GO', 'Moiporá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213509, 'GO', 'Monte Alegre de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213707, 'GO', 'Montes Claros de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213756, 'GO', 'Montividiu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213772, 'GO', 'Montividiu do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213806, 'GO', 'Morrinhos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213855, 'GO', 'Morro Agudo de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5213905, 'GO', 'Mossâmedes');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214002, 'GO', 'Mozarlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214051, 'GO', 'Mundo Novo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214101, 'GO', 'Mutunópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214408, 'GO', 'Nazário');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214507, 'GO', 'Nerópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214606, 'GO', 'Niquelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214705, 'GO', 'Nova América');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214804, 'GO', 'Nova Aurora');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214838, 'GO', 'Nova Crixás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214861, 'GO', 'Nova Glória');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214879, 'GO', 'Nova Iguaçu de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5214903, 'GO', 'Nova Roma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215009, 'GO', 'Nova Veneza');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215207, 'GO', 'Novo Brasil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215231, 'GO', 'Novo Gama');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215256, 'GO', 'Novo Planalto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215306, 'GO', 'Orizona');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215405, 'GO', 'Ouro Verde de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215504, 'GO', 'Ouvidor');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215603, 'GO', 'Padre Bernardo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215652, 'GO', 'Palestina de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215702, 'GO', 'Palmeiras de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215801, 'GO', 'Palmelo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5215900, 'GO', 'Palminópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216007, 'GO', 'Panamá');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216304, 'GO', 'Paranaiguara');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216403, 'GO', 'Paraúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216452, 'GO', 'Perolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216809, 'GO', 'Petrolina de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5216908, 'GO', 'Pilar de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217104, 'GO', 'Piracanjuba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217203, 'GO', 'Piranhas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217302, 'GO', 'Pirenópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217401, 'GO', 'Pires do Rio');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217609, 'GO', 'Planaltina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5217708, 'GO', 'Pontalina');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218003, 'GO', 'Porangatu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218052, 'GO', 'Porteirão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218102, 'GO', 'Portelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218300, 'GO', 'Posse');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218391, 'GO', 'Professor Jamil');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218508, 'GO', 'Quirinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218607, 'GO', 'Rialma');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218706, 'GO', 'Rianápolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218789, 'GO', 'Rio Quente');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218805, 'GO', 'Rio Verde');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5218904, 'GO', 'Rubiataba');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219001, 'GO', 'Sanclerlândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219100, 'GO', 'Santa Bárbara de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219209, 'GO', 'Santa Cruz de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219258, 'GO', 'Santa Fé de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219308, 'GO', 'Santa Helena de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219357, 'GO', 'Santa Isabel');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219407, 'GO', 'Santa Rita do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219456, 'GO', 'Santa Rita do Novo Destino');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219506, 'GO', 'Santa Rosa de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219605, 'GO', 'Santa Tereza de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219704, 'GO', 'Santa Terezinha de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219712, 'GO', 'Santo Antônio da Barra');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219738, 'GO', 'Santo Antônio de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219753, 'GO', 'Santo Antônio do Descoberto');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219803, 'GO', 'São Domingos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5219902, 'GO', 'São Francisco de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220009, 'GO', 'São João d''Aliança');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220058, 'GO', 'São João da Paraúna');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220108, 'GO', 'São Luís de Montes Belos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220157, 'GO', 'São Luiz do Norte');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220207, 'GO', 'São Miguel do Araguaia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220264, 'GO', 'São Miguel do Passa Quatro');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220280, 'GO', 'São Patrício');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220405, 'GO', 'São Simão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220454, 'GO', 'Senador Canedo');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220504, 'GO', 'Serranópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220603, 'GO', 'Silvânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220686, 'GO', 'Simolândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5220702, 'GO', 'Sítio d''Abadia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221007, 'GO', 'Taquaral de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221080, 'GO', 'Teresina de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221197, 'GO', 'Terezópolis de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221304, 'GO', 'Três Ranchos');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221403, 'GO', 'Trindade');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221452, 'GO', 'Trombas');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221502, 'GO', 'Turvânia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221551, 'GO', 'Turvelândia');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221577, 'GO', 'Uirapuru');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221601, 'GO', 'Uruaçu');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221700, 'GO', 'Uruana');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221809, 'GO', 'Urutaí');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221858, 'GO', 'Valparaíso de Goiás');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5221908, 'GO', 'Varjão');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5222005, 'GO', 'Vianópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5222054, 'GO', 'Vicentinópolis');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5222203, 'GO', 'Vila Boa');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5222302, 'GO', 'Vila Propício');
INSERT INTO public.ibge_municipios (codigo_ibge, uf, nome) VALUES (5300108, 'DF', 'Brasília');


--
-- Data for Name: permissions; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.permissions (id, code, description) VALUES ('3663597b-3f63-49b1-8633-6aa68059b20b', 'tenant.read', 'Ver dados do tenant');
INSERT INTO public.permissions (id, code, description) VALUES ('bc303ed2-56c5-4da6-8cad-059951cbcd8a', 'tenant.update', 'Editar tenant');
INSERT INTO public.permissions (id, code, description) VALUES ('36996d2c-0fc4-4a8a-8547-d0f376e81ec5', 'user.create', 'Criar usuários');
INSERT INTO public.permissions (id, code, description) VALUES ('5b665a9f-6835-46d0-a5a2-152826a008f7', 'user.read', 'Ver usuários');
INSERT INTO public.permissions (id, code, description) VALUES ('69f20212-be0f-401f-8772-5aa8265c07b1', 'user.update', 'Editar usuários');
INSERT INTO public.permissions (id, code, description) VALUES ('97340aa4-f1b8-41d4-82fd-978d0b7455e7', 'user.deactivate', 'Desativar usuários');
INSERT INTO public.permissions (id, code, description) VALUES ('a3e78c1e-4f0f-46ec-9648-895d35f08551', 'driver.create', 'Criar motoristas');
INSERT INTO public.permissions (id, code, description) VALUES ('d7b58dee-0415-49aa-807e-ead1c465799b', 'driver.read', 'Ver motoristas');
INSERT INTO public.permissions (id, code, description) VALUES ('2a858238-8eb1-4ee8-b1af-7772b746f90b', 'driver.deactivate', 'Desativar motoristas');
INSERT INTO public.permissions (id, code, description) VALUES ('753203f6-afa1-4496-b1f7-e2bc7ca85085', 'driver.manage', 'Gerir credenciais do motorista');
INSERT INTO public.permissions (id, code, description) VALUES ('14128b80-0f5b-4b58-98b1-761f83f25f4c', 'passenger.create', 'Criar passageiros');
INSERT INTO public.permissions (id, code, description) VALUES ('76229b53-2dfd-4e94-8c6f-4470ee9ccebf', 'passenger.read', 'Ver passageiros');
INSERT INTO public.permissions (id, code, description) VALUES ('b3a9ba06-53e4-4f18-83ee-5e8c2872597c', 'passenger.deactivate', 'Desativar passageiros');
INSERT INTO public.permissions (id, code, description) VALUES ('55428ba5-ae8f-43cc-8235-560f8c37a0a8', 'vehicle.create', 'Criar veículos');
INSERT INTO public.permissions (id, code, description) VALUES ('a977bef3-8a90-4700-9667-69a74b7aa891', 'vehicle.read', 'Ver veículos');
INSERT INTO public.permissions (id, code, description) VALUES ('c944ca52-087e-4bc4-840e-c3048d957df9', 'vehicle.update', 'Editar veículos');
INSERT INTO public.permissions (id, code, description) VALUES ('7170296e-ad45-49ef-a04a-60d6b2635ddb', 'vehicle.deactivate', 'Desativar veículos');
INSERT INTO public.permissions (id, code, description) VALUES ('57e9abb0-2690-4018-abcc-3d19e627b796', 'route.create', 'Criar rotas');
INSERT INTO public.permissions (id, code, description) VALUES ('dd5e959b-76e9-4643-99f5-8319250c74de', 'route.read', 'Ver rotas');
INSERT INTO public.permissions (id, code, description) VALUES ('0031518c-5da9-4614-8a62-75d5e4a8c273', 'route.update', 'Editar rotas');
INSERT INTO public.permissions (id, code, description) VALUES ('cac181fe-68ba-4826-88d3-7c9f72ba6cc9', 'route.deactivate', 'Desativar rotas');
INSERT INTO public.permissions (id, code, description) VALUES ('1c1878d5-f019-4a50-bf34-c84a8e5a146b', 'cost.fuel.create', 'Lançar abastecimento');
INSERT INTO public.permissions (id, code, description) VALUES ('04edc53f-0830-46dc-8c3c-f7a2cd588b4a', 'cost.maintenance.create', 'Lançar manutenção');
INSERT INTO public.permissions (id, code, description) VALUES ('43ffb232-f993-4e61-8379-35527eece4a6', 'cost.fixed.create', 'Lançar custos fixos');
INSERT INTO public.permissions (id, code, description) VALUES ('dd3601af-197f-42bf-8d82-bc1d097eca79', 'cost.read', 'Ver custos operacionais');
INSERT INTO public.permissions (id, code, description) VALUES ('81f10365-f768-40e4-811f-253fff68109b', 'cost.reversal.create', 'Criar estorno');
INSERT INTO public.permissions (id, code, description) VALUES ('e7c0903c-0b9e-4b2d-9406-e36cdfc4017f', 'revenue.read', 'Ver receita/margem');
INSERT INTO public.permissions (id, code, description) VALUES ('0553ed8b-ee7c-4754-b006-6423fe61cb89', 'revenue.manage', 'Gerir ContratoReceita');
INSERT INTO public.permissions (id, code, description) VALUES ('82727b45-8eda-44a1-9f83-be3b42bc4bdf', 'consolidation.execute', 'Executar consolidação');
INSERT INTO public.permissions (id, code, description) VALUES ('9752d1af-48c1-4a20-97df-beb0ea7e5035', 'simulation.request', 'Solicitar simulação');
INSERT INTO public.permissions (id, code, description) VALUES ('e8be1dd0-e481-4623-ae03-32a61788e65e', 'recommendation.read', 'Ver recomendações/insights');
INSERT INTO public.permissions (id, code, description) VALUES ('b43dfeac-1985-4a6c-a80d-7b341ce3fdc0', 'monitoring.read', 'Ver monitoramento');
INSERT INTO public.permissions (id, code, description) VALUES ('49bef491-d174-4e3e-9d3f-f44031695248', 'dashboard.read', 'Ver dashboard');
INSERT INTO public.permissions (id, code, description) VALUES ('fb12d9fb-26c5-4b4f-825e-489337aef7ba', 'dashboard.financial', 'Ver dashboard com margem');
INSERT INTO public.permissions (id, code, description) VALUES ('73442b32-d026-422f-a1d1-1e3372d163e9', 'import.execute', 'Executar importação');
INSERT INTO public.permissions (id, code, description) VALUES ('b8659986-2fde-4c5e-84d8-f05e00409745', 'audit.read', 'Ver auditoria');
INSERT INTO public.permissions (id, code, description) VALUES ('d1752108-2581-41c4-b7b3-c57118f1bb92', 'journey.manage', 'Gerenciar jornada (driver)');
INSERT INTO public.permissions (id, code, description) VALUES ('2d907640-b5d9-4772-9931-e140baa0b84f', 'tracking.read', 'Ver posição/ETA (passenger)');
INSERT INTO public.permissions (id, code, description) VALUES ('5767e5fc-bf45-46c3-9e67-c9a8f7734e29', 'vehicle.manage', 'Alterar status operacional do veículo');
INSERT INTO public.permissions (id, code, description) VALUES ('4e8f78e0-32ab-464e-8738-a8f14558a0d0', 'cost.fixed.read', 'Ver custos fixos por veículo');
INSERT INTO public.permissions (id, code, description) VALUES ('346b9915-bf10-49f4-806b-2d2cd236e857', 'cost.fixed.update', 'Editar custos fixos');
INSERT INTO public.permissions (id, code, description) VALUES ('f19024d1-8017-4074-b021-1c92880b13a0', 'cost.fixed.manage', 'Encerrar custos fixos');
INSERT INTO public.permissions (id, code, description) VALUES ('1cc4e93d-2427-439b-afbb-ebd336b22bca', 'driver.update', 'Editar dados cadastrais do motorista');
INSERT INTO public.permissions (id, code, description) VALUES ('660809c7-4d1e-4a40-bbf3-c6d23252430d', 'cost.driver.read', 'Ver custos mensais do motorista');
INSERT INTO public.permissions (id, code, description) VALUES ('7a7ac8d9-69b9-4978-96fc-0235e6a27e11', 'cost.driver.create', 'Lançar custo mensal do motorista');
INSERT INTO public.permissions (id, code, description) VALUES ('3495c08c-fd75-488a-a367-782d8974f527', 'cost.driver.correct', 'Corrigir custo mensal (ledger)');
INSERT INTO public.permissions (id, code, description) VALUES ('4588f01d-9fd5-4f06-ae1d-2f60d15cecfe', 'route.publish', 'Publicar rotas e aprovar excedente de duração estimada');
INSERT INTO public.permissions (id, code, description) VALUES ('c87ff371-9d24-47d9-a519-e5c898106e45', 'passenger.update', 'Atualizar passageiros e mover entre pontos de coleta');
INSERT INTO public.permissions (id, code, description) VALUES ('3f90e072-b362-4a32-968e-fef0ef56cbcf', 'passenger.manage', 'Gerir ativação, reordenar pontos e estado de pontos de coleta');
INSERT INTO public.permissions (id, code, description) VALUES ('267379c7-50e2-492d-b97a-357e26302245', 'tenant.create', 'Criar tenant (apenas plataforma)');
INSERT INTO public.permissions (id, code, description) VALUES ('d5bfe441-612f-434d-b465-77f96fb93d24', 'tenant.manage', 'Editar tenant e configurações');
INSERT INTO public.permissions (id, code, description) VALUES ('639927ca-1860-4b43-bb3f-59562b75c937', 'revenue_contract.values.read', 'Ver valores monetários do contrato de receita (unit_value / global_value)');
INSERT INTO public.permissions (id, code, description) VALUES ('8604e292-55d3-4975-95d2-39d09b85d945', 'client.read', 'Ver clientes (fábricas / locais de trabalho)');
INSERT INTO public.permissions (id, code, description) VALUES ('3a2f9afa-3213-41b8-9cac-6a3a2afc4834', 'client.create', 'Criar clientes');
INSERT INTO public.permissions (id, code, description) VALUES ('ca32972a-3529-451b-8c9f-0423ed4d6214', 'client.update', 'Editar clientes');
INSERT INTO public.permissions (id, code, description) VALUES ('a20d52a9-b8c4-4a3b-9b91-9c11066e6353', 'client.manage', 'Gerir clientes (ativar/desativar)');
INSERT INTO public.permissions (id, code, description) VALUES ('7c1d5fac-7cff-46eb-badb-95ae9276789a', 'route.generate', 'Disparar motor de geração/encaixe de rotas e regenerar propostas');
INSERT INTO public.permissions (id, code, description) VALUES ('e0ff6bc6-e9fb-41c6-a806-b6e9bf3a37a4', 'route.approve_proposal', 'Aprovar rota em estado de proposta (Proposta de Rota → operacional)');
INSERT INTO public.permissions (id, code, description) VALUES ('1f6e30f0-4675-4f9a-91d5-222e5697c1d1', 'route.reject_proposal', 'Rejeitar rota em estado de proposta (sem persistência de motivo)');
INSERT INTO public.permissions (id, code, description) VALUES ('5ae5c841-a842-4909-9f21-bae630949dc4', 'route.reorder_stops', 'Reordenar paradas na rota (motor 6.2)');
INSERT INTO public.permissions (id, code, description) VALUES ('4023f8ea-3161-4412-9ae0-661f5d489dfe', 'passenger.bag.read', 'Listar e filtrar colaboradores sem rota (bolsa)');
INSERT INTO public.permissions (id, code, description) VALUES ('a42278be-2352-4956-b4f8-7ef1ca231830', 'passenger.move_route', 'Mover colaborador entre rotas / da bolsa para rota');
INSERT INTO public.permissions (id, code, description) VALUES ('957c1134-8d1f-45f6-a468-3b1d65f12ee1', 'consolidation.read', 'Ver consolidações e resultados');
INSERT INTO public.permissions (id, code, description) VALUES ('b2f87c56-0649-4e03-bc82-76e125a53514', 'audit.export', 'Solicitar exportação da trilha de auditoria');
INSERT INTO public.permissions (id, code, description) VALUES ('851c2a7d-8651-4314-ba0a-b1d623ababfa', 'cost.alert.review', 'Revisar alertas de consumo anômalo (km/L)');
INSERT INTO public.permissions (id, code, description) VALUES ('cfb32644-a71c-4823-82fd-1fa842e511ca', 'occurrence.read', 'Visualizar ocorrências operacionais');
INSERT INTO public.permissions (id, code, description) VALUES ('bb2d3c6d-c6d5-4579-b672-a47672bbdf0e', 'occurrence.manage', 'Gerir ocorrências operacionais');


--
-- Data for Name: roles; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.roles (id, name, scope, description) VALUES ('2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', 'platform_admin', 'platform', 'Administrador da plataforma');
INSERT INTO public.roles (id, name, scope, description) VALUES ('5f16f8c7-a9f6-4904-92e6-0b566b875883', 'platform_operations', 'platform', 'Suporte operacional');
INSERT INTO public.roles (id, name, scope, description) VALUES ('9bd6842c-1c45-43aa-9d4b-f1725fc3fdb3', 'platform_finance', 'platform', 'Faturamento da plataforma');
INSERT INTO public.roles (id, name, scope, description) VALUES ('fb1e8da0-022d-4da5-aaad-b61e8cfb59d6', 'platform_analyst', 'platform', 'Analista cross-tenant');
INSERT INTO public.roles (id, name, scope, description) VALUES ('d46d125b-d39e-4d6a-a796-d08780be86d3', 'tenant_admin', 'tenant', 'Administrador do tenant');
INSERT INTO public.roles (id, name, scope, description) VALUES ('47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'route_manager', 'tenant', 'Gerente de rotas');
INSERT INTO public.roles (id, name, scope, description) VALUES ('532b3919-16ae-4d7b-8aba-4efc29271cfe', 'finance', 'tenant', 'Financeiro');
INSERT INTO public.roles (id, name, scope, description) VALUES ('184f8918-e8dc-4661-bce4-02526497df4f', 'operations', 'tenant', 'Operador/frentista');
INSERT INTO public.roles (id, name, scope, description) VALUES ('0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'viewer', 'tenant', 'Somente leitura');
INSERT INTO public.roles (id, name, scope, description) VALUES ('0e86795f-c3a5-41fa-b1cc-bc20993e1ba5', 'driver', 'tenant', 'Motorista');
INSERT INTO public.roles (id, name, scope, description) VALUES ('30fcc708-f117-4b5a-a8a9-fc377507037f', 'passenger', 'tenant', 'Passageiro');


--
-- Data for Name: role_permissions; Type: TABLE DATA; Schema: public; Owner: -
--

INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('158183f8-84f0-4cef-8ddf-4a0120c3f042', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fa2e3bc6-a4d8-4fb6-a3be-f92d9baf1463', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'bc303ed2-56c5-4da6-8cad-059951cbcd8a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('df708e10-7f7e-4ba1-adc5-5043a41c1ada', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '36996d2c-0fc4-4a8a-8547-d0f376e81ec5');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0dc26bb5-07b4-421a-9926-244f4dd02ff1', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '5b665a9f-6835-46d0-a5a2-152826a008f7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('af527382-7545-49f9-b380-2af2d661f4bc', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '69f20212-be0f-401f-8772-5aa8265c07b1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('07e05ba2-5321-4007-a12c-da785064e842', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '97340aa4-f1b8-41d4-82fd-978d0b7455e7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('3a4490a1-608e-4916-965e-c16408058a08', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'a3e78c1e-4f0f-46ec-9648-895d35f08551');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('95cd7370-66e0-4ede-9d80-d346aa786160', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'd7b58dee-0415-49aa-807e-ead1c465799b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fd2d163d-9eca-49eb-b127-034c351639f4', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '2a858238-8eb1-4ee8-b1af-7772b746f90b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('6c91e727-2bb1-4cf9-97f8-fe0d00fc612c', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '753203f6-afa1-4496-b1f7-e2bc7ca85085');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7da40ebc-9384-4281-8a7a-b000da9bfa30', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '14128b80-0f5b-4b58-98b1-761f83f25f4c');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1e4d5610-f1b3-45cc-a602-b9d90c5e0faf', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '76229b53-2dfd-4e94-8c6f-4470ee9ccebf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('9ef9f585-feb7-46ea-9fb3-e39a67304696', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'b3a9ba06-53e4-4f18-83ee-5e8c2872597c');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('94f46766-403e-461b-bd4c-becd0349ef34', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '55428ba5-ae8f-43cc-8235-560f8c37a0a8');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fa301f92-4023-4d07-a7a0-19036bda8cc1', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('b785ddbf-e2c9-4b48-8546-26f6ae399614', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'c944ca52-087e-4bc4-840e-c3048d957df9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('68532526-1897-4470-8476-e26624cc25d7', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '7170296e-ad45-49ef-a04a-60d6b2635ddb');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fc9217aa-859e-485c-8442-03ce26aa0b9c', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '57e9abb0-2690-4018-abcc-3d19e627b796');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0ff4d946-faa3-453c-99fe-21ec0f114b11', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d348bdd2-6366-4aa2-a0dd-087092e2ecb4', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '0031518c-5da9-4614-8a62-75d5e4a8c273');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('51724827-1789-41fe-9649-5ae5ecff9d42', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'cac181fe-68ba-4826-88d3-7c9f72ba6cc9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('78d33713-71b0-45e3-af22-51e2d58f2ec9', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '1c1878d5-f019-4a50-bf34-c84a8e5a146b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('aa1aa06e-994b-46e3-929c-0258e7dbeaf6', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '04edc53f-0830-46dc-8c3c-f7a2cd588b4a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('6649de30-6798-4477-83b4-c6c672929036', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '43ffb232-f993-4e61-8379-35527eece4a6');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('43476406-7c2b-4927-88a7-1f5246709d50', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'dd3601af-197f-42bf-8d82-bc1d097eca79');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('12d11b25-a45b-4bee-8124-3d4d8dfadbdc', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '81f10365-f768-40e4-811f-253fff68109b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('39ac4e45-5f87-483b-a402-4249db281d2d', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'e7c0903c-0b9e-4b2d-9406-e36cdfc4017f');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('4780dfb6-a498-4f94-9a87-e279676ae50d', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '0553ed8b-ee7c-4754-b006-6423fe61cb89');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('48a221bc-3413-494c-aa0d-5eb389c89bdc', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '82727b45-8eda-44a1-9f83-be3b42bc4bdf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1e7d5adb-a5b7-401f-b2e7-38e8c48483f1', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '9752d1af-48c1-4a20-97df-beb0ea7e5035');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('2e3ea82b-be0b-40a6-8e87-89b84a6ca1bb', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'e8be1dd0-e481-4623-ae03-32a61788e65e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f2944280-efaa-4fc9-99b2-4233c7257cad', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'b43dfeac-1985-4a6c-a80d-7b341ce3fdc0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('34885575-2c8c-4be4-8db1-5e449f6e36dd', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '49bef491-d174-4e3e-9d3f-f44031695248');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('56248bd7-f855-4b99-a416-c7b7e179aac3', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'fb12d9fb-26c5-4b4f-825e-489337aef7ba');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('de25f07a-6d1d-4b79-8e8f-a5306f5616fc', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '73442b32-d026-422f-a1d1-1e3372d163e9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('dac489af-77b9-4b7c-b0e4-f01a71fd4478', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'b8659986-2fde-4c5e-84d8-f05e00409745');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7cf4bb04-ac4f-465e-bd4d-abf61d231e04', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('e06b1621-ce47-495b-9c66-0091bf4fe2c5', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '5b665a9f-6835-46d0-a5a2-152826a008f7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('8b0d2e08-488a-4662-b3af-e42aadfeff69', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'a3e78c1e-4f0f-46ec-9648-895d35f08551');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('df9e0a55-d64a-4b76-bf29-d57f44c9fbe6', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'd7b58dee-0415-49aa-807e-ead1c465799b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('c741030b-a579-4ed1-a5d1-9c37412c69f4', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '2a858238-8eb1-4ee8-b1af-7772b746f90b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('097351d7-b05c-4bb4-80ce-aff3469fdc5f', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '753203f6-afa1-4496-b1f7-e2bc7ca85085');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('194883a1-bd06-42ca-8007-4d89878cf196', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '14128b80-0f5b-4b58-98b1-761f83f25f4c');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('bfac9102-3e32-43cd-9c43-5ac4227e14e8', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '76229b53-2dfd-4e94-8c6f-4470ee9ccebf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('39e4454f-5362-44e9-8137-57c3eb3f1ae9', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'b3a9ba06-53e4-4f18-83ee-5e8c2872597c');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('68f3e65e-be91-4529-b411-c659d4c74361', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('b52bc3e6-6754-4c89-99b9-7649321c5a6f', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '57e9abb0-2690-4018-abcc-3d19e627b796');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('e688bbab-0fea-49e7-a790-b3e4c39a7f7a', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('dc63a01a-93bc-4217-a82f-2c10c888c4ca', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '0031518c-5da9-4614-8a62-75d5e4a8c273');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('124c8fd3-3c53-454e-a5a1-7b2bab1efb0b', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'cac181fe-68ba-4826-88d3-7c9f72ba6cc9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('097fce37-4e8a-4935-9fd1-027b5c63dec0', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'dd3601af-197f-42bf-8d82-bc1d097eca79');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('043fc5e1-4b8e-4a0a-b517-912211cf8663', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '9752d1af-48c1-4a20-97df-beb0ea7e5035');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('2abcaf7a-fc3b-45df-b30a-d1234acba481', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'e8be1dd0-e481-4623-ae03-32a61788e65e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('265c4017-cece-4b7e-88cf-257e8272ad5d', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'b43dfeac-1985-4a6c-a80d-7b341ce3fdc0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('a8cd5bce-f697-41aa-b524-852a4db26b06', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '49bef491-d174-4e3e-9d3f-f44031695248');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5762a7bf-8e45-492f-ab5a-f30447bd3975', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '73442b32-d026-422f-a1d1-1e3372d163e9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('454fc352-f7e7-4ba9-8046-d17ce41cd25f', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d1fd8b71-13af-46e9-a21e-be007ffadf9f', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '5b665a9f-6835-46d0-a5a2-152826a008f7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('6cac66ea-1136-4d1c-9ae5-a20f8428ce69', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'd7b58dee-0415-49aa-807e-ead1c465799b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d2e44bcd-5b42-4dea-b8d4-ee61ee34ffac', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '76229b53-2dfd-4e94-8c6f-4470ee9ccebf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('81a91ad8-fff0-47d7-80b6-25cfb75eac26', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('cbb44a0e-052b-43f7-8247-24bf7d950bc9', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f38f63d2-a71a-40b3-8a8f-61627cc89e79', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'dd3601af-197f-42bf-8d82-bc1d097eca79');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('8a0564de-110d-4a21-8a21-cea582172012', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '81f10365-f768-40e4-811f-253fff68109b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('a6612d5b-23c1-4741-aebb-8144c60fc0f6', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'e7c0903c-0b9e-4b2d-9406-e36cdfc4017f');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('2fa0e1b0-a018-4ad3-a053-2f747833c70f', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '0553ed8b-ee7c-4754-b006-6423fe61cb89');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('6781290b-7654-4627-b5c3-a04394045634', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '82727b45-8eda-44a1-9f83-be3b42bc4bdf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('65110251-da93-4bb3-89de-07da78eb6a1e', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '9752d1af-48c1-4a20-97df-beb0ea7e5035');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7ed12bf1-7d9b-4d1c-a87f-18051c27ddcc', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'e8be1dd0-e481-4623-ae03-32a61788e65e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1e689c0e-fb1b-4667-a05b-59343190ac8d', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '49bef491-d174-4e3e-9d3f-f44031695248');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('c40c0259-2666-45fa-9d6c-565fbb33ee9d', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'fb12d9fb-26c5-4b4f-825e-489337aef7ba');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('acea81c3-fddf-48ee-8ae7-bdf973420333', '184f8918-e8dc-4661-bce4-02526497df4f', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('4227fbc5-065e-42b3-977a-fef6b4acbeaf', '184f8918-e8dc-4661-bce4-02526497df4f', 'd7b58dee-0415-49aa-807e-ead1c465799b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('07ee045e-1f91-41b1-9fb7-6c36c446306a', '184f8918-e8dc-4661-bce4-02526497df4f', '76229b53-2dfd-4e94-8c6f-4470ee9ccebf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0d4d9f88-b653-42b5-89ca-19a48868f804', '184f8918-e8dc-4661-bce4-02526497df4f', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('98f3563f-7e75-4c6f-9c24-5f061171f2a2', '184f8918-e8dc-4661-bce4-02526497df4f', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('41800747-58db-4363-936c-64e249f7a48f', '184f8918-e8dc-4661-bce4-02526497df4f', '1c1878d5-f019-4a50-bf34-c84a8e5a146b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('925053cd-4e0a-4760-ac07-b7755fbc1ce1', '184f8918-e8dc-4661-bce4-02526497df4f', '04edc53f-0830-46dc-8c3c-f7a2cd588b4a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('a625ee0f-9d4a-4f00-9831-f3e612d798e5', '184f8918-e8dc-4661-bce4-02526497df4f', '43ffb232-f993-4e61-8379-35527eece4a6');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('2a461326-6e59-40a1-8219-06c493c75aa2', '184f8918-e8dc-4661-bce4-02526497df4f', 'dd3601af-197f-42bf-8d82-bc1d097eca79');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('8a1beb80-09f2-47ed-a8ed-63dfe182e6aa', '184f8918-e8dc-4661-bce4-02526497df4f', '81f10365-f768-40e4-811f-253fff68109b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('099e917f-6ae4-4f2a-8fa3-ac6c61973020', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('4fd54678-0575-4bcd-9598-59120f7e4cbb', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '5b665a9f-6835-46d0-a5a2-152826a008f7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fe1c0644-8934-4229-9f07-1e8d4ce160b4', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'd7b58dee-0415-49aa-807e-ead1c465799b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('72b32f0f-d886-4068-8b40-e435e33ada04', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '76229b53-2dfd-4e94-8c6f-4470ee9ccebf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7925340d-de0a-4a91-9f6b-3ec4a716dfdb', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('05265e17-1c73-47c6-8be4-8e6c0ee3c517', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d5065fab-3331-4139-9410-90b9f0cbc2a5', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'dd3601af-197f-42bf-8d82-bc1d097eca79');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1d6a9c9b-c558-4139-8b94-f0d20196a6ca', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'e8be1dd0-e481-4623-ae03-32a61788e65e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('890e755e-7611-462d-bd58-362015fc348a', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '49bef491-d174-4e3e-9d3f-f44031695248');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('dc74646a-18b5-457d-94fe-459c82687580', '0e86795f-c3a5-41fa-b1cc-bc20993e1ba5', 'a977bef3-8a90-4700-9667-69a74b7aa891');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('049ce16a-d9e4-40e8-890d-385e9417fb26', '0e86795f-c3a5-41fa-b1cc-bc20993e1ba5', 'dd5e959b-76e9-4643-99f5-8319250c74de');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('c75e2cd2-f664-4e38-b635-702f74cbb974', '0e86795f-c3a5-41fa-b1cc-bc20993e1ba5', '1c1878d5-f019-4a50-bf34-c84a8e5a146b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0c4e0d64-321e-4d51-83d6-ad2cc42daeeb', '0e86795f-c3a5-41fa-b1cc-bc20993e1ba5', 'd1752108-2581-41c4-b7b3-c57118f1bb92');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('3f3bf559-2513-4e9c-84f7-c5179adb6a32', '30fcc708-f117-4b5a-a8a9-fc377507037f', '2d907640-b5d9-4772-9931-e140baa0b84f');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7324d59c-661e-46a9-9e3f-3c8494b96da1', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '3663597b-3f63-49b1-8633-6aa68059b20b');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('da133ed6-ad8a-4cd6-beb8-43f797c207ab', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', 'bc303ed2-56c5-4da6-8cad-059951cbcd8a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('214559ab-c0cc-43a5-bb46-44aa38934e96', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '36996d2c-0fc4-4a8a-8547-d0f376e81ec5');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('23331a05-eea8-413a-983c-6376f9c06691', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '5b665a9f-6835-46d0-a5a2-152826a008f7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('14650611-695e-4251-a6bb-1ed5e4a089a5', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '69f20212-be0f-401f-8772-5aa8265c07b1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('380104c8-9a0a-4191-b4ed-2c7db9d97218', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '97340aa4-f1b8-41d4-82fd-978d0b7455e7');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('9e848b4e-9b48-46b1-b330-745a976667b0', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '5767e5fc-bf45-46c3-9e67-c9a8f7734e29');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('b093791a-69da-48e4-8e42-f27d5f3de82f', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '4e8f78e0-32ab-464e-8738-a8f14558a0d0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f06312e1-8a89-4001-93f2-88ff17681146', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '346b9915-bf10-49f4-806b-2d2cd236e857');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('6933cfb1-5c7e-4bcf-a697-287a192590a2', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'f19024d1-8017-4074-b021-1c92880b13a0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('9dad0e6e-b34d-4a7b-a419-2e17acc77638', '184f8918-e8dc-4661-bce4-02526497df4f', '55428ba5-ae8f-43cc-8235-560f8c37a0a8');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('2b790cd7-4000-434d-ad5b-7cb232bcb7d0', '184f8918-e8dc-4661-bce4-02526497df4f', 'c944ca52-087e-4bc4-840e-c3048d957df9');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('95e89253-e9b0-4c38-9c8e-b435510b24f4', '184f8918-e8dc-4661-bce4-02526497df4f', '7170296e-ad45-49ef-a04a-60d6b2635ddb');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f06967fb-d3a3-4026-b8aa-04a7c02f26fa', '184f8918-e8dc-4661-bce4-02526497df4f', '5767e5fc-bf45-46c3-9e67-c9a8f7734e29');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('89f538c9-da0d-4b8d-9085-5cc56f0c85af', '184f8918-e8dc-4661-bce4-02526497df4f', '4e8f78e0-32ab-464e-8738-a8f14558a0d0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('ef32a7c6-31c5-4cf7-9911-ebfdf8c0aaec', '184f8918-e8dc-4661-bce4-02526497df4f', '346b9915-bf10-49f4-806b-2d2cd236e857');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('3f366aeb-1a75-4661-b963-732fa0abccc2', '184f8918-e8dc-4661-bce4-02526497df4f', 'f19024d1-8017-4074-b021-1c92880b13a0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('109bedb7-b4f3-4b8f-8325-807d87ca2fca', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '43ffb232-f993-4e61-8379-35527eece4a6');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d27cfdf9-d4f9-4c1a-babc-54d7df02a0e2', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '4e8f78e0-32ab-464e-8738-a8f14558a0d0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('c371eeee-a8fa-4377-89c7-a1f095482c35', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '346b9915-bf10-49f4-806b-2d2cd236e857');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('c4ce23af-8c45-46b2-9f21-2ef67e66f798', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'f19024d1-8017-4074-b021-1c92880b13a0');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('24f70400-fdd2-4995-904b-691083ade7d7', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '1cc4e93d-2427-439b-afbb-ebd336b22bca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d221c83c-f444-4747-be12-f2d37b47c05f', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '660809c7-4d1e-4a40-bbf3-c6d23252430d');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('ce2149ac-ae55-4910-bbf6-f13ac6d72685', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '7a7ac8d9-69b9-4978-96fc-0235e6a27e11');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('223628d4-f591-46e0-8fe2-7456c4096f02', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '3495c08c-fd75-488a-a367-782d8974f527');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('49ac190a-99d8-43d2-8262-5ada4d275a99', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '1cc4e93d-2427-439b-afbb-ebd336b22bca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('8d4e27d5-6894-4db6-9a01-43a6ce4558ab', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '660809c7-4d1e-4a40-bbf3-c6d23252430d');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('ba262d97-4fe2-4102-93a8-4e3b7a72cc72', '184f8918-e8dc-4661-bce4-02526497df4f', '660809c7-4d1e-4a40-bbf3-c6d23252430d');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('22fc41b9-6ccc-4be2-8d76-aa3413010026', '184f8918-e8dc-4661-bce4-02526497df4f', '7a7ac8d9-69b9-4978-96fc-0235e6a27e11');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f725ac23-7380-4a50-9168-aaad1813f842', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '660809c7-4d1e-4a40-bbf3-c6d23252430d');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('adaa3bc3-3ebc-4aa9-bee3-3c76a8d8e827', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '7a7ac8d9-69b9-4978-96fc-0235e6a27e11');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('632e055e-cc01-4fb9-9445-a98a00f37179', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '3495c08c-fd75-488a-a367-782d8974f527');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('440b63e1-bc20-4db8-a65f-b1acdec99a06', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '4588f01d-9fd5-4f06-ae1d-2f60d15cecfe');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('bf878847-ac6e-40a3-8b58-3dd342f757c5', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '4588f01d-9fd5-4f06-ae1d-2f60d15cecfe');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('05706167-64c4-43ed-b1df-c824d65717b0', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'c87ff371-9d24-47d9-a519-e5c898106e45');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('951f133c-71c8-49c8-b13e-887cc3ff9177', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '3f90e072-b362-4a32-968e-fef0ef56cbcf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('630e56ef-c7e8-49bc-9370-ee3ebc68df14', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'c87ff371-9d24-47d9-a519-e5c898106e45');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5cb2cb39-4d7d-4228-9f2f-f4ef92ed4785', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '3f90e072-b362-4a32-968e-fef0ef56cbcf');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5a36b291-82b3-422f-adc5-30b5799110d0', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', '267379c7-50e2-492d-b97a-357e26302245');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('548741ec-598e-4f05-bbf7-9e0f16d5a3f7', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', 'd5bfe441-612f-434d-b465-77f96fb93d24');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('ae5b2066-4bf5-4d54-b7b4-05ac437f9af8', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'd5bfe441-612f-434d-b465-77f96fb93d24');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('83b75f4a-27c1-468d-beb0-f6dec40b49f7', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '639927ca-1860-4b43-bb3f-59562b75c937');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5d1696f1-1c5a-46c9-9ede-07b8db8376c2', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '639927ca-1860-4b43-bb3f-59562b75c937');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f4454488-a50c-4ab8-a5d6-7b90feaff12e', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '8604e292-55d3-4975-95d2-39d09b85d945');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('544c8968-6c09-4cd1-8b58-dc0b88f062e4', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '3a2f9afa-3213-41b8-9cac-6a3a2afc4834');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('fbe25b4e-eb6c-4b67-aee3-683b205004eb', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'ca32972a-3529-451b-8c9f-0423ed4d6214');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('59cef34e-ae8d-4c00-a38c-79bd82d14096', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'a20d52a9-b8c4-4a3b-9b91-9c11066e6353');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5420c926-9dc8-47f9-a56a-bbe56f69afd0', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '8604e292-55d3-4975-95d2-39d09b85d945');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('573751be-2a6d-47be-909c-b68d5a6b83bd', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '3a2f9afa-3213-41b8-9cac-6a3a2afc4834');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('317af10b-ba53-41da-acd5-083540e7121c', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'ca32972a-3529-451b-8c9f-0423ed4d6214');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('57e25e36-c1b8-4776-be2f-385b30f07db9', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '8604e292-55d3-4975-95d2-39d09b85d945');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0f202c02-07f7-45ad-90dc-df771e87d45a', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', '8604e292-55d3-4975-95d2-39d09b85d945');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('69149994-ad63-4cd8-b483-b760cf46bd69', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '7c1d5fac-7cff-46eb-badb-95ae9276789a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('050f88e0-765a-4e35-9646-e62071e72a62', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'e0ff6bc6-e9fb-41c6-a806-b6e9bf3a37a4');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1a465bfb-d0cc-4e86-a09f-6f25f1373115', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '1f6e30f0-4675-4f9a-91d5-222e5697c1d1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('3bf6d28a-ae5e-4d67-a162-13c2440afcdd', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '5ae5c841-a842-4909-9f21-bae630949dc4');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('3a2b4aa2-67a8-4937-995f-eea31e72f95d', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '4023f8ea-3161-4412-9ae0-661f5d489dfe');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('da6e1c5f-19c9-4a20-be0b-71e00f173d88', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'a42278be-2352-4956-b4f8-7ef1ca231830');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('49b944e6-2222-4e59-b0ba-690ac6d4e5ee', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '7c1d5fac-7cff-46eb-badb-95ae9276789a');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d3bf0eec-2140-4357-85a9-8b2619333c14', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'e0ff6bc6-e9fb-41c6-a806-b6e9bf3a37a4');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('faa57a15-e75c-4ebd-90cd-2d0f6cd4d58b', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '1f6e30f0-4675-4f9a-91d5-222e5697c1d1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('e40df9d7-b346-45b8-9f18-a076c4b9ef1a', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '5ae5c841-a842-4909-9f21-bae630949dc4');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('da25eb1d-3c2c-43e6-84f6-d25acf87f08d', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '4023f8ea-3161-4412-9ae0-661f5d489dfe');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('e2733698-8440-47f4-a5d7-123cf5958309', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'a42278be-2352-4956-b4f8-7ef1ca231830');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('cac7f93b-8be0-4dfb-9bb0-9f8fbd368ec2', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '957c1134-8d1f-45f6-a468-3b1d65f12ee1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('4ad61faa-504d-4624-abbd-602a1f68189f', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', '957c1134-8d1f-45f6-a468-3b1d65f12ee1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('9bab5024-a27e-44c0-97bc-d9d096a9caca', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '957c1134-8d1f-45f6-a468-3b1d65f12ee1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('0170ef96-4ae9-4591-bd48-1fcbc71fec39', '184f8918-e8dc-4661-bce4-02526497df4f', '957c1134-8d1f-45f6-a468-3b1d65f12ee1');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('780083e6-c1e5-44dc-a922-d1af49a5cfb6', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'b2f87c56-0649-4e03-bc82-76e125a53514');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('faf7596d-2109-44fe-bf05-8b1dc960b2dc', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', 'b8659986-2fde-4c5e-84d8-f05e00409745');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7e17c5c6-0ccd-493a-98f2-261d6bc9685c', '2fa5d3b6-d36b-4d76-97bd-318dfabc9b3e', 'b2f87c56-0649-4e03-bc82-76e125a53514');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('b4d72fe7-10e0-4cab-9d43-3692d28a177e', '5f16f8c7-a9f6-4904-92e6-0b566b875883', 'b8659986-2fde-4c5e-84d8-f05e00409745');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('d1e46fa1-0a2e-430e-8c33-735b90d283ef', 'd46d125b-d39e-4d6a-a796-d08780be86d3', '851c2a7d-8651-4314-ba0a-b1d623ababfa');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('7e18c40f-093d-4685-bbe8-59d369c28bd8', '532b3919-16ae-4d7b-8aba-4efc29271cfe', '851c2a7d-8651-4314-ba0a-b1d623ababfa');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('152c0ac7-2953-41f4-80af-ccbdeaf826db', '184f8918-e8dc-4661-bce4-02526497df4f', '851c2a7d-8651-4314-ba0a-b1d623ababfa');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('a58ef869-c339-44fe-b5b1-042bea86be33', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'cfb32644-a71c-4823-82fd-1fa842e511ca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('21271fad-fd9a-4643-98db-e3e67653fe31', '47b45781-7815-4a1a-9ed6-f69dd5a958b7', 'cfb32644-a71c-4823-82fd-1fa842e511ca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('5a91b8de-1e9e-47c4-b735-0171f85d692a', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'cfb32644-a71c-4823-82fd-1fa842e511ca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('a5ceb89c-f275-4f2e-a871-bd9be023f8c7', '184f8918-e8dc-4661-bce4-02526497df4f', 'cfb32644-a71c-4823-82fd-1fa842e511ca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1fb711ef-e2fe-420f-be56-268c0f5d078a', '0f9f8831-aee0-4b96-a1d6-87d02f2faa7d', 'cfb32644-a71c-4823-82fd-1fa842e511ca');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('88ef1ba5-3fe7-46e1-9286-f163de57740f', 'd46d125b-d39e-4d6a-a796-d08780be86d3', 'bb2d3c6d-c6d5-4579-b672-a47672bbdf0e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('1f8f2bf1-1fca-4567-8420-8e2854681d03', '532b3919-16ae-4d7b-8aba-4efc29271cfe', 'bb2d3c6d-c6d5-4579-b672-a47672bbdf0e');
INSERT INTO public.role_permissions (id, role_id, permission_id) VALUES ('f30b9941-8540-4036-a5b3-214a8cded52f', '184f8918-e8dc-4661-bce4-02526497df4f', 'bb2d3c6d-c6d5-4579-b672-a47672bbdf0e');


--
-- PostgreSQL database dump complete
--


DELETE FROM public.role_permissions
WHERE permission_id IN (
  SELECT id FROM public.permissions WHERE code IN (
    'consolidation.execute', 'consolidation.read',
    'cost.driver.correct', 'cost.driver.create', 'cost.driver.read',
    'cost.fixed.create', 'cost.fixed.manage', 'cost.fixed.read', 'cost.fixed.update',
    'cost.maintenance.create', 'cost.reversal.create',
    'dashboard.financial',
    'revenue.manage', 'revenue.read', 'revenue_contract.values.read'
  )
);
DELETE FROM public.permissions WHERE code IN (
  'consolidation.execute', 'consolidation.read',
  'cost.driver.correct', 'cost.driver.create', 'cost.driver.read',
  'cost.fixed.create', 'cost.fixed.manage', 'cost.fixed.read', 'cost.fixed.update',
  'cost.maintenance.create', 'cost.reversal.create',
  'dashboard.financial',
  'revenue.manage', 'revenue.read', 'revenue_contract.values.read'
);