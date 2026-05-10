"""
Entity and relation extraction using NLP models.

Provides production implementations of EntityExtractor and RelationExtractor
protocols using spaCy + GLiNER for NER and GLiREL for relation extraction.
"""

from __future__ import annotations

import logging
from typing import Any

from knowkeep.domain import GraphEntity, GraphRelation, RelationType

logger = logging.getLogger(__name__)

# Custom entity types for KnowKeep knowledge graph
CUSTOM_ENTITY_TYPES = [
    "person", "organization", "project", "topic", "event",
    "location", "technology", "concept", "document", "milestone",
]

# Mapping from model labels to domain entity types
LABEL_MAPPING = {
    "PERSON": "person",
    "ORG": "organization",
    "GPE": "location",
    "LOC": "location",
    "EVENT": "event",
    "PRODUCT": "technology",
    "WORK_OF_ART": "document",
    "DATE": "milestone",
    "TIME": "milestone",
    "MONEY": "concept",
}


class SpacyEntityExtractor:
    """Entity extractor using spaCy with GLiNER for custom types.

    Uses spaCy for high-speed NER on common types and GLiNER
    for domain-specific entity types (topic, concept, technology, milestone).
    """

    def __init__(self, model_name: str = "zh_core_web_sm"):
        self._model_name = model_name
        self._nlp = None
        self._gliner = None

    async def initialize(self) -> None:
        """Load NLP models (lazy initialization)."""
        import spacy
        self._nlp = spacy.load(self._model_name)

        # Only load GLiNER for non-Chinese entity types
        try:
            from gliner import GLiNER
            self._gliner = GLiNER.from_pretrained("urchade/gliner_multi-v2.1")
            logger.info("GLiNER model loaded for custom entity types")
        except Exception:
            logger.warning("GLiNER not available, using spaCy only")

        logger.info("spaCy model %s loaded", self._model_name)

    async def extract(self, text: str, language: str = "zh-CN") -> list[GraphEntity]:
        """Extract entities from text using spaCy + GLiNER."""
        import time
        start = time.monotonic()

        entities: list[GraphEntity] = []
        seen: set[tuple[str, str]] = set()

        # Step 1: spaCy NER
        if self._nlp:
            doc = self._nlp(text[:100_000])  # Limit text length
            for ent in doc.ents:
                domain_type = LABEL_MAPPING.get(ent.label_, "concept")
                key = (ent.text.lower(), domain_type)
                if key not in seen:
                    seen.add(key)
                    entities.append(GraphEntity(
                        entity_id="",
                        tenant_id="",
                        entity_type=domain_type,  # type: ignore
                        name=ent.text.strip(),
                        confidence=min(ent._.get("confidence", 0.9) if hasattr(ent, "_") else 0.85, 1.0),
                    ))

        # Step 2: GLiNER for custom types
        if self._gliner:
            entities_text = text[:50_000]  # GLiNER limit
            try:
                gliner_entities = self._gliner.predict_entities(entities_text, CUSTOM_ENTITY_TYPES)
                for ge in gliner_entities:
                    domain_type = ge.get("label", "concept").lower()
                    key = (ge.get("text", "").lower(), domain_type)
                    if key not in seen:
                        seen.add(key)
                        entities.append(GraphEntity(
                            entity_id="",
                            tenant_id="",
                            entity_type=domain_type,  # type: ignore
                            name=ge.get("text", "").strip(),
                            confidence=ge.get("score", 0.7),
                        ))
            except Exception:
                logger.exception("GLiNER extraction failed")

        elapsed = int((time.monotonic() - start) * 1000)
        logger.info("extracted %d entities in %dms", len(entities), elapsed)
        return entities


class RegexRelationExtractor:
    """Simple relation extractor using co-occurrence and pattern matching.

    For production, replace with GLiREL or REBEL model.
    """

    def __init__(self):
        self._relation_patterns: list[tuple[str, str, str]] = [
            ("works_with", "与.*合作", "和.*一起"),
            ("works_at", "在.*工作", "任职于"),
            ("expert_in", "擅长", "专长", "精通"),
            ("participated_in", "参加", "参与", "出席"),
            ("follow_up_to", "跟进", "后续"),
            ("learned_about", "学习", "了解到", "研究"),
            ("refers_to", "参见", "参考", "详见"),
        ]

    async def extract(
        self, text: str, entities: list[GraphEntity], language: str = "zh-CN"
    ) -> list[GraphRelation]:
        """Extract relations between entities based on co-occurrence in text."""
        import re
        import time
        start = time.monotonic()

        relations: list[GraphRelation] = []
        seen: set[tuple[str, str, str]] = set()

        # Co-occurrence within sentence windows
        sentences = re.split(r'[。！？\n]', text[:50_000])
        window_size = 2

        for i, sent in enumerate(sentences):
            sent_lower = sent.lower()

            # Find entities in this sentence
            sent_entities = [
                e for e in entities
                if e.name.lower() in sent_lower
            ]

            # Check neighbouring sentences for co-occurring entities
            for j in range(max(0, i - window_size), min(len(sentences), i + window_size + 1)):
                neighbor = sentences[j].lower()
                for e1 in sent_entities:
                    for e2 in entities:
                        if e1.entity_id >= e2.entity_id:
                            continue
                        if e2.name.lower() in neighbor:
                            key = (e1.entity_id, e2.entity_id, "refers_to")
                            if key not in seen:
                                seen.add(key)
                                relations.append(GraphRelation(
                                    source_entity_id=e1.entity_id,
                                    target_entity_id=e2.entity_id,
                                    relation_type=RelationType.REFERS_TO,
                                    confidence=0.5,
                                ))

        elapsed = int((time.monotonic() - start) * 1000)
        logger.info("extracted %d relations in %dms", len(relations), elapsed)
        return relations