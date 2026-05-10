"""
Embedding Service — text embedding and similarity search.

Provides interfaces for computing vector representations of text
content, similarity search, and reranking.
"""

from __future__ import annotations

import abc
import logging
from typing import Protocol

import numpy as np

logger = logging.getLogger(__name__)


class EmbeddingModel(Protocol):
    """Computes vector embeddings for text inputs."""

    dimension: int = 1024

    async def embed(self, text: str) -> np.ndarray:
        """Compute a single embedding vector."""
        ...

    async def embed_batch(self, texts: list[str]) -> list[np.ndarray]:
        """Compute embeddings for multiple texts efficiently."""
        ...


class Reranker(Protocol):
    """Reranks document pairs by relevance to a query."""

    async def rerank(
        self, query: str, documents: list[str], top_k: int = 10
    ) -> list[tuple[int, float]]:
        """
        Rerank documents by relevance to the query.

        Returns list of (index, score) pairs sorted by descending relevance.
        """
        ...


class VectorRepository(abc.ABC):
    """Persistence interface for vector embeddings."""

    @abc.abstractmethod
    async def upsert(
        self, collection: str, tenant_id: str, atom_id: str, vector: list[float], metadata: dict | None = None
    ) -> None:
        """Insert or update a vector embedding."""
        ...

    @abc.abstractmethod
    async def search(
        self,
        collection: str,
        tenant_id: str,
        query_vector: list[float],
        top_k: int = 100,
        filter_expr: str | None = None,
    ) -> list[tuple[str, float, dict]]:
        """Search for similar vectors, returning (atom_id, score, metadata) tuples."""
        ...

    @abc.abstractmethod
    async def delete(self, collection: str, tenant_id: str, atom_id: str) -> None:
        """Delete a vector embedding."""
        ...


class EmbeddingService:
    """Orchestrates embedding computation and vector storage."""

    def __init__(
        self,
        model: EmbeddingModel,
        vector_repo: VectorRepository,
    ):
        self._model = model
        self._vector_repo = vector_repo
        self._collection = "atoms"

    async def embed_atom(
        self, tenant_id: str, atom_id: str, text: str, language: str = "zh-CN"
    ) -> int:
        """Compute and store embedding for a single atom. Returns dimension."""
        vector = await self._model.embed(text)
        await self._vector_repo.upsert(
            self._collection, tenant_id, atom_id, vector.tolist()
        )
        return self._model.dimension

    async def embed_batch(
        self, items: list[tuple[str, str, str, str]]
    ) -> int:
        """
        Compute and store embeddings for multiple atoms.

        Args:
            items: List of (tenant_id, atom_id, text, language) tuples.
        Returns:
            Number of successfully embedded items.
        """
        texts = [item[2] for item in items]
        vectors = await self._model.embed_batch(texts)

        count = 0
        for (tenant_id, atom_id, _, _), vector in zip(items, vectors):
            try:
                await self._vector_repo.upsert(
                    self._collection, tenant_id, atom_id, vector.tolist()
                )
                count += 1
            except Exception:
                logger.exception("failed to embed atom %s", atom_id)

        return count

    async def search(
        self,
        tenant_id: str,
        query: str,
        top_k: int = 100,
    ) -> list[tuple[str, float, dict]]:
        """Search for similar atoms by semantic similarity."""
        query_vector = await self._model.embed(query)
        return await self._vector_repo.search(
            self._collection, tenant_id, query_vector.tolist(), top_k=top_k
        )