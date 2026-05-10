#!/usr/bin/env python3
"""Comprehensive tests for KnowKeep Python AI engine."""

import pytest
from uuid import UUID, uuid4
from datetime import datetime, timezone
from unittest.mock import AsyncMock, patch

from knowkeep.domain import (
    KnowledgeAtom, AtomType, AtomState,
    GraphEntity, EntityType, GraphRelation, RelationType,
    ExtractionResult, SearchQuery, RAGResult,
)


class TestKnowledgeAtom:
    def test_create_minimal_atom(self):
        atom = KnowledgeAtom(
            tenant_id=UUID("00000000-0000-0000-0000-000000000001"),
            user_id=UUID("00000000-0000-0000-0000-000000000001"),
            atom_type=AtomType.NOTE,
        )
        assert atom.atom_type == AtomType.NOTE
        assert atom.state == AtomState.PENDING
        assert atom.title == ""
        assert isinstance(atom.atom_id, UUID)

    def test_atom_with_full_content(self):
        now = datetime.now(timezone.utc)
        atom = KnowledgeAtom(
            tenant_id=uuid4(),
            user_id=uuid4(),
            atom_type=AtomType.CHAT_MESSAGE,
            title="Meeting Notes",
            content_markdown="# Meeting\nDiscussed Q3 pricing",
            content_plaintext="Meeting Discussed Q3 pricing",
            language_code="zh-CN",
            source_connector_id="wechat",
            source_uri="https://example.com/msg/123",
            source_fingerprint="abc123",
            occurred_at=now,
            tag_ids=[uuid4(), uuid4()],
            custom_attrs={"project": "Q3"},
        )
        assert atom.title == "Meeting Notes"
        assert len(atom.tag_ids) == 2
        assert atom.custom_attrs["project"] == "Q3"

    def test_atom_serialization(self):
        atom = KnowledgeAtom(
            tenant_id=uuid4(),
            user_id=uuid4(),
            atom_type=AtomType.DOCUMENT,
            title="Doc Test",
        )
        data = atom.model_dump()
        assert data["atom_type"] == "document"
        assert data["state"] == "pending"
        assert "atom_id" in data


class TestGraphEntity:
    def test_create_person_entity(self):
        entity = GraphEntity(
            entity_id="ent-001",
            tenant_id="t-1",
            entity_type=EntityType.PERSON,
            name="张三",
            aliases=["Zhang San"],
            confidence=0.95,
            mention_count=5,
        )
        assert entity.entity_type == EntityType.PERSON
        assert entity.confidence == 0.95
        assert len(entity.aliases) == 1

    def test_entity_defaults(self):
        entity = GraphEntity(
            entity_id="ent-002",
            tenant_id="t-1",
            entity_type=EntityType.CONCEPT,
            name="Machine Learning",
        )
        assert entity.confidence == 0.0
        assert entity.mention_count == 0

    def test_entity_different_types(self):
        for etype in EntityType:
            entity = GraphEntity(
                entity_id=f"ent-{etype.value}",
                tenant_id="t-1",
                entity_type=etype,
                name=etype.value,
            )
            assert entity.entity_type == etype


class TestGraphRelation:
    def test_create_relation(self):
        rel = GraphRelation(
            source_entity_id="ent-001",
            target_entity_id="ent-002",
            relation_type=RelationType.EXPERT_IN,
            confidence=0.85,
            mention_count=3,
        )
        assert rel.relation_type == RelationType.EXPERT_IN
        assert rel.confidence == 0.85

    def test_relation_all_types(self):
        for rtype in RelationType:
            rel = GraphRelation(
                source_entity_id="src",
                target_entity_id="tgt",
                relation_type=rtype,
            )
            assert rel.relation_type == rtype

    def test_relation_with_properties(self):
        rel = GraphRelation(
            source_entity_id="ent-001",
            target_entity_id="ent-002",
            relation_type=RelationType.WORKS_AT,
            properties={"role": "Engineer", "start": "2024-01"},
        )
        assert rel.properties["role"] == "Engineer"


class TestExtractionResult:
    def test_empty_result(self):
        result = ExtractionResult()
        assert len(result.entities) == 0
        assert len(result.relations) == 0
        assert result.processing_ms == 0

    def test_with_entities_and_relations(self):
        entities = [
            GraphEntity(entity_id="e1", tenant_id="t1", entity_type=EntityType.PERSON, name="Alice"),
            GraphEntity(entity_id="e2", tenant_id="t1", entity_type=EntityType.TOPIC, name="AI"),
        ]
        relations = [
            GraphRelation(source_entity_id="e1", target_entity_id="e2", relation_type=RelationType.EXPERT_IN),
        ]
        result = ExtractionResult(entities=entities, relations=relations, processing_ms=150)
        assert len(result.entities) == 2
        assert len(result.relations) == 1
        assert result.processing_ms == 150


class TestSearchQuery:
    def test_query_creation(self):
        query = SearchQuery(raw_query="去年和客户讨论的定价方案")
        assert query.raw_query == "去年和客户讨论的定价方案"
        assert query.intent == ""

    def test_query_with_filters(self):
        query = SearchQuery(
            raw_query="test",
            intent="search",
            time_range=(datetime(2025, 1, 1), datetime(2025, 12, 31)),
            entities=["客户A"],
            topics=["定价"],
            atom_types=[AtomType.DOCUMENT, AtomType.NOTE],
        )
        assert query.intent == "search"
        assert len(query.entities) == 1
        assert len(query.atom_types) == 2


class TestRAGResult:
    def test_rag_result(self):
        result = RAGResult(
            answer="定价方案是固定价格模式",
            sources=[{"atom_id": "abc", "score": 0.95}],
            confidence=0.92,
            took_ms=320,
        )
        assert result.answer == "定价方案是固定价格模式"
        assert len(result.sources) == 1
        assert result.confidence == 0.92


@pytest.mark.asyncio
class TestGraphEngine:
    """Test GraphEngine with mocked dependencies."""

    async def test_process_atom_empty_content(self):
        """Test processing an atom with no content produces empty result."""
        from knowkeep.graph.engine import GraphEngine

        engine = GraphEngine(
            entity_extractor=AsyncMock(),
            relation_extractor=AsyncMock(),
            entity_resolver=AsyncMock(),
            graph_repo=AsyncMock(),
        )
        engine._entity_extractor.extract = AsyncMock(return_value=[])
        engine._relation_extractor.extract = AsyncMock(return_value=[])
        engine._entity_resolver.resolve = AsyncMock(return_value=[])
        engine._graph_repo.upsert_entity = AsyncMock()

        atom = KnowledgeAtom(
            tenant_id=uuid4(),
            user_id=uuid4(),
            atom_type=AtomType.NOTE,
            content_plaintext="",
        )

        result = await engine.process_atom(atom)
        assert len(result.entities) == 0
        assert len(result.relations) == 0


@pytest.mark.asyncio
class TestEmbeddingService:
    """Test EmbeddingService with mocked model."""

    async def test_embed_and_search(self):
        import numpy as np
        from knowkeep.embedding.service import EmbeddingService

        model = AsyncMock()
        model.embed = AsyncMock(return_value=np.array([0.1] * 1024, dtype=np.float32))
        model.dimension = 1024

        vector_repo = AsyncMock()
        vector_repo.search = AsyncMock(return_value=[
            ("atom-1", 0.95, {"title": "test"}),
            ("atom-2", 0.88, {"title": "test2"}),
        ])

        service = EmbeddingService(model=model, vector_repo=vector_repo)

        dim = await service.embed_atom("t-1", "atom-1", "hello world", "zh-CN")
        assert dim == 1024

        results = await service.search("t-1", "hello")
        assert len(results) == 2
        assert results[0][0] == "atom-1"
        assert results[0][1] == 0.95