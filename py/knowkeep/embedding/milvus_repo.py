"""
Milvus vector repository — vector storage and ANN search using Milvus 2.5.

Provides production implementation of the VectorRepository protocol
with tenant-isolated partitions and IVF_PQ indexing.
"""

from __future__ import annotations

import logging
from typing import Any

from pymilvus import (
    Collection,
    CollectionSchema,
    DataType,
    FieldSchema,
    MilvusClient,
    connections,
    utility,
)

logger = logging.getLogger(__name__)


class MilvusVectorRepository:
    """VectorRepository implementation backed by Milvus 2.5.

    Design:
    - Each collection maps to an embedding model dimension (e.g., atoms_1024)
    - Tenant isolation via partition key (tenant_id)
    - IVF_PQ index for production, HNSW for recent data
    - Time-aware segments for efficient temporal filtering
    """

    def __init__(self, address: str, dimension: int = 1024):
        self._address = address
        self._dimension = dimension
        self._collection_name = f"atoms_{dimension}"
        self._collection: Collection | None = None
        self._client: MilvusClient | None = None

    async def connect(self) -> None:
        """Connect to Milvus and ensure collection exists."""
        connections.connect(alias="default", host=self._address.split(":")[0], port=self._address.split(":")[1])

        # Create collection if not exists
        if not utility.has_collection(self._collection_name):
            fields = [
                FieldSchema(name="atom_id", dtype=DataType.VARCHAR, is_primary=True, max_length=64),
                FieldSchema(name="tenant_id", dtype=DataType.VARCHAR, max_length=36),
                FieldSchema(name="embedding", dtype=DataType.FLOAT_VECTOR, dim=self._dimension),
                FieldSchema(name="created_at", dtype=DataType.INT64),
                FieldSchema(name="metadata", dtype=DataType.JSON),
            ]
            schema = CollectionSchema(fields, description=f"Atom embeddings (dim={self._dimension})")
            self._collection = Collection(name=self._collection_name, schema=schema)
            self._collection.create_partition(f"tenant_default")

            # IVF_PQ index for production
            index_params = {
                "index_type": "IVF_PQ",
                "metric_type": "COSINE",
                "params": {"m": 16, "nlist": 100},
            }
            self._collection.create_index(field_name="embedding", index_params=index_params)
            logger.info("created Milvus collection %s with IVF_PQ index", self._collection_name)
        else:
            self._collection = Collection(name=self._collection_name)

        self._collection.load()
        logger.info("connected to Milvus, collection %s loaded", self._collection_name)

    async def close(self) -> None:
        """Release resources."""
        if self._collection:
            self._collection.release()
        connections.disconnect("default")

    async def upsert(
        self,
        collection: str,
        tenant_id: str,
        atom_id: str,
        vector: list[float],
        metadata: dict | None = None,
    ) -> None:
        """Insert or update a vector embedding."""
        if metadata is None:
            metadata = {}

        # Ensure partition exists for this tenant
        partition_name = f"tenant_{tenant_id[:8]}"
        if not self._collection.has_partition(partition_name):
            self._collection.create_partition(partition_name)

        entity = {
            "atom_id": atom_id,
            "tenant_id": tenant_id,
            "embedding": vector,
            "created_at": int(metadata.get("created_at", 0)),
            "metadata": metadata,
        }

        upsert_result = self._collection.upsert([entity], partition_name=partition_name)
        logger.debug("upserted atom %s to Milvus: %s", atom_id, upsert_result)

    async def search(
        self,
        collection: str,
        tenant_id: str,
        query_vector: list[float],
        top_k: int = 100,
        filter_expr: str | None = None,
    ) -> list[tuple[str, float, dict]]:
        """Search for similar vectors."""
        if self._collection is None:
            return []

        partition_name = f"tenant_{tenant_id[:8]}"
        if not self._collection.has_partition(partition_name):
            return []

        search_params = {
            "metric_type": "COSINE",
            "params": {"nprobe": 10},
        }

        expr = filter_expr or ""

        results = self._collection.search(
            data=[query_vector],
            anns_field="embedding",
            param=search_params,
            limit=top_k,
            partition_names=[partition_name],
            expr=expr,
            output_fields=["atom_id", "tenant_id", "metadata"],
        )

        hits: list[tuple[str, float, dict]] = []
        for hits_group in results:
            for hit in hits_group:
                atom_id = hit.entity.get("atom_id", "")
                score = hit.score
                meta = hit.entity.get("metadata", {})
                hits.append((atom_id, score, dict(meta)))

        return hits

    async def delete(self, collection: str, tenant_id: str, atom_id: str) -> None:
        """Delete a vector embedding."""
        if self._collection is None:
            return
        self._collection.delete(f"atom_id == '{atom_id}' AND tenant_id == '{tenant_id}'")

    def get_collection_stats(self) -> dict[str, Any]:
        """Return collection statistics."""
        if self._collection is None:
            return {"num_entities": 0}
        return {
            "num_entities": self._collection.num_entities,
            "name": self._collection_name,
        }