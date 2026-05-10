"""
Knowledge Graph Engine — entity extraction, relation mining, and graph operations.

This module provides the core abstractions for building and querying
a knowledge graph from ingested KnowledgeAtoms.
"""

from __future__ import annotations

import abc
import logging
from typing import Protocol

from knowkeep.domain import (
    ExtractionResult,
    GraphEntity,
    GraphRelation,
    KnowledgeAtom,
    RelationType,
)

logger = logging.getLogger(__name__)


class EntityExtractor(Protocol):
    """Extracts named entities from plain text."""

    async def extract(self, text: str, language: str = "zh-CN") -> list[GraphEntity]:
        """Extract entities from text, returning typed graph entities with confidence scores."""
        ...


class RelationExtractor(Protocol):
    """Extracts relationships between entities from text."""

    async def extract(
        self, text: str, entities: list[GraphEntity], language: str = "zh-CN"
    ) -> list[GraphRelation]:
        """Extract relations between known entities from text context."""
        ...


class EntityResolver(Protocol):
    """Resolves extracted entities against the existing graph to deduplicate."""

    async def resolve(
        self, entities: list[GraphEntity], tenant_id: str
    ) -> list[GraphEntity]:
        """
        Match extracted entities against existing graph nodes.

        Returns resolved entities with merged metadata (aliases, mention counts).
        New entities (no match found) are returned as-is.
        """
        ...


class GraphRepository(abc.ABC):
    """Persistence interface for the knowledge graph."""

    @abc.abstractmethod
    async def upsert_entity(self, entity: GraphEntity) -> GraphEntity:
        """Create or update a graph entity node."""
        ...

    @abc.abstractmethod
    async def upsert_relation(self, relation: GraphRelation) -> GraphRelation:
        """Create or update a graph relation edge."""
        ...

    @abc.abstractmethod
    async def get_entity(self, entity_id: str, tenant_id: str) -> GraphEntity | None:
        """Retrieve an entity by ID."""
        ...

    @abc.abstractmethod
    async def find_entities_by_name(
        self, name: str, tenant_id: str
    ) -> list[GraphEntity]:
        """Find entities by name (fuzzy match for deduplication)."""
        ...

    @abc.abstractmethod
    async def traverse(
        self,
        entity_id: str,
        tenant_id: str,
        relation_types: list[RelationType] | None = None,
        max_depth: int = 2,
    ) -> list[tuple[GraphEntity, GraphRelation, GraphEntity]]:
        """Traverse the graph from an entity, returning (source, relation, target) triples."""
        ...

    @abc.abstractmethod
    async def query(self, cypher: str, params: dict | None = None) -> list[dict]:
        """Execute a raw Cypher query."""
        ...


class GraphEngine:
    """Orchestrates the entity extraction pipeline for a KnowledgeAtom."""

    def __init__(
        self,
        entity_extractor: EntityExtractor,
        relation_extractor: RelationExtractor,
        entity_resolver: EntityResolver,
        graph_repo: GraphRepository,
    ):
        self._entity_extractor = entity_extractor
        self._relation_extractor = relation_extractor
        self._entity_resolver = entity_resolver
        self._graph_repo = graph_repo

    async def process_atom(
        self, atom: KnowledgeAtom
    ) -> ExtractionResult:
        """
        Process a KnowledgeAtom through the full extraction pipeline.

        1. Extract named entities from plain text
        2. Resolve entities against existing graph (deduplication)
        3. Extract relations between entities
        4. Persist entities and relations to the graph
        5. Return extraction results with confidence scores
        """
        import time

        start = time.monotonic()

        # Step 1: Entity extraction
        entities = await self._entity_extractor.extract(
            atom.content_plaintext, atom.language_code
        )
        logger.info("extracted %d entities from atom %s", len(entities), atom.atom_id)

        # Step 2: Entity resolution
        entities = await self._entity_resolver.resolve(
            entities, str(atom.tenant_id)
        )
        logger.info("resolved %d entities after dedup", len(entities))

        # Step 3: Relation extraction
        relations = await self._relation_extractor.extract(
            atom.content_plaintext, entities, atom.language_code
        )
        logger.info("extracted %d relations", len(relations))

        # Step 4: Persist to graph
        persisted_entities = []
        for entity in entities:
            persisted = await self._graph_repo.upsert_entity(entity)
            persisted_entities.append(persisted)

        persisted_relations = []
        for relation in relations:
            persisted = await self._graph_repo.upsert_relation(relation)
            persisted_relations.append(persisted)

        elapsed = int((time.monotonic() - start) * 1000)

        return ExtractionResult(
            entities=persisted_entities,
            relations=persisted_relations,
            processing_ms=elapsed,
        )

    async def query_graph(
        self,
        tenant_id: str,
        entity_ids: list[str],
        max_depth: int = 2,
    ) -> list[dict]:
        """Query the graph by traversing from seed entities."""
        results = []
        for entity_id in entity_ids:
            triples = await self._graph_repo.traverse(
                entity_id, tenant_id, max_depth=max_depth
            )
            for src, rel, tgt in triples:
                results.append({
                    "source": src.model_dump(),
                    "relation": rel.model_dump(),
                    "target": tgt.model_dump(),
                })
        return results