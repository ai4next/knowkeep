-- KnowKeep Core Schema
-- PostgreSQL 16 + pgvector
-- Migration: 001_initial

-- Enable pgvector
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS "uuid-ossp";

-- ============================================================
-- Enums
-- ============================================================
CREATE TYPE atom_type AS ENUM (
    'chat_message', 'bookmark', 'note', 'document',
    'audio_transcript', 'web_clipping', 'email',
    'calendar_event', 'code_snippet', 'image'
);

CREATE TYPE atom_state AS ENUM (
    'pending', 'processing', 'active', 'archived', 'deleted'
);

CREATE TYPE connector_type AS ENUM (
    'wechat', 'browser_extension', 'notion', 'obsidian',
    'feishu', 'yuque', 'slack', 'telegram', 'webhook'
);

-- ============================================================
-- Tenants & Users
-- ============================================================
CREATE TABLE tenants (
    tenant_id   UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    name        VARCHAR(255) NOT NULL,
    plan        VARCHAR(50) NOT NULL DEFAULT 'free',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE users (
    user_id     UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id   UUID NOT NULL REFERENCES tenants(tenant_id),
    email       VARCHAR(255) NOT NULL,
    name        VARCHAR(255) NOT NULL,
    role        VARCHAR(50) NOT NULL DEFAULT 'editor',
    is_active   BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(tenant_id, email)
);

CREATE INDEX idx_users_tenant ON users(tenant_id);

-- ============================================================
-- Knowledge Atoms (Core Data Model)
-- ============================================================
CREATE TABLE knowledge_atoms (
    atom_id            UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id          UUID NOT NULL REFERENCES tenants(tenant_id),
    user_id            UUID NOT NULL REFERENCES users(user_id),
    atom_type          atom_type NOT NULL,
    state              atom_state NOT NULL DEFAULT 'pending',

    -- Content
    title              VARCHAR(512) NOT NULL DEFAULT '',
    content_markdown   TEXT NOT NULL DEFAULT '',
    content_plaintext  TEXT NOT NULL DEFAULT '',
    language_code      VARCHAR(10) NOT NULL DEFAULT 'zh-CN',

    -- Source attribution
    source_connector_id VARCHAR(100) NOT NULL DEFAULT '',
    source_uri         TEXT NOT NULL DEFAULT '',
    source_fingerprint VARCHAR(64) NOT NULL DEFAULT '',

    -- Vector embedding (1024-dim BGE-M3)
    embedding          vector(1024),

    -- Temporal
    occurred_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    ingested_at        TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at         TIMESTAMPTZ NOT NULL DEFAULT now(),

    -- Version (optimistic lock)
    version            BIGINT NOT NULL DEFAULT 1
);

-- Core indexes
CREATE INDEX idx_atoms_tenant_type ON knowledge_atoms(tenant_id, atom_type);
CREATE INDEX idx_atoms_tenant_occurred ON knowledge_atoms(tenant_id, occurred_at DESC);
CREATE INDEX idx_atoms_tenant_state ON knowledge_atoms(tenant_id, state);
CREATE INDEX idx_atoms_fingerprint ON knowledge_atoms(tenant_id, source_fingerprint)
    WHERE source_fingerprint != '';

-- Full-text search (Chinese + English)
CREATE INDEX idx_atoms_fts ON knowledge_atoms
    USING GIN(to_tsvector('simple', content_plaintext));

-- pgvector IVF index (build after data ingestion)
-- CREATE INDEX idx_atoms_embedding ON knowledge_atoms
--     USING IVFFLAT (embedding vector_cosine_ops) WITH (lists = 100);

-- Row-level security for multi-tenant isolation
ALTER TABLE knowledge_atoms ENABLE ROW LEVEL SECURITY;

CREATE POLICY tenant_isolation ON knowledge_atoms
    USING (tenant_id = current_setting('app.current_tenant')::UUID);

-- ============================================================
-- Tags & Collections (Organization)
-- ============================================================
CREATE TABLE tags (
    tag_id      UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id   UUID NOT NULL REFERENCES tenants(tenant_id),
    name        VARCHAR(100) NOT NULL,
    color       VARCHAR(7) NOT NULL DEFAULT '#6366f1',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE(tenant_id, name)
);

CREATE TABLE atom_tags (
    atom_id     UUID NOT NULL REFERENCES knowledge_atoms(atom_id) ON DELETE CASCADE,
    tag_id      UUID NOT NULL REFERENCES tags(tag_id) ON DELETE CASCADE,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (atom_id, tag_id)
);

CREATE TABLE collections (
    collection_id UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id     UUID NOT NULL REFERENCES tenants(tenant_id),
    name          VARCHAR(255) NOT NULL,
    description   TEXT NOT NULL DEFAULT '',
    parent_id     UUID REFERENCES collections(collection_id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE collection_atoms (
    collection_id UUID NOT NULL REFERENCES collections(collection_id) ON DELETE CASCADE,
    atom_id       UUID NOT NULL REFERENCES knowledge_atoms(atom_id) ON DELETE CASCADE,
    position      INTEGER NOT NULL DEFAULT 0,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (collection_id, atom_id)
);

-- ============================================================
-- Connectors
-- ============================================================
CREATE TABLE connectors (
    connector_id  UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id     UUID NOT NULL REFERENCES tenants(tenant_id),
    name          VARCHAR(255) NOT NULL,
    connector_type connector_type NOT NULL,
    config        JSONB NOT NULL DEFAULT '{}',
    is_active     BOOLEAN NOT NULL DEFAULT true,
    last_sync_at  TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- Webhooks
-- ============================================================
CREATE TABLE webhooks (
    webhook_id   UUID PRIMARY KEY DEFAULT uuid_generate_v7(),
    tenant_id    UUID NOT NULL REFERENCES tenants(tenant_id),
    url          VARCHAR(1024) NOT NULL,
    secret       VARCHAR(64) NOT NULL,
    events       TEXT[] NOT NULL DEFAULT '{}',
    is_active    BOOLEAN NOT NULL DEFAULT true,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- ============================================================
-- Audit Log
-- ============================================================
CREATE TABLE audit_log (
    log_id      BIGSERIAL PRIMARY KEY,
    tenant_id   UUID NOT NULL REFERENCES tenants(tenant_id),
    user_id     UUID REFERENCES users(user_id),
    action      VARCHAR(100) NOT NULL,
    resource    VARCHAR(255) NOT NULL,
    details     JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX idx_audit_tenant_created ON audit_log(tenant_id, created_at DESC);

-- ============================================================
-- Seed Data: Default tenant for development
-- ============================================================
INSERT INTO tenants (tenant_id, name, plan) VALUES
    ('00000000-0000-0000-0000-000000000001', 'Dev Tenant', 'enterprise');

INSERT INTO users (user_id, tenant_id, email, name, role) VALUES
    ('00000000-0000-0000-0000-000000000001',
     '00000000-0000-0000-0000-000000000001',
     'dev@knowkeep.local', 'Developer', 'owner');