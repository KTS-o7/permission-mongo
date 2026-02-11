# Permission Mongo

> RBAC-powered CRUD service for MongoDB — Schema to API in minutes

[![Go Version](https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat&logo=go)](https://go.dev/)
[![Python](https://img.shields.io/badge/Python_SDK-3.9+-3776AB?style=flat&logo=python)](https://python.org/)
[![License](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

## What is Permission Mongo?

A complete **Backend-as-a-Service** that gives you:

- **REST API** — 10 endpoints for all CRUD operations
- **Fine-grained RBAC** — Role-based access with hierarchical permissions  
- **Schema validation** — Types, constraints, computed fields
- **Hooks** — Pre/post triggers with HTTP webhook support
- **Zero backend code** — Define YAML, get production API

## Quick Start

### 1. Define Schema

```yaml
# schema.yml
collections:
  orders:
    fields:
      customer_id: { type: string, required: true, ref: customers }
      items: { type: array, min_items: 1 }
      status: { type: string, enum: [draft, pending, shipped], default: draft }
      total:
        type: number
        computed:
          expr: { $sum: { $map: { input: "$items", as: "i", in: { $multiply: ["$$i.price", "$$i.qty"] }}}}
          store: true
    access:
      tenant_field: company_id
      owner_field: created_by
```

### 2. Define Permissions

```yaml
# policy.yml
roles:
  admin: {}
  manager:
    inherits: [employee]
  employee: {}

policies:
  orders:
    admin:
      actions: [create, read, update, delete]
      when: doc.company_id == user.tenant_id
    
    manager:
      actions: [create, read, update]
      when: |
        doc.company_id == user.tenant_id &&
        (doc.created_by == user.id || doc.created_by in user.$subordinates)
    
    employee:
      actions: [create, read]
      when: doc.company_id == user.tenant_id && doc.created_by == user.id
```

### 3. Run

```bash
docker run -d -p 8080:8080 \
  -v ./config:/config \
  -e MONGO_URI=mongodb://localhost:27017/mydb \
  -e REDIS_URL=redis://localhost:6379 \
  permissionmongo/server
```

### 4. Use

```bash
# Create
curl -X POST http://localhost:8080/api/v1/orders \
  -H "Authorization: Bearer <jwt>" \
  -d '{"customer_id": "cust-1", "items": [{"price": 10, "qty": 2}]}'

# List (with automatic RBAC filtering)
curl http://localhost:8080/api/v1/orders?status=pending \
  -H "Authorization: Bearer <jwt>"

# Aggregate
curl -X POST http://localhost:8080/api/v1/orders/aggregate \
  -H "Authorization: Bearer <jwt>" \
  -d '{"pipeline": [{"$group": {"_id": "$status", "count": {"$sum": 1}}}]}'
```

## Features

| Feature | Description |
|---------|-------------|
| **10 REST Endpoints** | Create, Read, Update, Delete (single + batch) + List, Aggregate, Count |
| **RBAC** | Role-based with `user.$subordinates` for hierarchy |
| **Schema Validation** | Types, required, min/max, enum, regex, refs |
| **Computed Fields** | Virtual (on read) or stored (on write) |
| **Hooks** | Pre/post with HTTP webhooks |
| **Field Masking** | Hide or mask sensitive fields per role |
| **Cursor Pagination** | Efficient pagination for large datasets |
| **JWT Auth** | RS256/HS256 with custom claims |
| **Multi-tenant** | Automatic tenant isolation |

## API Endpoints

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/{collection}` | Create document |
| `GET` | `/{collection}/{id}` | Get document |
| `PUT` | `/{collection}/{id}` | Update document |
| `DELETE` | `/{collection}/{id}` | Delete document |
| `GET` | `/{collection}` | List with filters |
| `POST` | `/{collection}/batch` | Batch create |
| `PUT` | `/{collection}/batch` | Batch update |
| `DELETE` | `/{collection}/batch` | Batch delete |
| `POST` | `/{collection}/aggregate` | Aggregation pipeline |
| `POST` | `/{collection}/count` | Count documents |

## Hierarchical Permissions

Manager automatically sees all subordinates' data:

```yaml
when: doc.created_by == user.id || doc.created_by in user.$subordinates
```

Permission Mongo maintains hierarchy automatically via the `manager_id` field in your users collection.

## Python SDK

```python
from permission_mongo import PermissionMongo

pm = PermissionMongo(base_url="http://localhost:8080/api/v1")

# Create
order = await pm.create("orders", {"customer_id": "c1", "items": [...]}, token=jwt)

# List with pagination
async for page in pm.paginate("orders", filter={"status": "pending"}, token=jwt):
    for order in page["data"]:
        print(order)

# Aggregate
stats = await pm.aggregate("orders", [
    {"$group": {"_id": "$status", "total": {"$sum": "$total"}}}
], token=jwt)
```

## Architecture

```
┌─────────────────┐     ┌─────────────────────────────────┐
│  Your App /     │────▶│    Permission Mongo Service     │
│  Mobile / Web   │     │                                 │
└─────────────────┘     │  ┌───────────┐ ┌─────────────┐  │
                        │  │ schema.yml│ │ policy.yml  │  │
                        │  └───────────┘ └─────────────┘  │
                        │                                 │
                        │  CRUD + RBAC + Hooks + Cache    │
                        └────────────────┬────────────────┘
                                         │
                         ┌───────────────┴───────────────┐
                         ▼                               ▼
                    ┌─────────┐                   ┌─────────┐
                    │  Redis  │                   │ MongoDB │
                    └─────────┘                   └─────────┘
```

## Documentation

- [Full Specification](./SPECIFICATION.md)
- [Schema Reference](./SPECIFICATION.md#4-schema-definition)
- [Policy Reference](./SPECIFICATION.md#5-policy-definition)
- [Hooks Reference](./SPECIFICATION.md#6-hooks-definition)
- [API Reference](./SPECIFICATION.md#9-api-specification)

## Examples

See [`examples/`](./examples/) directory:
- `config/` — Example schema, policy, hooks
- `fastapi-app/` — FastAPI integration example

## Development

```bash
make build      # Build server
make test       # Run tests
make docker     # Build Docker image
make run        # Run locally
```

## Roadmap

- [x] Specification v3.0
- [ ] Phase 1: Core (schema, expressions)
- [ ] Phase 2: CRUD engine
- [ ] Phase 3: Advanced (batch, aggregation, hooks)
- [ ] Phase 4: API + Python SDK
- [ ] Phase 5: Production release

## License

MIT
