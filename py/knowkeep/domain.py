"""
KnowKeep AI Engine — Core domain models.

Defines the data structures used across the knowledge graph,
embedding, and AI pipeline services.
"""

from __future__ import annotations

from datetime import datetime
from enum import Enum
from typing import Any
from uuid import UUID, uuid4

from pydantic import BaseModel, Field


class AtomType(str, Enum):
    CHAT_MESSAGE = "chat_message"
    BOOKMARK = "bookmark"
    NOTE = "note"
    DOCUMENT = "document"
    AUDIO_TRANSCRIPT = "audio_transcript"
    WEB_CLIPPING = "web_clipping"
    EMAIL = "email"
    CALENDAR_EVENT = "calendar_event"
    CODE_SNIPPET = "code_snippet"
    IMAGE = "image"


class AtomState(str, Enum):
    PENDING = "pending"
    PROCESSING = "processing"
    ACTIVE = "active"
    ARCHIVED = "archived"
    DELETED = "deleted"


class KnowledgeAtom(BaseModel):
    """Core domain entity — a single unit of knowledge."""

    atom_id: UUID = Field(default_factory=uuid4)
    tenant_id: UUID
    user_id: UUID
    atom_type: AtomType
    state: AtomState = AtomState.PENDING

    title: str = ""
    content_markdown: str = ""
    content_plaintext: str = ""
    language_code: str = "zh-CN"

    source_connector_id: str = ""
    source_uri: str = ""
    source_fingerprint: str = ""

    occurred_at: datetime = Field(default_factory=datetime.utcnow)
    ingested_at: datetime = Field(default_factory=datetime.utcnow)
    updated_at: datetime = Field(default_factory=datetime.utcnow)

    tag_ids: list[UUID] = Field(default_factory=list)
    collection_ids: list[UUID] = Field(default_factory=list)
    custom_attrs: dict[str, str] = Field(default_factory=dict)

    version: int = 1


class EntityType(str, Enum):
    PERSON = "person"
    ORGANIZATION = "organization"
    PROJECT = "project"
    TOPIC = "topic"
    EVENT = "event"
    TECHNOLOGY = "technology"
    CONCEPT = "concept"
    MILESTONE = "milestone"
    DOCUMENT = "document"


class RelationType(str, Enum):
    MENTIONED_IN = "mentioned_in"
    WORKS_WITH = "works_with"
    WORKS_AT = "works_at"
    EXPERT_IN = "expert_in"
    PARTICIPATED_IN = "participated_in"
    INVOLVES = "involves"
    SUBTOPIC_OF = "subtopic_of"
    FOLLOW_UP_TO = "follow_up_to"
    LEARNED_ABOUT = "learned_about"
    REFERS_TO = "refers_to"


class GraphEntity(BaseModel):
    """A node in the knowledge graph."""

    entity_id: str
    tenant_id: str
    entity_type: EntityType
    name: str
    aliases: list[str] = Field(default_factory=list)
    attributes: dict[str, str] = Field(default_factory=dict)
    confidence: float = 0.0
    mention_count: int = 0
    first_seen_at: datetime = Field(default_factory=datetime.utcnow)
    last_seen_at: datetime = Field(default_factory=datetime.utcnow)


class GraphRelation(BaseModel):
    """An edge in the knowledge graph."""

    relation_id: str = ""
    source_entity_id: str
    target_entity_id: str
    relation_type: RelationType
    confidence: float = 0.0
    mention_count: int = 1
    properties: dict[str, str] = Field(default_factory=dict)
    first_seen_at: datetime = Field(default_factory=datetime.utcnow)
    last_seen_at: datetime = Field(default_factory=datetime.utcnow)


class ExtractionResult(BaseModel):
    """Result of entity/relation extraction from a knowledge atom."""

    entities: list[GraphEntity] = Field(default_factory=list)
    relations: list[GraphRelation] = Field(default_factory=list)
    processing_ms: int = 0


class SearchQuery(BaseModel):
    """A parsed search query with extracted intents."""

    raw_query: str
    intent: str = ""
    time_range: tuple[datetime | None, datetime | None] = (None, None)
    entities: list[str] = Field(default_factory=list)
    topics: list[str] = Field(default_factory=list)
    atom_types: list[AtomType] = Field(default_factory=list)
    hyde_document: str = ""


class RAGResult(BaseModel):
    """Result of a RAG query."""

    answer: str
    sources: list[dict[str, Any]] = Field(default_factory=list)
    timeline: list[dict[str, Any]] = Field(default_factory=list)
    related_entities: list[dict[str, Any]] = Field(default_factory=list)
    confidence: float = 0.0
    took_ms: int = 0