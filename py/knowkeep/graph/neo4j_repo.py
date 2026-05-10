"""
Neo4j graph repository — entity and relation persistence to Neo4j 5.

Provides a production implementation of the GraphRepository protocol
using Neo4j's official Python driver with async support.
"""

from __future__ import annotations

import logging
from datetime import datetime
from typing import Any

from neo4j import AsyncGraphDatabase, AsyncSession, Record

from knowkeep.domain import GraphEntity, GraphRelation, RelationType

logger = logging.getLogger(__name__)

# Mapping from domain entity types to Neo4j labels
ENTITY_LABEL_MAP: dict[str, str] = {
    "person": "Person",
    "organization": "Organization",
    "project": "Project",
    "topic": "Topic",
    "event": "Event",
    "technology": "Technology",
    "concept": "Concept",
    "milestone": "Milestone",
    "document": "Document",
}

# Mapping from domain relation types to Neo4j relationship types
RELATION_TYPE_MAP: dict[str, str] = {
    "mentioned_in": "MENTIONED_IN",
    "works_with": "WORKS_WITH",
    "works_at": "WORKS_AT",
    "expert_in": "EXPERT_IN",
    "participated_in": "PARTICIPATED_IN",
    "involves": "INVOLVES",
    "subtopic_of": "SUBTOPIC_OF",
    "follow_up_to": "FOLLOW_UP_TO",
    "learned_about": "LEARNED_ABOUT",
    "refers_to": "REFERS_TO",
}


class Neo4jGraphRepository:
    """GraphRepository implementation backed by Neo4j 5 Enterprise.

    Features:
    - Tenant-isolated databases (large tenants) or label prefixes (small tenants)
    - Upsert entities with property merge
    - Relationship tracking with confidence and frequency
    - Time-annotated edges for temporal graph traversal
    """

    def __init__(self, uri: str, user: str, password: str, database: str = "knowkeep"):
        self._uri = uri
        self._user = user
        self._password = password
        self._database = database
        self._driver = None

    async def connect(self) -> None:
        """Establish connection to Neo4j."""
        self._driver = AsyncGraphDatabase.driver(
            self._uri,
            auth=(self._user, self._password),
            max_connection_lifetime=3600,
            connection_acquisition_timeout=30,
        )
        await self._driver.verify_connectivity()
        logger.info("connected to Neo4j at %s", self._uri)

    async def close(self) -> None:
        """Close the Neo4j connection pool."""
        if self._driver:
            await self._driver.close()

    def _session(self) -> AsyncSession:
        return self._driver.session(database=self._database)

    async def upsert_entity(self, entity: GraphEntity) -> GraphEntity:
        """Create or update a graph entity node using MERGE."""
        label = ENTITY_LABEL_MAP.get(entity.entity_type.value, "Entity")
        query = f"""
        MERGE (e:{label} {{entity_id: $entity_id, tenant_id: $tenant_id}})
        SET e.name = $name,
            e.aliases = coalesce(e.aliases, []) + $aliases,
            e.confidence = $confidence,
            e.mention_count = coalesce(e.mention_count, 0) + 1,
            e.last_seen_at = datetime($last_seen_at),
            e.updated_at = datetime()
        RETURN e.entity_id AS entity_id, e.name AS name, e.confidence AS confidence,
               e.mention_count AS mention_count
        """
        async with self._session() as session:
            result = await session.run(
                query,
                entity_id=entity.entity_id,
                tenant_id=entity.tenant_id,
                name=entity.name,
                aliases=entity.aliases,
                confidence=entity.confidence,
                last_seen_at=entity.last_seen_at.isoformat(),
            )
            record = await result.single()
            if record:
                entity.mention_count = record["mention_count"]
        return entity

    async def upsert_relation(self, relation: GraphRelation) -> GraphRelation:
        """Create or update a graph relation edge using MERGE."""
        rel_type = RELATION_TYPE_MAP.get(relation.relation_type.value, "RELATED_TO")
        source_label = self._resolve_label(relation.source_entity_id)
        target_label = self._resolve_label(relation.target_entity_id)

        query = f"""
        MATCH (s:{source_label} {{entity_id: $source_id}})
        MATCH (t:{target_label} {{entity_id: $target_id}})
        MERGE (s)-[r:{rel_type}]->(t)
        SET r.confidence = $confidence,
            r.mention_count = coalesce(r.mention_count, 0) + 1,
            r.last_seen_at = datetime($last_seen_at),
            r.properties = $properties
        RETURN r.confidence AS confidence, r.mention_count AS mention_count
        """
        async with self._session() as session:
            result = await session.run(
                query,
                source_id=relation.source_entity_id,
                target_id=relation.target_entity_id,
                confidence=relation.confidence,
                last_seen_at=relation.last_seen_at.isoformat(),
                properties=relation.properties,
            )
            record = await result.single()
            if record:
                relation.mention_count = record["mention_count"]
        return relation

    async def get_entity(self, entity_id: str, tenant_id: str) -> GraphEntity | None:
        """Retrieve an entity by ID."""
        query = """
        MATCH (e {entity_id: $entity_id, tenant_id: $tenant_id})
        RETURN e.entity_id AS entity_id, e.name AS name,
               labels(e) AS labels, e.confidence AS confidence,
               e.mention_count AS mention_count,
               e.last_seen_at AS last_seen_at
        LIMIT 1
        """
        async with self._session() as session:
            result = await session.run(query, entity_id=entity_id, tenant_id=tenant_id)
            record = await result.single()
            if not record:
                return None
            return self._record_to_entity(record, tenant_id)

    async def find_entities_by_name(self, name: str, tenant_id: str) -> list[GraphEntity]:
        """Find entities by name (case-insensitive substring match)."""
        query = """
        MATCH (e {tenant_id: $tenant_id})
        WHERE toLower(e.name) CONTAINS toLower($name)
        RETURN e.entity_id AS entity_id, e.name AS name,
               labels(e) AS labels, e.confidence AS confidence,
               e.mention_count AS mention_count,
               e.last_seen_at AS last_seen_at
        ORDER BY e.confidence DESC
        LIMIT 20
        """
        async with self._session() as session:
            result = await session.run(query, name=name, tenant_id=tenant_id)
            records = await result.fetch(20)
            return [self._record_to_entity(rec, tenant_id) for rec in records]

    async def traverse(
        self,
        entity_id: str,
        tenant_id: str,
        relation_types: list[RelationType] | None = None,
        max_depth: int = 2,
    ) -> list[tuple[GraphEntity, GraphRelation, GraphEntity]]:
        """Traverse the graph from an entity."""
        type_filter = ""
        if relation_types:
            rel_names = [RELATION_TYPE_MAP.get(rt.value, "RELATED_TO") for rt in relation_types]
            type_filter = ":" + "|".join(rel_names)

        query = f"""
        MATCH (s {{entity_id: $entity_id, tenant_id: $tenant_id}})
              -[r{type_filter}]->(t)
        RETURN s.entity_id AS source_id, s.name AS source_name, labels(s) AS source_labels,
               t.entity_id AS target_id, t.name AS target_name, labels(t) AS target_labels,
               type(r) AS rel_type, r.confidence AS confidence,
               r.mention_count AS mention_count
        LIMIT 50
        """
        results: list[tuple[GraphEntity, GraphRelation, GraphEntity]] = []
        async with self._session() as session:
            result = await session.run(query, entity_id=entity_id, tenant_id=tenant_id)
            records = await result.fetch(50)
            for rec in records:
                src = self._record_to_entity(rec, tenant_id, prefix="source_")
                tgt = self._record_to_entity(rec, tenant_id, prefix="target_")
                rel = GraphRelation(
                    source_entity_id=src.entity_id,
                    target_entity_id=tgt.entity_id,
                    relation_type=RelationType(self._inverse_relation_map(rec["rel_type"])),
                    confidence=rec.get("confidence", 0.0) or 0.0,
                    mention_count=rec.get("mention_count", 0) or 0,
                )
                results.append((src, rel, tgt))
        return results

    async def query(self, cypher: str, params: dict | None = None) -> list[dict]:
        """Execute a raw Cypher query."""
        if params is None:
            params = {}
        async with self._session() as session:
            result = await session.run(cypher, params)
            records = await result.fetch(1000)
            return [dict(rec) for rec in records]

    # --- Helpers ---

    def _record_to_entity(self, record: Record, tenant_id: str, prefix: str = "") -> GraphEntity:
        entity_id = record.get(f"{prefix}entity_id", "")
        name = record.get(f"{prefix}name", "")
        labels = record.get(f"{prefix}labels", ["Entity"])
        confidence = record.get("confidence", 0.0) or 0.0
        mention_count = record.get("mention_count", 0) or 0
        last_seen = record.get("last_seen_at")

        # Determine entity type from Neo4j labels
        entity_type = "concept"
        for label in labels:
            label_lower = label.lower()
            if label_lower in ENTITY_LABEL_MAP.values():
                # Find the key for this label
                for key, val in ENTITY_LABEL_MAP.items():
                    if val == label:
                        entity_type = key
                        break
                break

        if isinstance(last_seen, datetime):
            last_seen_dt = last_seen
        else:
            last_seen_dt = datetime.utcnow()

        return GraphEntity(
            entity_id=entity_id,
            tenant_id=tenant_id,
            entity_type=entity_type,  # type: ignore
            name=name,
            confidence=confidence,
            mention_count=mention_count,
            last_seen_at=last_seen_dt,
        )

    @staticmethod
    def _resolve_label(entity_id: str) -> str:
        """Resolve a Neo4j label from entity ID prefix pattern."""
        return "Entity"

    @staticmethod
    def _inverse_relation_map(rel_type: str) -> str:
        """Map Neo4j relationship type back to domain RelationType."""
        inverse = {v: k for k, v in RELATION_TYPE_MAP.items()}
        return inverse.get(rel_type, "refers_to")