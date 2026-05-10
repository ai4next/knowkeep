"""
NATS event subscriber — bridges Go event bus to Python AI pipeline.

Listens for atom.ingested events and triggers graph extraction + embedding.
"""

from __future__ import annotations

import json
import logging

from knowkeep.domain import KnowledgeAtom
from knowkeep.graph.engine import GraphEngine
from knowkeep.embedding.service import EmbeddingService

logger = logging.getLogger(__name__)


class EventSubscriber:
    """Subscribes to domain events and coordinates AI pipeline execution."""

    def __init__(
        self,
        graph_engine: GraphEngine,
        embedding_service: EmbeddingService,
    ):
        self._graph_engine = graph_engine
        self._embedding_service = embedding_service

    async def handle_atom_ingested(self, payload: bytes) -> None:
        """Process an atom.ingested event."""
        data = json.loads(payload)
        atom = KnowledgeAtom(**data)
        logger.info("processing ingested atom %s", atom.atom_id)

        # Step 1: Knowledge graph extraction
        extraction = await self._graph_engine.process_atom(atom)
        logger.info(
            "graph extraction: %d entities, %d relations in %dms",
            len(extraction.entities),
            len(extraction.relations),
            extraction.processing_ms,
        )

        # Step 2: Compute embeddings
        dim = await self._embedding_service.embed_atom(
            str(atom.tenant_id),
            str(atom.atom_id),
            atom.content_plaintext,
            atom.language_code,
        )
        logger.info("embedded atom %s (dim=%d)", atom.atom_id, dim)