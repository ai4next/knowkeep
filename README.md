# KnowKeep — 通用个人知识库平台

[![CI](https://github.com/cv70/knowkeep/actions/workflows/ci.yml/badge.svg)](https://github.com/cv70/knowkeep/actions/workflows/ci.yml)

个人知识库存储内核与 AI 引擎。作为 AI 个人知识库管家、AI 第二大脑、AI 数字分身的底层基础设施。

## 架构概览

```
                    ┌──────────────────────┐
                    │    接入层 (Adapters)  │
                    │  REST · gRPC · SDK   │
                    ├──────────────────────┤
                    │    领域层 (Domain)    │
                    │  KnowledgeAtom · KG  │
                    ├──────────────────────┤
                    │   Go Kernel          │
                    │   Python AI Engine   │
                    ├──────────────────────┤
                    │  基础设施层           │
                    │  PG · Neo4j · Milvus │
                    └──────────────────────┘
```

- **Go**: 高性能存储内核 (API Gateway, 数据摄入, 搜索路由)
- **Python**: AI 引擎 (知识图谱, 嵌入, RAG 流水线)

## 快速开始

### 前置条件

- Go 1.23+
- Python 3.12+
- Docker & Docker Compose

### 启动开发环境

```bash
# 启动所有基础设施服务
make dev-up

# 运行数据库迁移
make db-migrate

# 启动 API 服务
go run ./cmd/api-gateway
```

### 验证

```bash
# 创建一条知识
curl -X POST http://localhost:8080/api/v1/atoms \
  -H 'Content-Type: application/json' \
  -d '{
    "user_id": "00000000-0000-0000-0000-000000000001",
    "atom_type": "note",
    "title": "Hello KnowKeep",
    "content_markdown": "这是我的第一条知识"
  }'

# 查询知识列表
curl http://localhost:8080/api/v1/atoms
```

## 项目结构

```
├── cmd/                    # Go 可执行入口
│   ├── api-gateway/        # HTTP API 服务
│   └── migrate/            # 数据库迁移
├── internal/               # Go 内部包
│   ├── domain/             # 领域模型与接口
│   ├── repository/         # 数据持久化实现
│   ├── service/            # 业务逻辑
│   └── transport/          # HTTP/gRPC 传输层
├── py/                     # Python AI 引擎
│   └── knowkeep/
│       ├── graph/          # 知识图谱引擎
│       ├── embedding/      # 嵌入服务
│       └── ai/             # AI 流水线
├── proto/                  # protobuf 定义
├── migrations/             # SQL 迁移文件
├── deploy/                 # Docker Compose + Dockerfile
└── Makefile                # 常用命令
```

## 技术栈

| 类别 | 技术 |
|------|------|
| 语言 | Go 1.23, Python 3.12 |
| API | Protocol Buffers, ConnectRPC, REST |
| 数据库 | PostgreSQL 16 + pgvector, Neo4j 5, Milvus 2.5 |
| 缓存 | Redis 7 |
| 消息 | NATS 2.10 JetStream |
| 存储 | MinIO (S3 兼容) |
| AI | Qwen3, BGE-M3, spaCy, GLiNER |
| 部署 | Docker, Kubernetes, GitHub Actions |

## 开发命令

```bash
make test        # 运行 Go 测试
make py-test     # 运行 Python 测试
make lint        # Go lint
make py-lint     # Python linter
make proto       # 编译 protobuf
make dev-up      # 启动基础设施
make db-migrate  # 运行迁移
```

## License

MIT