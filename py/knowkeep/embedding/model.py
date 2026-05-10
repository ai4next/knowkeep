"""
BGE-M3 embedding model integration using sentence-transformers.

Provides production implementation of the EmbeddingModel protocol
for multilingual text embedding with 1024-dim output.
"""

from __future__ import annotations

import logging
from typing import Any

import numpy as np

logger = logging.getLogger(__name__)


class BGEM3EmbeddingModel:
    """BGE-M3 embedding model using sentence-transformers.

    Features:
    - 1024-dim dense embeddings (configurable)
    - Multi-language support (100+ languages, optimized for Chinese)
    - 8192 max tokens
    - Batch encoding for efficiency
    """

    def __init__(self, model_name: str = "BAAI/bge-m3", device: str = "cpu", dimension: int = 1024):
        self._model_name = model_name
        self._device = device
        self.dimension = dimension
        self._model = None

    async def initialize(self) -> None:
        """Load the BGE-M3 model (lazy initialization)."""
        from sentence_transformers import SentenceTransformer
        self._model = SentenceTransformer(
            self._model_name,
            device=self._device,
            trust_remote_code=True,
        )
        logger.info("BGE-M3 model loaded: %s (device=%s, dim=%d)", self._model_name, self._device, self.dimension)

    async def embed(self, text: str) -> np.ndarray:
        """Compute a single embedding vector."""
        if self._model is None:
            raise RuntimeError("model not initialized, call initialize() first")
        embedding = self._model.encode(text, normalize_embeddings=True)
        return np.array(embedding, dtype=np.float32)

    async def embed_batch(self, texts: list[str]) -> list[np.ndarray]:
        """Compute embeddings for multiple texts efficiently."""
        if self._model is None:
            raise RuntimeError("model not initialized, call initialize() first")
        embeddings = self._model.encode(
            texts,
            normalize_embeddings=True,
            batch_size=32,
            show_progress_bar=False,
        )
        return [np.array(emb, dtype=np.float32) for emb in embeddings]


class BGECrossEncoderReranker:
    """BGE-reranker-v2-m3 Cross-encoder for result reranking.

    Takes a query and candidate documents, produces relevance scores.
    """

    def __init__(self, model_name: str = "BAAI/bge-reranker-v2-m3", device: str = "cpu"):
        self._model_name = model_name
        self._device = device
        self._model = None

    async def initialize(self) -> None:
        """Load the cross-encoder model."""
        from sentence_transformers import CrossEncoder
        self._model = CrossEncoder(self._model_name, device=self._device)
        logger.info("BGE-reranker model loaded: %s", self._model_name)

    async def rerank(
        self, query: str, documents: list[str], top_k: int = 10
    ) -> list[tuple[int, float]]:
        """Rerank documents by relevance to query."""
        if self._model is None:
            raise RuntimeError("model not initialized")

        pairs = [[query, doc] for doc in documents]
        scores = self._model.predict(pairs)

        scored = list(enumerate(scores))
        scored.sort(key=lambda x: x[1], reverse=True)

        return scored[:top_k]