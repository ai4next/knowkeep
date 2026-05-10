# KnowKeep — 通用个人知识库平台 系统架构设计

## Context

为知识工作者（律师、咨询师、自媒体创作者、产品经理）打造通用知识库存储平台，作为 AI 个人知识库管家、AI 第二大脑、AI 数字分身孵化器的底层基础设施。核心目标：**构建可接入任意应用的个人知识库存储内核**。

**设计决策：**
- 部署模式：云原生（Cloud-Native Multi-Tenant SaaS）
- 技术栈：Go + Python 混合（Go 负责高性能基础设施层，Python 负责 AI/知识图谱）
- 范围：全系统设计（存储内核 + 数据模型 + API + 知识图谱 + 多端接入 + 安全 + 部署）

---

## 1. 系统架构总览

### 1.1 顶层架构图

```
                          ┌──────────────────────────────────────┐
                          │         外部客户端                    │
                          │  [浏览器插件] [桌面应用] [移动端]      │
                          │  [微信接入]  [WebHook]  [SDKs]        │
                          └──────────┬───────────────────────────┘
                                     │ HTTPS/WSS/gRPC
                          ┌──────────▼───────────────────────────┐
                          │        API Gateway (Go)              │
                          │     [Apache APISIX / Envoy]          │
                          │  限流 · 认证 · TLS终结 · 路由         │
                          └──────────┬───────────────────────────┘
                                     │
              ┌──────────────────────┼──────────────────────┐
              │                      │                      │
    ┌─────────▼────────┐  ┌──────────▼──────────┐  ┌───────▼────────┐
    │  Control Plane   │  │  Ingestion Pipeline │  │  Query Plane   │
    │     (Go)         │  │       (Go)          │  │    (Go)        │
    │  租户管理         │  │  数据源连接器        │  │  搜索路由器     │
    │  用户/组织 CRUD   │  │  内容标准化引擎      │  │  查询解析器     │
    │  计费/配额        │  │  去重 & 规范化        │  │  混合排序       │
    │  配置服务         │  │  流水线编排           │  │  结果合并       │
    └─────────┬────────┘  └──────────┬──────────┘  └───────┬────────┘
              │                      │                      │
              └──────────────────────┼──────────────────────┘
                                     │
                          ┌──────────▼───────────────────────────┐
                          │       消息总线 (NATS JetStream)        │
                          │  事件溯源 / 异步通信                    │
                          └──────────┬───────────────────────────┘
                                     │
              ┌──────────────────────┼──────────────────────┐
              │                      │                      │
    ┌─────────▼────────┐  ┌──────────▼──────────┐  ┌───────▼────────┐
    │  知识图谱引擎     │  │  AI 处理流水线       │  │  嵌入服务       │
    │  (Python)        │  │  (Python)           │  │  (Python)      │
    │  实体抽取         │  │  摘要生成            │  │  文本嵌入       │
    │  关系挖掘         │  │  RAG 编排            │  │  重排序         │
    │  图谱推理         │  │  数字分身            │  │  跨语言对齐     │
    │  时间知识追踪     │  │  周报生成            │  │  CLIP (规划中)  │
    └─────────┬────────┘  └──────────┬──────────┘  └───────┬────────┘
              │                      │                      │
              └──────────────────────┼──────────────────────┘
                                     │
                          ┌──────────▼───────────────────────────┐
                          │           数据湖仓层                   │
                          │  ┌──────────┐ ┌──────────┐ ┌───────┐ │
                          │  │PostgreSQL│ │  MinIO   │ │  S3   │ │
                          │  │(元数据)  │ │(对象存储)│ │(BLOB) │ │
                          │  └──────────┘ └──────────┘ └───────┘ │
                          │  ┌──────────┐ ┌──────────┐ ┌───────┐ │
                          │  │  Redis   │ │  Neo4j   │ │ Milvus│ │
                          │  │ (缓存)   │ │ (图谱)   │ │(向量) │ │
                          │  └──────────┘ └──────────┘ └───────┘ │
                          │  ┌──────────┐ ┌──────────┐           │
                          │  │ClickHouse│ │  Kafka   │           │
                          │  │(分析)    │ │(事件日志)│           │
                          │  └──────────┘ └──────────┘           │
                          └──────────────────────────────────────┘
```

### 1.2 Go vs Python 职责划分

| 层 | 语言 | 职责 | 理由 |
|---|------|------|------|
| API Gateway | Go | 请求路由、认证、限流、TLS终结 | 低延迟、高并发 |
| Control Plane | Go | 租户/用户管理、计费、配置 | CRUD 密集、事务性 |
| Ingestion Pipeline | Go | 数据源连接器、内容标准化、去重、编排 | 高吞吐 I/O、流处理 |
| Query Plane | Go | 搜索路由、混合排序、结果合并 | 低延迟扇出查询 |
| 知识图谱引擎 | Python | 实体抽取、关系挖掘、图谱推理、时间追踪 | HuggingFace/transformers 生态 |
| AI 处理流水线 | Python | 摘要、RAG、数字分身、周报 | LangChain/LlamaIndex、LLM SDK |
| 嵌入服务 | Python | 文本嵌入、重排序、跨语言对齐 | sentence-transformers、FlagEmbedding |

### 1.3 服务间通信

```
同步调用 (Request/Response):
  Go ↔ Go:     gRPC (低延迟)
  Go ↔ Python: gRPC (protobuf 契约)
  客户端 ↔ GW: REST / GraphQL / WebSocket

异步事件驱动:
  Go → NATS JetStream → Python  (摄入事件、处理请求)
  Python → NATS JetStream → Go  (完成回调、状态更新)
  所有服务 → NATS KV Store → 配置变更

流式处理:
  Connectors → Kafka → Content Normalizer  (大容量原始数据)
```

---

## 2. 存储内核设计 (Go)

### 2.1 通用数据模型：KnowledgeAtom

核心洞察：所有个人知识都可以抽象为 **KnowledgeAtom** —— 一个带时间戳、类型标记、版本控制、来源溯源的信息单元。

```protobuf
message KnowledgeAtom {
  string atom_id = 1;              // UUIDv7（时间有序）
  string tenant_id = 2;            // 多租户分区键
  string user_id = 3;              // 租户内所有者

  AtomType atom_type = 4;          // 枚举类型
  oneof atom_payload {             // 类型特化载荷
    ChatMessage chat_message = 10;
    Bookmark bookmark = 11;
    Note note = 12;
    Document document = 13;
    AudioTranscript audio_transcript = 14;
    WebClipping web_clipping = 15;
    EmailMessage email_message = 16;
    CalendarEvent calendar_event = 17;
    CodeSnippet code_snippet = 18;
    Image image = 19;
  }

  // 通用元数据
  string title = 20;               // 自动或手动生成的标题
  string content_markdown = 21;    // 标准化正文（Markdown）
  string content_plaintext = 22;   // 纯文本（用于嵌入/索引）
  string language_code = 23;       // BCP-47

  // 溯源信息
  string source_connector_id = 30; // 摄入连接器标识
  string source_uri = 31;          // 原始URL/消息ID/文件路径
  string source_fingerprint = 32;  // 内容哈希去重（SHA-256）

  // 时间信息
  Timestamp occurred_at = 40;      // 事件发生时间
  Timestamp ingested_at = 41;      // 系统接收时间
  Timestamp updated_at = 42;       // 最后修改时间

  // 组织信息
  repeated string tag_ids = 50;
  repeated string collection_ids = 51;
  repeated EntityRef extracted_entities = 52;

  // 生命周期
  LifecycleState state = 60;       // ACTIVE | ARCHIVED | DELETED | PROCESSING
  map<string, string> custom_attrs = 61;  // 扩展属性
  int64 version = 62;              // 乐观锁
}

enum AtomType {
  ATOM_TYPE_UNSPECIFIED = 0;
  ATOM_TYPE_CHAT_MESSAGE = 1;
  ATOM_TYPE_BOOKMARK = 2;
  ATOM_TYPE_NOTE = 3;
  ATOM_TYPE_DOCUMENT = 4;
  ATOM_TYPE_AUDIO_TRANSCRIPT = 5;
  ATOM_TYPE_WEB_CLIPPING = 6;
  ATOM_TYPE_EMAIL = 7;
  ATOM_TYPE_CALENDAR_EVENT = 8;
  ATOM_TYPE_CODE_SNIPPET = 9;
  ATOM_TYPE_IMAGE = 10;
}

message EntityRef {
  string entity_id = 1;
  float confidence = 2;
  int32 offset_start = 3;          // content_plaintext 中的字符偏移
  int32 offset_end = 4;
}
```

### 2.2 数据库选型矩阵

| 数据库 | 用途 | 关键数据 | 理由 |
|--------|------|----------|------|
| **PostgreSQL 16** + pgvector | 主元数据存储、关系查询、轻量向量搜索 | KnowledgeAtom 元数据、用户、租户、标签、API Key、审计日志 | ACID 事务、丰富索引、pgvector 向量支持、成熟高可用(Patroni) |
| **MinIO** (S3 兼容) | 对象/Blob 存储 | 完整原始内容(文件、Markdown、图片、PDF)、音频文件 | S3 API 兼容、本地或云部署、纠删码 |
| **Neo4j 5 Enterprise** | 知识图谱 | 实体、关系、时间边、置信度 | 原生图存储、Cypher 路径查询 |
| **Milvus** (分布式) | 向量数据库 | 文本嵌入(1024/1536维)、图片嵌入(规划中) | 专用 ANN 搜索、IVF/HNSW 索引、混合标量+向量过滤 |
| **Redis Cluster** | 缓存、会话、限流 | 热知识卡片、查询缓存、用户Session、嵌入缓存 | 亚毫秒延迟、丰富数据结构 |
| **ClickHouse** | 分析、审计追踪 | API 使用日志、查询分析、存储增长趋势 | 列式存储、高压缩比、快速聚合 |
| **Kafka** | 事件流日志 | 原始事件日志、CDC、分析流水线输入 | 持久化日志、可回放 |
| **NATS JetStream** | 系统内异步消息 | 摄入完成事件、处理命令、状态更新 | 轻量低延迟、内置 KV Store |

### 2.3 数据摄入流水线

```
                    数据源专属连接器
                              │
   ┌──────────────────────────┼──────────────────────────┐
   │                          │                          │
   ▼                          ▼                          ▼
[WeChat     ]          [Browser Ext    ]         [Notion API    ]
[Connector  ]          [Connector      ]         [Connector     ]
[消息解析   ]          [HTML解析       ]         [Block解析     ]
[媒体下载   ]          [截图OCR        ]         [附件下载      ]
   │                          │                          │
   └──────────────────────────┼──────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────┐
              │   Content Normalizer (Go)     │
              │  • HTML → Markdown 转换       │
              │  • 语言检测                    │
              │  • 句子分割                    │
              │  • PII 脱敏 (可选)             │
              │  • 图片/音频 → 对象存储        │
              │  • SHA-256 内容指纹            │
              │  • 布隆过滤器去重检查          │
              └───────────────┬───────────────┘
                              │
                              ▼
              ┌───────────────────────────────┐
              │  KnowledgeAtom Builder (Go)   │
              │  • 映射到 AtomType             │
              │  • 分配 UUIDv7                │
              │  • 附加租户/用户上下文          │
              │  • 写入 PostgreSQL             │
              │  • 原始数据存入 MinIO           │
              │  • 发布 NATS 事件:             │
              │    "atom.ingested.{tenant}"   │
              └───────────────────────────────┘
```

**去重策略：**
- Redis 中每个租户的布隆过滤器（快速指纹去重）
- PostgreSQL 精确指纹匹配（二次确认）
- Python 异步近去重（语义相似度 > 0.95，延迟处理）

### 2.4 多租户隔离策略

```
列级隔离（主策略）：
  - 所有表以 tenant_id UUID NOT NULL 作为首列
  - PostgreSQL 行级安全策略 (RLS):
    CREATE POLICY tenant_isolation ON knowledge_atoms
      USING (tenant_id = current_setting('app.current_tenant')::UUID);
  - Go 中间件自动设置 app.current_tenant

Neo4j:
  - 大租户：独立数据库（Neo4j multi-database）
  - 小租户：标签前缀命名空间

Milvus:
  - 分区键：tenant_id

MinIO:
  - 独立 Bucket 或前缀：knowkeep-{tenant_id}-{env}/

Redis:
  - Key 前缀：{tenant_id}:{resource_type}:{id}

NATS:
  - Subject 层级：knowkeep.{tenant_id}.{service}.{event}
```

### 2.5 API 设计

```
REST API (对外):
  /api/v1/atoms              知识原子 CRUD
  /api/v1/atoms/search        全文 + 语义搜索
  /api/v1/atoms/batch         批量摄入
  /api/v1/graph/entities      实体 CRUD
  /api/v1/graph/query         图谱查询（Cypher 透传）
  /api/v1/ai/ask              自然语言问答 (RAG)
  /api/v1/ai/summarize        摘要生成
  /api/v1/ai/review/weekly    生成周报
  /api/v1/ai/digital-twin/query  数字分身查询
  /api/v1/tags                标签管理
  /api/v1/collections         收藏集管理
  /api/v1/connectors          连接器配置
  /api/v1/webhooks            Webhook 注册

gRPC API (内部 + SDK):
  knowkeep.storage.v1.KnowledgeAtomService
  knowkeep.search.v1.SearchService
  knowkeep.graph.v1.GraphService
  knowkeep.ai.v1.AIService
  knowkeep.tenant.v1.TenantService

GraphQL API:
  /api/v1/graphql             灵活读取（复杂嵌套数据单次查询）

WebSocket:
  /ws/v1/realtime             实时 Atom 更新、处理状态推送
```

---

## 3. 知识图谱引擎 (Python)

### 3.1 实体抽取流水线

```
              NATS: "atom.ingested.{tenant}"
                          │
                          ▼
              ┌───────────────────────────────────────────┐
              │  实体抽取 (spaCy + GLiNER)                  │
              │  • 命名实体识别                              │
              │  • 自定义实体类型:                            │
              │    PERSON, ORG, PROJECT, TOPIC, EVENT,       │
              │    LOCATION, TECHNOLOGY, CONCEPT, DOCUMENT   │
              │  • Span 级置信度                             │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  实体消歧 & 规范化                          │
              │  • 与已有实体模糊匹配 (RapidFuzz, 向量相似度)│
              │  • 合并或创建新实体节点                     │
              │  • 更新实体画像 (累积提及、别名、时间窗口)   │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  关系抽取 (REBEL / GLiREL)                  │
              │  关系类型:                                   │
              │    WORKS_WITH, MENTIONED_IN, PART_OF,       │
              │    PRECEDES, REFERS_TO, FOLLOW_UP_TO,       │
              │    LEARNED_ABOUT_AT, RELATED_TO_EXPERTISE   │
              │  每条三元组附带置信度                        │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  时间标注                                    │
              │  • 边标记时间戳                              │
              │  • 创建月/季度 TEMPORAL_CONTEXT 节点        │
              │  • 追踪实体演化："关于 X 的知识随时间增长"   │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  图谱写入 (Neo4j)                            │
              │  • Upsert 实体、关系                         │
              │  • 更新关系权重                              │
              │  • 发布 NATS: "graph.updated.{tenant}"     │
              └───────────────────────────────────────────┘
```

### 3.2 图谱 Schema

```
节点标签:

(:Tenant {tenant_id, name, created_at})
(:User {user_id, name, email})

实体分类:
  (:Person {org, title})               — 真实人物
  (:Organization {domain, industry})   — 组织
  (:Project {status, deadline})        — 项目
  (:Topic {keywords[], parent_topic_id}) — 主题（层级）
  (:Event {event_type, location})      — 事件（会议、活动）
  (:Document {atom_id, file_type})     — 文档
  (:Technology {category})             — 技术
  (:Concept {definition, domain})      — 抽象概念
  (:Milestone {significance})          — 重要时间节点
  (:Expertise {proficiency_level})     — 技能/知识领域

(:KnowledgeAtom {atom_id, occurred_at, atom_type, title})

关系类型:

(:Entity)-[:MENTIONED_IN {confidence, count}]->(:KnowledgeAtom)
(:Person)-[:WORKS_WITH {context, strength}]->(:Person)
(:Person)-[:WORKS_AT {role, start, end}]->(:Organization)
(:Person)-[:EXPERT_IN {level, evidence_count}]->(:Topic)
(:Person)-[:PARTICIPATED_IN {role}]->(:Event)
(:Project)-[:INVOLVES]->(:Person)
(:Topic)-[:SUBTOPIC_OF]->(:Topic)
(:Event)-[:HAPPENED_AT]->(:Milestone)
(:KnowledgeAtom)-[:FOLLOW_UP_TO]->(:KnowledgeAtom)    — 对话线索
(:Person)-[:LEARNED_ABOUT {depth}]->(:Topic)          — 知识成长
(:Topic)-[:LEARNED_AT]->(:Milestone)                  — 学习时间
```

### 3.3 置信度模型

```
entity_mention 置信度 = 加权平均(
  NER 模型置信度 (GLiNER)    × 0.4,
  实体消歧余弦相似度          × 0.3,
  租户内共现频率              × 0.2,
  用户修正反馈信号            × 0.1
)

relation 置信度 = 加权平均(
  关系抽取模型置信度          × 0.5,
  跨 Atom 共提频率            × 0.3,
  显式定义 (用户标签)         × 0.2
)

阈值:
  ≥ 0.7: 默认纳入搜索结果
  0.4–0.7: 候选边（标注"可能关联"）
  < 0.4: 忽略但保留用于模型改进
```

---

## 4. AI 处理流水线 (Python)

### 4.1 RAG 架构

```
用户查询: "去年我和XX客户讨论的定价方案是什么？"
                          │
                          ▼
              ┌───────────────────────────────────────────┐
              │  查询理解 (LLM: Qwen3-8B)                  │
              │  • 分解子查询                              │
              │  • 提取时间范围: "去年" → [2025-01-01,      │
              │    2025-12-31]                             │
              │  • 提取实体: "XX客户"                       │
              │  • 提取主题: "定价方案"                     │
              │  • HyDE 生成假设文档                       │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  多路混合检索                              │
              │                                            │
              │  ┌─────────────────────────────┐          │
              │  │ Path 1: 图谱遍历 (Neo4j)    │          │
              │  │ • 定位实体 "XX客户"         │          │
              │  │ • 沿 MENTIONED_IN 遍历      │          │
              │  │ • 时间范围过滤              │          │
              │  │ • 关系强度加权              │          │
              │  └───────────┬─────────────────┘          │
              │              │                             │
              │  ┌───────────▼─────────────────┐          │
              │  │ Path 2: 向量搜索 (Milvus)   │          │
              │  │ • 查询+HyDE 文本嵌入         │          │
              │  │ • ANN + 时间+实体过滤        │          │
              │  │ • Top-100 候选              │          │
              │  └───────────┬─────────────────┘          │
              │              │                             │
              │  ┌───────────▼─────────────────┐          │
              │  │ Path 3: 全文搜索 (PG)       │          │
              │  │ • tsquery 中文分词           │          │
              │  │ • BM25 排序                 │          │
              │  │ • 时间+实体过滤              │          │
              │  └───────────┬─────────────────┘          │
              │              │                             │
              └──────────────┼─────────────────────────────┘
                             │
                             ▼
              ┌───────────────────────────────────────────┐
              │  混合融合 & 重排序                          │
              │  • RRF (Reciprocal Rank Fusion) 三路合并   │
              │  • BGE-Reranker-v2-m3 精排 Top-30          │
              │  • MMR 多样性过滤                           │
              │  • 返回 Top-10 + 来源引用                   │
              └───────────────┬───────────────────────────┘
                              │
                              ▼
              ┌───────────────────────────────────────────┐
              │  答案生成 (LLM: Qwen3-72B)                 │
              │  • 上下文: Top chunks + 图谱上下文          │
              │  • 结构化输出:                              │
              │    { answer, sources, timeline,            │
              │      related_entities, confidence }        │
              └───────────────────────────────────────────┘
```

### 4.2 嵌入模型选型

| 模型 | 维度 | 用途 | 最大Token | 语言 |
|------|------|------|-----------|------|
| BAAI/bge-m3 | 1024 | 主文本嵌入（多语言） | 8192 | 100+ 语言（中文优化） |
| BAAI/bge-large-zh-v1.5 | 1024 | 中文专项优化 | 512 | 中文 |
| BAAI/bge-reranker-v2-m3 | — | Cross-encoder 重排序 | 8192 | 多语言 |
| Jina-embeddings-v3 | 1024 | 长文档嵌入 | 8192 | 多语言 |

**Milvus 索引策略：**
- 主索引: IVF_PQ + cosine 相似度
- 分段: 每租户每月一个 segment（高效时间过滤）
- 近期待处理: HNSW（最近 7 天，快速插入），后迁移 IVF_PQ
- 分离 Collection: atom 正文嵌入 vs 实体描述嵌入

### 4.3 数字分身人格建模

```
阶段:

1. 数据聚合
   - 用户全部 KnowledgeAtom（可能跨越数年）
   - 写作风格样本（笔记、消息、邮件）
   - 决策历史（会议记录、消息中提取）
   - 专业知识图谱（知道什么、深度如何）
   - 对话模式（微信消息、邮件语气）

2. 人格提取
   a. 写作风格模型:
      - 基于用户文本 LoRA 微调 Qwen3-8B
      - 捕获: 词汇范围、句长分布、正式度、幽默模式
   b. 观点/价值观模型:
      - 从图谱中提取各主题立场
      - 构建主题加权位置向量
      - 分类: 务实/理想主义、细节/大局
   c. 知识模型:
      - 专业深度图: Topic × Depth × Confidence
      - 时间衰减: 近期讨论的话题更"鲜活"
      - 盲区识别: 交互过但无专业知识的话题
   d. 交互风格:
      - 响应延迟模式
      - 提问频率
      - 同意/反对比例

3. 运行时 (Python, gRPC 服务)
   查询 → 检索相关知识 + 人格上下文 →
   微调模型生成 → 风格过滤 → 返回

4. 持续进化
   - 新 Atom 增量更新分身模型
   - 每周批量 LoRA 权重重训
   - 用户反馈闭环: "这像我" / "我不会这么说"
```

---

## 5. 多端接入层

### 5.1 浏览器插件

```
Chrome/Edge/Firefox 插件 (Manifest V3):
  - Content Script: Readability.js 提取页面正文
  - Background SW: Token 管理、API 通信
  - Side Panel: 快速保存、标签、搜索已有知识
  - 右键菜单: "保存到 KnowKeep"
  - 快捷键: Ctrl+Shift+K 捕获当前页面
  - 离线队列: 断网时暂存，上线后同步
```

### 5.2 微信/IM 接入

```
方案 A: 微信公众号（首选）
  → 用户转发消息/图片/链接到 KnowKeep 公众号
  → 后端接收消息推送 → 解析 → KnowledgeAtom
  → OCR (图片)、ASR (语音 via Whisper)
  → 回复: "已保存。检测到关键词：[客户A], [报价]"

方案 B: 企业微信机器人
  → 群聊中 @机器人 保存指定消息
  → /save 命令保存到个人知识库

方案 C: 本地微信数据库读取器（辅助）
  → 导出微信 SQLite 数据库 → 批量导入历史聊天记录

通用 IM Webhook:
  POST /api/v1/webhooks/im
  兼容 Slack、Telegram、钉钉、飞书 Bot 格式
```

### 5.3 笔记应用连接器 (Go 接口模式)

```go
type NoteConnector interface {
    Connect(ctx context.Context, auth AuthConfig) (*ConnectorSession, error)
    ListNotebooks(ctx context.Context, session *ConnectorSession) ([]Notebook, error)
    ListPages(ctx context.Context, session *ConnectorSession, notebookID string, cursor string) ([]Page, string, error)
    SyncPage(ctx context.Context, session *ConnectorSession, pageID string) (*KnowledgeAtom, error)
    Watch(ctx context.Context, session *ConnectorSession) (<-chan PageEvent, error)
}
```

首批支持: Notion (OAuth2)、Obsidian (本地文件夹监听)、飞书 (Open API)、语雀 (API)

### 5.4 统一 SDK

```
Go SDK:       github.com/knowkeep/knowkeep-go
Python SDK:   pip install knowkeep-client
TypeScript:   npm install @knowkeep/client
Java/Kotlin:  Maven Central knowkeep-client
Swift:        Swift Package Manager

每个 SDK 提供: Auth、Atom CRUD、Search、WebSocket、重试/缓存
```

### 5.5 Webhook 事件系统

```
事件类型:
  atom.created / atom.updated / atom.deleted
  atom.processing_complete
  graph.entity_created / graph.relation_created
  weekly_review.generated

Webhook 注册:
  POST /api/v1/webhooks
  { url, events[], secret (HMAC-SHA256), active }

投递保证:
  - At-least-once, 指数退避重试
  - X-KnowKeep-Signature 头 HMAC 签名
  - 24h 内最多重试 5 次
```

---

## 6. 安全与隐私

### 6.1 数据加密

```
静态加密:
  PostgreSQL: 存储层 TDE + pg_tde 列级加密（敏感字段）
  MinIO: SSE-C（客户密钥服务端加密），每租户独立密钥
  Milvus: 基础设施级磁盘加密 (LUKS/KMS)
  Neo4j: Enterprise 文件级静态加密
  所有 K8s PV: KMS 插件加密

传输加密:
  外部流量: TLS 1.3（强制，不可降级）
  内部服务网格: mTLS via Istio
  gRPC: 默认 TLS
  Redis: TLS + 客户端证书

端到端加密 E2EE (高级租户):
  - 客户端对称加密 (AES-256-GCM)
  - Argon2id 密钥派生（用户口令 + salt）
  - 元数据（时间戳、类型、标签结构）不加密以保证基础组织功能
  - 限制: E2EE 租户无法使用服务端全文搜索
  - 可选功能，非默认
```

### 6.2 认证与授权

```
认证:
  主方案: OAuth 2.0 + OpenID Connect
    → 社交登录: Google, GitHub, 微信, Apple
    → SAML 企业 SSO
  编程访问: API Keys
    → 格式: kk_live_<32字节随机数>
    → SHA-256 哈希后存储
  MFA: TOTP (RFC 6238), 管理员操作强制，用户可选
  Session: JWT Access Token (15min) + Refresh Token (7天，轮转)

授权 (RBAC):
  角色: {owner, admin, editor, viewer}
  资源: {tenant, atoms, graph, ai, billing}
  操作: {create, read, update, delete, export, share}
  策略引擎: Open Policy Agent (OPA)
```

### 6.3 GDPR 合规

- **访问权**: POST /api/v1/gdpr/export → 完整数据归档 (JSON + 文件)
- **删除权**: POST /api/v1/gdpr/delete → 软删除，30 天后硬删除
- **可移植权**: 标准格式导出
- **限制处理**: API 标志暂停用户 AI 处理
- **同意管理**: AI 处理细粒度同意（摘要、数字分身、图谱），版本追踪
- **数据驻留**: 租户可选区域 (cn-north-1, us-east-1, eu-west-1)

---

## 7. 部署架构

### 7.1 Kubernetes 拓扑

```
                    ┌─────────────────────────────────────────────┐
                    │           Kubernetes Cluster                 │
                    │                                              │
                    │  ┌─────────────────────────────────────────┐│
                    │  │         Ingress / Gateway NS             ││
                    │  │  [APISIX Ingress] [cert-manager]        ││
                    │  └─────────────────────────────────────────┘│
                    │                                              │
                    │  ┌─────────────────────────────────────────┐│
                    │  │        Go Services NS                    ││
                    │  │  [api-gateway] [control-plane]          ││
                    │  │  [ingestion-svc] [query-plane]          ││
                    │  │  Runtime: Go 1.23 / distroless          ││
                    │  │  HPA: CPU > 70% → scale                ││
                    │  └─────────────────────────────────────────┘│
                    │                                              │
                    │  ┌─────────────────────────────────────────┐│
                    │  │        Python Services NS                ││
                    │  │  [kg-engine] [ai-pipeline]              ││
                    │  │  [embedding-svc] [digital-twin]         ││
                    │  │  GPU node selector (NVIDIA A10/L40S)    ││
                    │  │  HPA: GPU utilization > 60%             ││
                    │  └─────────────────────────────────────────┘│
                    │                                              │
                    │  ┌─────────────────────────────────────────┐│
                    │  │        Data Services NS                  ││
                    │  │  PostgreSQL (CloudNativePG, 1P+2R)      ││
                    │  │  Neo4j (3-node cluster)                 ││
                    │  │  Milvus (proxy+query+data+index)        ││
                    │  │  MinIO (4-node tenant pool)             ││
                    │  │  Redis (6-node: 3M+3R)                  ││
                    │  │  NATS (3-node JetStream)                ││
                    │  └─────────────────────────────────────────┘│
                    │                                              │
                    │  ┌─────────────────────────────────────────┐│
                    │  │        Observability NS                  ││
                    │  │  [Grafana] [Prometheus] [Loki] [Tempo]  ││
                    │  │  [OpenTelemetry Collector]              ││
                    │  └─────────────────────────────────────────┘│
                    └─────────────────────────────────────────────┘
```

### 7.2 服务扩缩容

| 服务 | 基础副本 | 扩容触发 | 资源配置 |
|------|---------|----------|---------|
| api-gateway | 3 | CPU > 70%, RPS > 10k | 2 CPU, 4 GB |
| ingestion-svc | 3 | Queue depth > 1000 | 2 CPU, 4 GB |
| query-plane | 3 | P99 > 500ms | 2 CPU, 4 GB |
| kg-engine | 2 | NATS pending > 500 | 2 CPU, 8 GB, 1 GPU |
| ai-pipeline | 3 | Queue depth > 50 | 4 CPU, 16 GB, 1 GPU |
| embedding-svc | 4 | P99 > 200ms | 2 CPU, 8 GB, 1 GPU |
| digital-twin | 2 | Queue depth > 10 | 4 CPU, 32 GB, 2 GPU |

### 7.3 可观测性

```
Metrics (Prometheus + Grafana):
  Golden Signals: P50/P95/P99延迟 · RPS · 错误率 · CPU/GPU/内存/队列深度
  业务指标: 摄入速率 · 搜索QPS · 图谱实体数 · 活跃用户 · GPU利用率$

分布式追踪 (OpenTelemetry + Tempo):
  - 每个 gRPC 调用和 NATS 消息携带 W3C Trace Context
  - 采样: 错误 100%, 成功 10% (自适应)

日志 (Loki):
  - 结构化 JSON: timestamp, level, service, trace_id, tenant_id, message

告警 (AlertManager → PagerDuty):
  - Critical: API 错误率 > 1%, P99 > 2000ms, 摄入停滞 > 5min
  - Warning: 磁盘 > 80%, GPU 队列 > 200, 嵌入 P99 > 500ms
```

---

## 8. 数据流演练

### 8.1 微信对话保存→搜索完整流程

```
步骤1: 用户转发微信对话到 KnowKeep 公众号
  用户: "刚才和XX客户通了电话，讨论了第三季度的定价方案..."

步骤2: 微信服务器推送 XML 消息到 KnowKeep Webhook
  POST https://api.knowkeep.com/webhooks/wechat
  API Gateway 验证微信签名 → 路由到 WeChat Connector

步骤3: Content Normalizer 处理
  - 语言检测: zh-CN
  - SHA-256 指纹 → 布隆过滤器去重 → 通过
  - 文本标准化

步骤4: KnowledgeAtom Builder 创建
  atom_id: UUIDv7, atom_type: CHAT_MESSAGE
  title: "与XX客户的通话记录"
  content_markdown: "刚才和XX客户通了电话..."
  occurred_at: 2025-01-10T14:30:00Z
  state: PROCESSING
  → 写入 PostgreSQL (元数据)
  → 存储 MinIO: knowkeep-tenant-abc/atoms/{id}/content.md
  → 发布 NATS: knowkeep.tenant-abc.atom.ingested

步骤5: KG Engine 异步处理 (Python)
  GLiNER NER 识别: "XX客户"→PERSON(0.95), "定价方案"→TOPIC(0.82)
  实体消歧: "XX客户" → 匹配已有实体节点 ent-123
  关系抽取: (Person:XX客户)-[MENTIONED_IN]→(Atom), (Person:XX客户)-[DISCUSSED]→(Topic:定价策略)
  → 写入 Neo4j
  → 更新 PostgreSQL: state=ACTIVE

步骤6: Embedding Service 处理
  BGE-m3("刚才和XX客户通了电话...") → 1024-dim 向量
  → 插入 Milvus: collection atoms_1024, partition tenant-abc

步骤7: 六个月后用户搜索 "去年和XX客户的会议纪要"
  Query Understanding (Qwen3-8B):
    "去年" → [2025-01-01, 2025-12-31]
    "XX客户" → entity_id ent-123
    "会议纪要" → atom_type filter [NOTE, CHAT_MESSAGE]
    HyDE 生成假设文档

  三路并行检索:
    Neo4j: 图谱实体遍历 → 23 atoms
    Milvus: ANN 向量搜索 + 时间/实体过滤 → Top-100
    PostgreSQL: 中文全文搜索 tsquery → 15 atoms

  RRF 三路融合 → 85 unique → BGE-Reranker 精排 Top-30 → MMR → Top-10
  总耗时: ~320ms

步骤8: 返回结果
  { results: [{atom_id, title, snippet, score: 0.93, highlights}...],
    query_understanding: {temporal_range, entities, intent},
    took_ms: 320 }
```

---

## 9. 技术栈总览

| 类别 | 技术 | 用途 |
|------|------|------|
| 语言 | Go 1.23, Python 3.12 | 主要语言 |
| IDL | Protocol Buffers, OpenAPI 3.1 | API 契约 |
| Go Web | Fiber + ConnectRPC | HTTP/gRPC 服务 |
| Go ORM | Ent (Facebook), sqlx | 数据库访问 |
| Python AI | LangChain + LlamaIndex | RAG 编排 |
| Python NLP | spaCy 3.8, GLiNER, GLiREL | 实体/关系抽取 |
| Python ML | PyTorch 2.4, Transformers | 模型训练/推理 |
| LLM 推理 | vLLM | LLM 推理服务器 |
| LLM 模型 | Qwen3 (8B + 72B) | 主力模型 |
| 嵌入模型 | BGE-M3, BGE-Reranker-v2-M3 | 文本嵌入/排序 |
| ASR | Whisper Large v3 | 语音识别 |
| 关系数据库 | PostgreSQL 16 + pgvector | 元数据、轻量向量 |
| 图数据库 | Neo4j 5 Enterprise | 知识图谱 |
| 向量数据库 | Milvus 2.5 (分布式) | ANN 向量搜索 |
| 缓存 | Redis 7 Cluster | 缓存、会话 |
| 分析 | ClickHouse | 分析、审计 |
| 对象存储 | MinIO | 文件/Blob 存储 |
| 消息队列 | NATS 2.10 JetStream | 异步消息 |
| 事件日志 | Kafka 3.7 | 事件流 |
| API 网关 | Apache APISIX | 网关、路由 |
| 服务网格 | Istio (Ambient) | mTLS、流量管理 |
| 编排 | Kubernetes 1.31 | 部署 |
| GitOps | Flux CD | 部署自动化 |
| 可观测性 | OpenTelemetry, Grafana, Prometheus, Loki, Tempo | 监控/追踪/日志 |
| 密钥管理 | HashiCorp Vault | 密钥、加密 Key |
| CI/CD | GitHub Actions / Tekton | 构建部署 |
| IaC | Terraform / Pulumi | 基础设施即代码 |

---

## Verification

设计文档完成后，验证方法：
1. **架构评审**: 与团队过一遍数据模型、服务拆分、接口契约
2. **数据流走查**: 用 8.1 节的端到端场景逐步骤检查，确认无断点
3. **关键决策确认**: 数据库选型（PostgreSQL + Neo4j + Milvus + MinIO）、消息总线（NATS + Kafka 双轨）、模型选型（Qwen3 + BGE-M3）
4. **安全审查**: 多租户隔离策略、加密层次、GDPR 合规
5. **下一步**: 基于本文档创建 proto 定义文件 → 生成 SDK → 实现 Go 存储内核 → 实现 Python AI 流水线

---

## 10. 实现状态 (2026-05-10)

### 已实现 (52 个文件)

| 模块 | 文件 | 状态 |
|------|------|------|
| **Proto 定义** | 3 services (storage, search, graph) | 完成 |
| **Go 领域模型** | KnowledgeAtom, Tag, Collection, AtomFilter, SearchResult | 完成 |
| **Go 接口** | AtomRepository, SearchRepository, EventBus, FingerprintChecker, UnitOfWork | 完成 |
| **Go PostgreSQL** | atom_repo.go (CRUD + Batch + List + FTS), tag_repo.go | 完成 |
| **Go NATS** | eventbus_nats.go (JetStream, consumer groups) | 完成 |
| **Go Redis** | fingerprint_redis.go (tenant-scoped bloom filter) | 完成 |
| **Go 业务层** | ingestion.go (dedup→normalize→persist→event), search.go (hybrid/ft/vector/graph) | 完成 |
| **Go 传输层** | http.go (完整 REST + 校验), grpc.go (gRPC 服务) | 完成 |
| **Go 入口** | api-gateway/main.go, migrate/main.go (golang-migrate) | 完成 |
| **Python 领域模型** | domain.py (Pydantic models) | 完成 |
| **Python 图谱** | engine.py (extract→resolve→relate→persist), neo4j_repo.py, extractor.py (spaCy+GLiNER) | 完成 |
| **Python 嵌入** | service.py, milvus_repo.py, model.py (BGE-M3) | 完成 |
| **Python 流水线** | pipeline.py, worker.py (NATS subscriber) | 完成 |
| **数据库** | migrations/001_initial.sql (pgvector, RLS, FTS) | 完成 |
| **部署** | deploy/docker-compose.yml, Dockerfile (multi-stage), deploy/k8s/*.yaml | 完成 |
| **CI** | .github/workflows/ci.yml (6 jobs) | 完成 |
| **API 文档** | docs/openapi.yaml | 完成 |
| **测试** | Go unit tests, Python unit tests (60+), E2E test script | 完成 |

### 依赖要求

- Go 1.23+ (`go mod tidy` 需要生成 go.sum)
- Python 3.12+ (`pip install -e py/`)
- Docker & Docker Compose (本地开发基础设施)

### 快速启动

```bash
make dev-up          # 启动 PostgreSQL, Redis, NATS, MinIO, Neo4j, Milvus, etcd
make db-migrate      # 运行 001_initial.sql
go run ./cmd/api-gateway  # 启动 API 服务 (HTTP :8080, gRPC :8081)
# 另一终端:
python -m knowkeep.ai.worker  # 启动 AI Worker (Python)
```

### E2E 数据流验证

```bash
# 创建知识
curl -X POST http://localhost:8080/api/v1/atoms \
  -H 'Content-Type: application/json' \
  -d '{"user_id":"00000000-0000-0000-0000-000000000001","atom_type":"note","title":"Hello","content_plaintext":"test"}'

# 搜索
curl "http://localhost:8080/api/v1/atoms/search?q=test"

# E2E 全流程
bash deploy/e2e_test.sh
```