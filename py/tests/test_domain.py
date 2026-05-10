"""Tests for KnowKeep Python AI engine domain models."""

import pytest
from uuid import UUID
from datetime import datetime

from knowkeep.domain import (
    KnowledgeAtom,
    AtomType,
    AtomState,
    GraphEntity,
    EntityType,
    GraphRelation,
    RelationType,
    ExtractionResult,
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

    def test_atom_with_content(self):
        atom = KnowledgeAtom(
            tenant_id=UUID("00000000-0000-0000-0000-000000000001"),
            user_id=UUID("00000000-0000-0000-0000-000000000001"),
            atom_type=AtomType.CHAT_MESSAGE,
            title="Test Note",
            content_plaintext="Hello, world!",
        )
        assert atom.title == "Test Note"
        assert atom.content_plaintext == "Hello, world!"


class TestGraphEntity:
    def test_create_person_entity(self):
        entity = GraphEntity(
            entity_id="ent-001",
            tenant_id="tenant-001",
            entity_type=EntityType.PERSON,
            name="张三",
            confidence=0.95,
        )
        assert entity.entity_type == EntityType.PERSON
        assert entity.name == "张三"
        assert entity.confidence == 0.95

    def test_entity_with_aliases(self):
        entity = GraphEntity(
            entity_id="ent-002",
            tenant_id="tenant-001",
            entity_type=EntityType.TOPIC,
            name="机器学习",
            aliases=["ML", "Machine Learning"],
        )
        assert len(entity.aliases) == 2


class TestGraphRelation:
    def test_create_relation(self):
        rel = GraphRelation(
            source_entity_id="ent-001",
            target_entity_id="ent-002",
            relation_type=RelationType.EXPERT_IN,
            confidence=0.85,
        )
        assert rel.relation_type == RelationType.EXPERT_IN
        assert rel.confidence == 0.85


class TestExtractionResult:
    def test_empty_result(self):
        result = ExtractionResult()
        assert len(result.entities) == 0
        assert len(result.relations) == 0
        assert result.processing_ms == 0

    def test_with_entities(self):
        entity = GraphEntity(
            entity_id="ent-001",
            tenant_id="t-1",
            entity_type=EntityType.PERSON,
            name="Test",
        )
        result = ExtractionResult(entities=[entity])
        assert len(result.entities) == 1
        assert result.entities[0].name == "Test"