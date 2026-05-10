"""
KnowKeep AI Worker — main entrypoint for the Python AI engine.

Listens on NATS for atom.ingested events and orchestrates:
1. Knowledge graph entity/relation extraction
2. Vector embedding computation
3. Result persistence to Neo4j and Milvus
"""

from __future__ import annotations

import asyncio
import json
import logging
import os
import signal
import sys
import time
from typing import Any

import nats

from knowkeep.domain import KnowledgeAtom
from knowkeep.graph.engine import GraphEngine
from knowkeep.graph.extractor import RegexRelationExtractor, SpacyEntityExtractor
from knowkeep.graph.neo4j_repo import Neo4jGraphRepository
from knowkeep.embedding.milvus_repo import MilvusVectorRepository
from knowkeep.embedding.model import BGEM3EmbeddingModel
from knowkeep.embedding.service import EmbeddingService

logger = logging.getLogger(__name__)

# --- Configuration ---

NATS_URL = os.getenv("NATS_URL", "nats://localhost:4222")
NEO4J_URI = os.getenv("NEO4J_URI", "bolt://localhost:7687")
NEO4J_USER = os.getenv("NEO4J_USER", "neo4j")
NEO4J_PASSWORD = os.getenv("NEO4J_PASSWORD", "knowkeep-dev")
MILVUS_ADDR = os.getenv("MILVUS_ADDR", "localhost:19530")
LOG_LEVEL = os.getenv("LOG_LEVEL", "INFO")


class AIWorker:
    """Main AI worker that processes ingested atoms."""

    def __init__(self):
        self._nats_conn: nats.NATS | None = None
        self._graph_repo: Neo4jGraphRepository | None = None
        self._vector_repo: MilvusVectorRepository | None = None
        self._graph_engine: GraphEngine | None = None
        self._embedding_service: EmbeddingService | None = None
        self._running = False

    async def start(self) -> None:
        """Initialize all connections and start listening."""
        logging.basicConfig(
            level=getattr(logging, LOG_LEVEL.upper(), logging.INFO),
            format="%(asctime)s [%(levelname)s] %(name)s: %(message)s",
        )
        logger.info("KnowKeep AI Worker starting...")

        # Step 1: Connect to Neo4j
        self._graph_repo = Neo4jGraphRepository(NEO4J_URI, NEO4J_USER, NEO4J_PASSWORD)
        await self._graph_repo.connect()
        logger.info("Neo4j connected")

        # Step 2: Connect to Milvus
        self._vector_repo = MilvusVectorRepository(MILVUS_ADDR)
        await self._vector_repo.connect()
        logger.info("Milvus connected")

        # Step 3: Initialize models
        entity_extractor = SpacyEntityExtractor()
        await entity_extractor.initialize()

        relation_extractor = RegexRelationExtractor()
        embedding_model = BGEM3EmbeddingModel()
        await embedding_model.initialize()

        # Step 4: Build engines
        self._graph_engine = GraphEngine(
            entity_extractor=entity_extractor,
            relation_extractor=relation_extractor,
            entity_resolver=None,  # TODO: implement entity resolver
            graph_repo=self._graph_repo,  # type: ignore
        )
        self._embedding_service = EmbeddingService(
            model=embedding_model,
            vector_repo=self._vector_repo,  # type: ignore
        )

        # Step 5: Connect to NATS
        self._nats_conn = await nats.connect(NATS_URL)
        logger.info("NATS connected to %s", NATS_URL)

        # Subscribe to atom.ingested events
        js = self._nats_conn.jetstream()
        await js.add_stream(name="knowkeep", subjects=["atom.>"])
        sub = await js.pull_subscribe("atom.ingested", "ai-worker")

        self._running = True
        logger.info("AI Worker ready, listening for atom.ingested events")

        # Main event loop
        while self._running:
            try:
                messages = await sub.fetch(batch=10, timeout=5)
                for msg in messages:
                    try:
                        await self._process_event(msg.data)
                        await msg.ack()
                    except Exception:
                        logger.exception("failed to process event")
                        await msg.nak()
            except nats.errors.TimeoutError:
                continue
            except asyncio.CancelledError:
                break

    async def stop(self) -> None:
        """Graceful shutdown."""
        self._running = False
        logger.info("AI Worker shutting down...")

        if self._nats_conn:
            await self._nats_conn.drain()

        if self._graph_repo:
            await self._graph_repo.close()

        if self._vector_repo:
            await self._vector_repo.close()

    async def _process_event(self, data: bytes) -> None:
        """Process a single atom.ingested event."""
        event = json.loads(data)
        atom_data = event.get("payload", event)
        atom = KnowledgeAtom(**atom_data)

        start = time.monotonic()
        logger.info("processing atom %s (type=%s)", atom.atom_id, atom.atom_type.value)

        # Step 1: Graph extraction
        if self._graph_engine:
            try:
                extraction = await self._graph_engine.process_atom(atom)
                logger.info(
                    "graph: %d entities, %d relations in %dms",
                    len(extraction.entities),
                    len(extraction.relations),
                    extraction.processing_ms,
                )
            except Exception:
                logger.exception("graph extraction failed for atom %s", atom.atom_id)

        # Step 2: Embedding computation
        if self._embedding_service and atom.content_plaintext:
            try:
                dim = await self._embedding_service.embed_atom(
                    str(atom.tenant_id),
                    str(atom.atom_id),
                    atom.content_plaintext,
                    atom.language_code,
                )
                logger.info("embedding computed for atom %s (dim=%d)", atom.atom_id, dim)
            except Exception:
                logger.exception("embedding failed for atom %s", atom.atom_id)

        elapsed = int((time.monotonic() - start) * 1000)
        logger.info("processed atom %s in %dms", atom.atom_id, elapsed)


def main() -> None:
    """Entry point for the AI worker."""
    worker = AIWorker()

    async def shutdown(sig: signal.Signals) -> None:
        logger.info("received signal %s", sig.name)
        await worker.stop()
        sys.exit(0)

    loop = asyncio.new_event_loop()
    for sig in (signal.SIGINT, signal.SIGTERM):
        loop.add_signal_handler(sig, lambda s=sig: asyncio.create_task(shutdown(s)))

    try:
        loop.run_until_complete(worker.start())
    except KeyboardInterrupt:
        loop.run_until_complete(worker.stop())
    finally:
        loop.close()


if __name__ == "__main__":
    main()