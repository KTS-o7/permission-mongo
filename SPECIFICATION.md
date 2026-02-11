# Permission Mongo - RBAC-Powered CRUD Service

> A complete Backend-as-a-Service with fine-grained access control for MongoDB

**Version:** 3.2.0  
**Status:** Draft  
**Last Updated:** February 2026

---

## Table of Contents

1. [Overview](#1-overview)
2. [Architecture](#2-architecture)
3. [Configuration Files](#3-configuration-files)
4. [Schema Definition](#4-schema-definition)
5. [Policy Definition](#5-policy-definition)
6. [Hooks Definition](#6-hooks-definition)
7. [Expression Language](#7-expression-language)
8. [Hierarchy System](#8-hierarchy-system)
9. [Versioning System](#9-versioning-system)
10. [Audit Logging](#10-audit-logging)
11. [Storage Layout](#11-storage-layout)
12. [API Specification](#12-api-specification)
13. [Authentication](#13-authentication)
14. [Caching Strategy](#14-caching-strategy)
15. [Python SDK](#15-python-sdk)
16. [Performance](#16-performance)
17. [Scalability & Data Lifecycle](#17-scalability--data-lifecycle)
18. [Implementation Plan](#18-implementation-plan)

---

## 1. Overview

### 1.1 What is Permission Mongo?

Permission Mongo is a **complete CRUD service** that sits between your application and MongoDB, providing:

- **10+ REST endpoints** for all CRUD operations
- **Fine-grained RBAC** with hierarchical permissions
- **Schema validation** with types, constraints, and relationships
- **Computed fields** (virtual and stored)
- **Document versioning** with full history and restore
- **Audit logging** with configurable storage
- **Hooks** with external HTTP call support
- **Full aggregation pipelines** with automatic RBAC filtering
- **JWT authentication**
- **Cursor-based pagination**

### 1.2 Key Features

| Feature | Description |
|---------|-------------|
| **Zero backend code** | Define schema + policy in YAML, get full API |
| **Works with existing data** | No schema migration required |
| **Hierarchical RBAC** | Manager sees subordinates' data automatically |
| **Full ODM features** | Computed fields, hooks, validation, relationships |
| **Document versioning** | Full/diff history, restore any version |
| **Audit logging** | Configurable: MongoDB, webhook, or both |
| **Aggregation support** | Full pipeline with automatic permission filters |
| **Multi-tenant** | Tenant isolation using your existing fields |
| **High performance** | Redis caching, < 20ms response times |
| **Scalable by design** | 50M+ docs/collection, data lifecycle management |

### 1.3 Technology Stack

| Component | Choice | Rationale |
|-----------|--------|-----------|
| **Language** | Go 1.21+ | Performance, single binary |
| **HTTP Server** | fasthttp | 10x faster than net/http |
| **Cache** | Redis | Hierarchy + policy caching |
| **Auth** | JWT (RS256/HS256) | Industry standard |
| **Config** | YAML | Human-readable, version-controllable |

### 1.4 Use Cases

- **SaaS applications** - Multi-tenant with complex permissions
- **Internal tools** - Quick API for admin dashboards
- **Mobile backends** - REST API for iOS/Android
- **Microservices** - Centralized data access layer
- **Rapid prototyping** - Schema to API in minutes

---

## 2. Architecture

### 2.1 System Architecture

```
┌─────────────────────────────────────────────────────────────────────┐
│                           Clients                                    │
│          (Web App, Mobile App, FastAPI, External Services)           │
└───────────────────────────────────┬─────────────────────────────────┘
                                    │ HTTPS + JWT
                                    ▼
┌─────────────────────────────────────────────────────────────────────┐
│                    Permission Mongo Service                          │
│                                                                      │
│  ┌────────────────────────────────────────────────────────────────┐ │
│  │                      Configuration                             │ │
│  │  ┌───────────┐ ┌───────────┐ ┌───────────┐ ┌───────────────┐  │ │
│  │  │schema.yml │ │policy.yml │ │ hooks.yml │ │ server.yml    │  │ │
│  │  │           │ │           │ │           │ │               │  │ │
│  │  │• Types    │ │• Roles    │ │• pre/post │ │• Storage      │  │ │
│  │  │• Computed │ │• Policies │ │• Webhooks │ │• Audit config │  │ │
│  │  │• Indexes  │ │• Hierarchy│ │• Validate │ │• Cache TTLs   │  │ │
│  │  │• Version  │ │• Actions  │ │           │ │• Auth config  │  │ │
│  │  └───────────┘ └───────────┘ └───────────┘ └───────────────┘  │ │
│  └────────────────────────────────────────────────────────────────┘ │
│                                                                      │
│  ┌────────────────────────────────────────────────────────────────┐ │
│  │                      REST API Layer                            │ │
│  │                                                                │ │
│  │  Single Document         Batch Operations        Queries       │ │
│  │  ┌────────────────┐     ┌────────────────┐     ┌────────────┐ │ │
│  │  │POST /:coll     │     │POST /:coll/batch│    │GET /:coll  │ │ │
│  │  │GET  /:coll/:id │     │PUT  /:coll/batch│    │POST /:coll/│ │ │
│  │  │PUT  /:coll/:id │     │DEL  /:coll/batch│    │  aggregate │ │ │
│  │  │DEL  /:coll/:id │     └────────────────┘     │POST /:coll/│ │ │
│  │  └────────────────┘                            │  count     │ │ │
│  │                                                └────────────┘ │ │
│  │  Versioning                                                   │ │
│  │  ┌────────────────────────────────────────────────────────┐   │ │
│  │  │ GET  /:coll/:id/versions                               │   │ │
│  │  │ GET  /:coll/:id/versions/:v                            │   │ │
│  │  │ GET  /:coll/:id/diff/:v1/:v2                           │   │ │
│  │  │ POST /:coll/:id/restore/:v                             │   │ │
│  │  └────────────────────────────────────────────────────────┘   │ │
│  └────────────────────────────────────────────────────────────────┘ │
│                                                                      │
│  ┌────────────────────────────────────────────────────────────────┐ │
│  │                        Core Engine                             │ │
│  │                                                                │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐ │ │
│  │  │ JWT Auth     │  │ RBAC Engine  │  │ Schema Validator     │ │ │
│  │  │ • Validate   │  │ • Policies   │  │ • Type checking      │ │ │
│  │  │ • Extract    │  │ • Hierarchy  │  │ • Constraints        │ │ │
│  │  │   user ctx   │  │ • $subord.   │  │ • References         │ │ │
│  │  └──────────────┘  └──────────────┘  └──────────────────────┘ │ │
│  │                                                                │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐ │ │
│  │  │ Query Builder│  │ Computed     │  │ Hook Executor        │ │ │
│  │  │ • Filters    │  │ Fields       │  │ • Sync/Async         │ │ │
│  │  │ • Projection │  │ • Virtual    │  │ • HTTP calls         │ │ │
│  │  │ • Pagination │  │ • Stored     │  │ • Conditions         │ │ │
│  │  │ • Aggregation│  │ • Recompute  │  │                      │ │ │
│  │  └──────────────┘  └──────────────┘  └──────────────────────┘ │ │
│  │                                                                │ │
│  │  ┌──────────────┐  ┌──────────────┐  ┌──────────────────────┐ │ │
│  │  │ Version      │  │ Audit Logger │  │ Field Mask           │ │ │
│  │  │ Manager      │  │ • MongoDB    │  │ • Email              │ │ │
│  │  │ • Snapshot   │  │ • Webhook    │  │ • Phone              │ │ │
│  │  │ • Diff       │  │ • Stdout     │  │ • Partial            │ │ │
│  │  │ • Restore    │  │              │  │                      │ │ │
│  │  └──────────────┘  └──────────────┘  └──────────────────────┘ │ │
│  └────────────────────────────────────────────────────────────────┘ │
└──────────────────────────────────┬──────────────────────────────────┘
                                   │
                   ┌───────────────┴───────────────┐
                   ▼                               ▼
          ┌───────────────┐               ┌───────────────┐
          │    Redis      │               │   MongoDB     │
          │               │               │               │
          │ • Policies    │               │ • App Data    │
          │ • Hierarchy   │               │ • _pm_versions│
          │ • Rate limits │               │ • _pm_audit   │
          └───────────────┘               │ • _pm_hier    │
                                          └───────────────┘
```

### 2.2 Project Structure

```
permission-mongo/
├── cmd/
│   ├── server/main.go              # Main server entry point
│   └── pmctl/main.go               # CLI tool
├── pkg/
│   ├── api/
│   │   ├── server.go               # fasthttp server
│   │   ├── router.go               # Route definitions
│   │   ├── handlers_crud.go        # CRUD handlers
│   │   ├── handlers_batch.go       # Batch handlers
│   │   ├── handlers_query.go       # List/aggregate handlers
│   │   ├── handlers_version.go     # Version history handlers
│   │   └── middleware.go           # Auth, logging, recovery
│   ├── auth/
│   │   ├── jwt.go                  # JWT validation
│   │   └── context.go              # User context extraction
│   ├── config/
│   │   ├── schema.go               # Schema parsing
│   │   ├── policy.go               # Policy parsing
│   │   ├── hooks.go                # Hooks parsing
│   │   ├── server.go               # Server config parsing
│   │   └── loader.go               # Config file loader
│   ├── schema/
│   │   ├── validator.go            # Document validation
│   │   ├── types.go                # Type definitions
│   │   └── computed.go             # Computed field evaluation
│   ├── rbac/
│   │   ├── engine.go               # Permission engine
│   │   ├── evaluator.go            # Condition evaluation
│   │   ├── compiler.go             # Expression → MongoDB
│   │   └── fields.go               # Field projection/masking
│   ├── hierarchy/
│   │   ├── resolver.go             # Subordinate lookups
│   │   ├── sync.go                 # Hierarchy sync
│   │   └── closure.go              # Transitive closure
│   ├── version/
│   │   ├── manager.go              # Version management
│   │   ├── snapshot.go             # Full snapshot logic
│   │   ├── diff.go                 # Diff calculation
│   │   └── restore.go              # Restore logic
│   ├── audit/
│   │   ├── logger.go               # Audit log interface
│   │   ├── mongodb.go              # MongoDB storage
│   │   ├── webhook.go              # Webhook shipping
│   │   └── stdout.go               # Console output
│   ├── query/
│   │   ├── builder.go              # Query construction
│   │   ├── aggregation.go          # Pipeline building
│   │   └── pagination.go           # Cursor pagination
│   ├── hooks/
│   │   ├── executor.go             # Hook execution
│   │   ├── http.go                 # HTTP call handling
│   │   └── actions.go              # Built-in actions
│   ├── store/
│   │   └── mongo.go                # MongoDB operations
│   └── cache/
│       ├── redis.go                # Redis client
│       └── keys.go                 # Cache key patterns
├── sdk/
│   └── python/
│       ├── permission_mongo/
│       │   ├── __init__.py
│       │   ├── client.py           # Async client
│       │   ├── models.py           # Request/response models
│       │   └── fastapi.py          # FastAPI integration
│       └── setup.py
├── config/
│   ├── schema.yml                  # Example schema
│   ├── policy.yml                  # Example policy
│   ├── hooks.yml                   # Example hooks
│   └── server.yml                  # Server configuration
├── examples/
│   └── fastapi-app/
├── docker/
│   ├── Dockerfile
│   └── docker-compose.yml
├── go.mod
├── go.sum
└── Makefile
```

### 2.3 Request Flow

```
┌─────────────────────────────────────────────────────────────────────┐
│                         Request Flow                                 │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│  1. Client sends request                                            │
│     PUT /orders/order-123 { "status": "shipped" }                   │
│     Authorization: Bearer <jwt>                                      │
│                               │                                      │
│                               ▼                                      │
│  2. JWT Authentication                                              │
│     • Validate signature                                            │
│     • Extract: user_id, tenant_id, roles                            │
│     • Build AuthContext                                             │
│                               │                                      │
│                               ▼                                      │
│  3. RBAC Check                                                      │
│     • Load policy (from cache)                                      │
│     • Check: can user.roles do "update" on "orders"?                │
│     • If denied → 403 Forbidden                                     │
│                               │                                      │
│                               ▼                                      │
│  4. Load Existing Document                                          │
│     • Fetch current state for versioning                            │
│     • Check document-level permission (when clause)                 │
│                               │                                      │
│                               ▼                                      │
│  5. Schema Validation                                               │
│     • Type checking                                                 │
│     • Constraints (min, max, enum)                                  │
│     • Immutable field check                                         │
│                               │                                      │
│                               ▼                                      │
│  6. Pre-Update Hooks                                                │
│     • Validation rules                                              │
│     • Field transformations                                         │
│     • HTTP calls (sync)                                             │
│                               │                                      │
│                               ▼                                      │
│  7. Save Version Snapshot                                           │
│     • Store previous state in _pm_versions                          │
│     • Increment _version field                                      │
│                               │                                      │
│                               ▼                                      │
│  8. Compute Stored Fields                                           │
│     • Recalculate affected computed fields                          │
│     • Update updated_at timestamp                                   │
│                               │                                      │
│                               ▼                                      │
│  9. MongoDB Update                                                  │
│     • Execute update                                                │
│                               │                                      │
│                               ▼                                      │
│  10. Post-Update Hooks (async)                                      │
│      • Webhook notifications                                        │
│                               │                                      │
│                               ▼                                      │
│  11. Audit Log                                                      │
│      • Record: user, action, collection, doc_id, changes            │
│      • Ship to configured destinations                              │
│                               │                                      │
│                               ▼                                      │
│  12. Compute Virtual Fields                                         │
│      • Calculate non-stored computed fields                         │
│                               │                                      │
│                               ▼                                      │
│  13. Apply Field Projection                                         │
│      • Remove denied fields                                         │
│      • Apply masks                                                  │
│                               │                                      │
│                               ▼                                      │
│  14. Return Response                                                │
│      { "_id": "order-123", "status": "shipped", "_version": 4 }     │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
```

---

## 3. Configuration Files

Permission Mongo uses four YAML configuration files:

| File | Purpose |
|------|---------|
| `schema.yml` | Collection definitions, types, computed fields, indexes, versioning |
| `policy.yml` | Roles, permissions, access rules, hierarchy |
| `hooks.yml` | Pre/post operation hooks, HTTP calls |
| `server.yml` | Server settings, storage config, audit settings |

### 3.1 Configuration Loading

```bash
# Start server with config directory
./pm-server --config ./config

# Or specify files individually
./pm-server \
  --schema ./config/schema.yml \
  --policy ./config/policy.yml \
  --hooks ./config/hooks.yml \
  --server ./config/server.yml
```

### 3.2 Hot Reload

Config files are watched for changes. Updates apply without restart:

```bash
# Modify policy.yml
# Server detects change and reloads within 5 seconds
```

---

## 4. Schema Definition

### 4.1 Structure

```yaml
version: "1.0"

settings:
  default_tenant_field: company_id
  default_owner_field: created_by
  auto_timestamps: true
  id_type: objectId              # objectId | uuid | string

collections:
  <collection_name>:
    fields:
      <field_name>:
        type: <type>
        # ... constraints
    
    indexes:
      - fields: [field1, field2]
        unique: false
    
    access:
      tenant_field: <field>
      owner_field: <field>
    
    versioning:
      enabled: true
      mode: full                 # full | diff
      max_versions: 100
      retention_days: 365
```

### 4.2 Field Types

| Type | MongoDB Type | Example |
|------|-------------|---------|
| `string` | String | `"hello"` |
| `number` | Double | `3.14` |
| `integer` | Int32/Int64 | `42` |
| `boolean` | Boolean | `true` |
| `date` | Date | `"2026-02-06T12:00:00Z"` |
| `objectId` | ObjectId | `"507f1f77bcf86cd799439011"` |
| `uuid` | String (UUID) | `"550e8400-e29b-41d4-a716-446655440000"` |
| `array` | Array | `[1, 2, 3]` |
| `object` | Object | `{"a": 1}` |
| `any` | Any | Mixed types |

### 4.3 Field Constraints

```yaml
fields:
  name:
    type: string
    required: true              # Must be present
    min_length: 1               # Minimum string length
    max_length: 100             # Maximum string length
    pattern: "^[A-Za-z]+"       # Regex pattern
  
  email:
    type: string
    format: email               # Built-in format validation
  
  age:
    type: integer
    min: 0                      # Minimum value
    max: 150                    # Maximum value
  
  status:
    type: string
    enum: [active, inactive]    # Allowed values
    default: active             # Default value
  
  score:
    type: number
    required: false             # Optional field
  
  created_at:
    type: date
    auto: true                  # Auto-set on create
    immutable: true             # Cannot be changed
  
  updated_at:
    type: date
    auto_update: true           # Auto-update on every save
  
  category_id:
    type: string
    ref: categories             # Reference to another collection
```

### 4.4 Nested Objects and Arrays

```yaml
fields:
  address:
    type: object
    properties:
      street: { type: string, required: true }
      city: { type: string, required: true }
      zip: { type: string, pattern: "^[0-9]{5}$" }
      country: { type: string, default: "US" }
  
  tags:
    type: array
    items: { type: string }
    min_items: 0
    max_items: 10
    unique_items: true
  
  items:
    type: array
    items:
      type: object
      properties:
        product_id: { type: string, ref: products }
        quantity: { type: integer, min: 1 }
        price: { type: number, min: 0 }
```

### 4.5 Computed Fields

```yaml
fields:
  # Stored computed field (saved to DB)
  total:
    type: number
    computed:
      expr: 
        $sum:
          $map:
            input: "$items"
            as: "item"
            in: { $multiply: ["$$item.price", "$$item.quantity"] }
      store: true
      recompute_on: [items]     # Recalculate when these fields change
  
  # Virtual computed field (calculated on read)
  item_count:
    type: integer
    computed:
      expr: { $size: "$items" }
      store: false
  
  # Simple expression
  full_name:
    type: string
    computed:
      expr: { $concat: ["$first_name", " ", "$last_name"] }
      store: false
```

### 4.6 Versioning Configuration

```yaml
collections:
  orders:
    versioning:
      enabled: true
      mode: full                # "full" = complete snapshots
                                # "diff" = only changed fields
      max_versions: 100         # Keep last 100 versions
      retention_days: 365       # Or keep for 365 days
    
    fields:
      # ... fields
```

### 4.7 Indexes

```yaml
indexes:
  # Single field index
  - fields: [email]
    unique: true
  
  # Compound index
  - fields: [company_id, status]
  
  # With sort order
  - fields: [company_id, created_at]
    order: [1, -1]              # 1 = asc, -1 = desc
  
  # Text index
  - fields: [name, description]
    type: text
  
  # TTL index
  - fields: [expires_at]
    ttl: 0                      # Delete when expires_at is reached
```

---

## 5. Policy Definition

### 5.1 Structure

```yaml
version: "1.0"

roles:
  <role_name>:
    description: <string>
    inherits: [<role>, ...]

templates:
  <template_name>:
    <role>:
      actions: [...]
      when: <expression>
      fields: { ... }

policies:
  <collection>:
    <role>:
      actions: [create, read, update, delete, restore, aggregate]
      when: <expression>
      fields:
        allow: [...]
        deny: [...]
        deny_write: [...]
        mask: { ... }

defaults:
  deny_all: true
  audit_log: true
```

### 5.2 Actions

| Action | Operations |
|--------|------------|
| `create` | POST /{collection}, POST /{collection}/batch |
| `read` | GET /{collection}/{id}, GET /{collection}, versions endpoints |
| `update` | PUT /{collection}/{id}, PUT /{collection}/batch |
| `delete` | DELETE /{collection}/{id}, DELETE /{collection}/batch |
| `restore` | POST /{collection}/{id}/restore/{version} |
| `aggregate` | POST /{collection}/aggregate |

### 5.3 Field Restrictions

```yaml
policies:
  orders:
    employee:
      actions: [create, read, update]
      when: doc.company_id == user.tenant_id && doc.created_by == user.id
      fields:
        # Whitelist - only these fields returned
        allow: [_id, customer_id, items, status, total, created_at]
        
        # Blacklist - these fields hidden
        deny: [internal_cost, margin]
        
        # Cannot modify these fields
        deny_write: [created_by, company_id, status]
        
        # Mask sensitive data
        mask:
          customer_email: email     # j***@example.com
          customer_phone: phone     # +1-***-***-1234
```

### 5.4 Role Inheritance

```yaml
roles:
  viewer:
    description: "Read-only access"
  
  editor:
    inherits: [viewer]            # Gets all viewer permissions
    description: "Can edit"
  
  admin:
    inherits: [editor]            # Gets editor + viewer permissions
    description: "Full access"
```

---

## 6. Hooks Definition

### 6.1 Structure

```yaml
version: "1.0"

hooks:
  <collection>:
    pre_create: [...]
    post_create: [...]
    pre_update: [...]
    post_update: [...]
    pre_delete: [...]
    post_delete: [...]
```

### 6.2 Built-in Actions

```yaml
# Set field value
- action: set_field
  field: created_by
  value: $user.id

# Validate condition
- action: validate
  condition: $doc.quantity > 0
  error: "Quantity must be positive"

# Validate reference exists
- action: validate_ref
  field: customer_id
  collection: customers
  error: "Customer not found"

# Transform field
- action: transform
  field: email
  transform: lowercase

# HTTP webhook
- action: http
  method: POST
  url: "https://hooks.example.com/notify"
  headers:
    Authorization: "Bearer ${ENV.WEBHOOK_SECRET}"
  body:
    event: "order.created"
    order_id: $doc._id
  async: true
  timeout: 5000
  retry: 3
```

### 6.3 Context Variables

| Variable | Available In | Description |
|----------|-------------|-------------|
| `$doc` | All hooks | Current document |
| `$old` | pre_update, post_update, pre_delete | Previous state |
| `$new` | pre_update, post_update | New state |
| `$user` | All hooks | User context from JWT |
| `$now` | All hooks | Current timestamp |
| `${ENV.VAR}` | http action | Environment variable |

---

## 7. Expression Language

### 7.1 Grammar

```ebnf
expression  = or_expr ;
or_expr     = and_expr { "||" and_expr } ;
and_expr    = unary { "&&" unary } ;
unary       = "!" unary | primary ;
primary     = comparison | "(" expression ")" ;
comparison  = operand comparator operand
            | operand "in" operand
            | operand "not" "in" operand ;
comparator  = "==" | "!=" | ">" | ">=" | "<" | "<=" ;
operand     = reference | literal | array ;
reference   = ("doc" | "user") "." path ;
```

### 7.2 Special Variables

| Variable | Description |
|----------|-------------|
| `user.id` | Current user's ID |
| `user.tenant_id` | User's tenant |
| `user.roles` | User's roles |
| `user.$subordinates` | All subordinate user IDs |
| `user.$direct_reports` | Direct report user IDs |
| `user.$ancestors` | All manager user IDs |

### 7.3 Examples

```yaml
# Simple ownership
when: doc.created_by == user.id

# Manager sees subordinates
when: |
  doc.company_id == user.tenant_id &&
  (doc.created_by == user.id || doc.created_by in user.$subordinates)

# Team membership
when: user.id in doc.team_members
```

---

## 8. Hierarchy System

### 8.1 Configuration

```yaml
# In schema.yml
collections:
  users:
    hierarchy:
      user_id_field: _id
      manager_field: manager_id
```

### 8.2 Hierarchy Table

Permission Mongo maintains a `_pm_hierarchy` collection:

```javascript
// Transitive closure of reporting relationships
{ 
  tenant_id: "acme",
  user_id: "dave",
  ancestor_id: "alice",
  depth: 2
}
```

### 8.3 Sync

```bash
# Automatic via change streams
# Or manual via API
POST /_pm/hierarchy/sync
{ "user_id": "dave", "manager_id": "bob" }
```

---

## 9. Versioning System

### 9.1 Overview

Document versioning keeps a complete history of changes, enabling:
- View any previous version
- Compare versions (diff)
- Restore to any version
- Audit trail with full context

### 9.2 Version Storage

All versions are stored in a **single collection** `_pm_versions`:

```javascript
// Collection: _pm_versions
{
  _id: ObjectId("..."),
  
  // Reference to original document (never changes)
  collection: "orders",
  doc_id: "order-123",
  
  // Version info
  version: 3,
  
  // Storage mode
  mode: "full",                    // "full" or "diff"
  
  // For "full" mode: complete snapshot
  data: {
    _id: "order-123",
    status: "pending",
    total: 150,
    items: [...]
  },
  
  // For "diff" mode: only changes
  // changes: [
  //   { field: "status", op: "set", from: "draft", to: "pending" },
  //   { field: "total", op: "set", from: 100, to: 150 }
  // ],
  
  // Metadata
  tenant_id: "acme-corp",
  updated_by: "user-alice",
  updated_at: ISODate("2026-02-06T12:00:00Z"),
  
  // Optional
  change_reason: "Customer requested upgrade"
}
```

### 9.3 Main Document Changes

Documents with versioning enabled get a `_version` field:

```javascript
// orders collection
{
  _id: "order-123",              // Never changes
  status: "shipped",             // Current state
  total: 150,
  _version: 4,                   // Current version number
  updated_at: ISODate("...")
}
```

### 9.4 Storage Modes

| Mode | What's Stored | Space Usage | Restore Speed |
|------|---------------|-------------|---------------|
| `full` | Complete document snapshot | Higher | Instant |
| `diff` | Only changed fields | Lower | Requires rebuild |

**Full mode** (recommended for most cases):
```javascript
{
  mode: "full",
  data: { /* entire document */ }
}
```

**Diff mode** (for large documents with small changes):
```javascript
{
  mode: "diff",
  changes: [
    { field: "status", op: "set", from: "pending", to: "shipped" },
    { field: "notes", op: "unset" },
    { field: "tags", op: "push", value: "urgent" }
  ]
}
```

### 9.5 Retention Policies

```yaml
# In schema.yml
collections:
  orders:
    versioning:
      enabled: true
      mode: full
      
      # Keep last N versions
      max_versions: 100
      
      # OR keep for N days
      retention_days: 365
      
      # OR both (whichever triggers first)
```

### 9.6 Version API Endpoints

| Endpoint | Action | Description |
|----------|--------|-------------|
| `GET /{coll}/{id}/versions` | `read` | List all versions |
| `GET /{coll}/{id}/versions/{v}` | `read` | Get specific version |
| `GET /{coll}/{id}/diff/{v1}/{v2}` | `read` | Compare two versions |
| `POST /{coll}/{id}/restore/{v}` | `restore` | Restore to version |

### 9.7 Version API Examples

**List versions:**
```http
GET /orders/order-123/versions

Response:
{
  "data": [
    { "version": 4, "updated_by": "alice", "updated_at": "2026-02-06T14:00:00Z" },
    { "version": 3, "updated_by": "alice", "updated_at": "2026-02-06T12:00:00Z" },
    { "version": 2, "updated_by": "bob", "updated_at": "2026-02-05T10:00:00Z" },
    { "version": 1, "updated_by": "bob", "updated_at": "2026-02-04T09:00:00Z" }
  ]
}
```

**Get specific version:**
```http
GET /orders/order-123/versions/2

Response:
{
  "data": {
    "_id": "order-123",
    "status": "pending",
    "total": 100,
    "_version": 2
  },
  "metadata": {
    "updated_by": "bob",
    "updated_at": "2026-02-05T10:00:00Z"
  }
}
```

**Compare versions:**
```http
GET /orders/order-123/diff/2/4

Response:
{
  "data": {
    "from_version": 2,
    "to_version": 4,
    "changes": [
      { "field": "status", "from": "pending", "to": "shipped" },
      { "field": "total", "from": 100, "to": 150 },
      { "field": "shipped_at", "from": null, "to": "2026-02-06T14:00:00Z" }
    ]
  }
}
```

**Restore version:**
```http
POST /orders/order-123/restore/2

Response:
{
  "data": {
    "_id": "order-123",
    "status": "pending",
    "total": 100,
    "_version": 5        // New version created (not overwriting history)
  }
}
```

### 9.8 RBAC for Versions

- **Read versions:** Requires `read` action on the collection
- **Restore:** Requires explicit `restore` action

```yaml
policies:
  orders:
    admin:
      actions: [create, read, update, delete, restore, aggregate]
    
    manager:
      actions: [create, read, update, aggregate]  # No restore
    
    employee:
      actions: [create, read, update]             # No restore
```

### 9.9 Version Data Lifecycle

Versions can grow large over time. PM supports a **"build full, migrate later"** strategy:

**Phase 1: Everything in PM** (0-50M version records)
```yaml
# schema.yml - Full versioning, reasonable retention
collections:
  orders:
    versioning:
      enabled: true
      mode: full
      max_versions: 100
      retention_days: 365
```

**Phase 2: Hot/Cold Split** (50M+ version records)
```yaml
# schema.yml - Shorter retention, external archival
collections:
  orders:
    versioning:
      enabled: true
      mode: full
      max_versions: 20           # Keep recent in PM
      retention_days: 30         # 30 days hot storage
      
      # Ship to external before deletion
      archive:
        enabled: true
        webhook: "${ENV.VERSION_ARCHIVE_URL}"
        before_delete: true      # Archive before TTL cleanup
```

**Archive Webhook Payload:**
```json
POST https://your-archive-service/versions
{
  "batch_id": "ver-batch-123",
  "collection": "orders",
  "versions": [
    {
      "doc_id": "order-123",
      "version": 5,
      "data": { ... },
      "updated_by": "user-alice",
      "updated_at": "2026-01-01T00:00:00Z"
    }
  ]
}
```

---

## 10. Audit Logging

### 10.1 Overview

Audit logging tracks **who did what, when** for compliance and debugging.

### 10.2 Configuration

```yaml
# In server.yml
audit:
  # What to log
  log_reads: false              # GET operations (can be noisy)
  log_writes: true              # POST, PUT, DELETE
  log_failed: true              # Failed permission checks
  include_changes: true         # Field-level diff in logs
  
  # Storage destinations (can enable multiple)
  storage:
    # MongoDB storage
    mongodb:
      enabled: true
      collection: _pm_audit
      ttl_days: 90              # Auto-delete after 90 days
    
    # Webhook (ship to external system)
    webhook:
      enabled: false
      url: "https://logs.example.com/ingest"
      headers:
        Authorization: "Bearer ${ENV.LOG_TOKEN}"
      batch_size: 100           # Send in batches
      flush_interval_seconds: 5
    
    # Console (for development)
    stdout:
      enabled: false
      format: json              # json | text
```

### 10.3 Audit Log Schema

```javascript
// Collection: _pm_audit
{
  _id: ObjectId("..."),
  
  // Context
  tenant_id: "acme-corp",
  user_id: "user-alice",
  user_roles: ["manager"],
  
  // Action
  action: "update",             // create | read | update | delete | restore
  collection: "orders",
  doc_id: "order-123",
  doc_version: 4,               // Version after the action
  
  // Changes (if include_changes: true)
  changes: [
    { field: "status", from: "pending", to: "shipped" },
    { field: "shipped_at", from: null, to: "2026-02-06T14:00:00Z" }
  ],
  
  // Request info
  request_id: "req-abc123",     // For correlation
  ip_address: "192.168.1.1",
  user_agent: "Mozilla/5.0...",
  
  // Timing
  timestamp: ISODate("2026-02-06T14:00:00Z"),
  latency_ms: 15,
  
  // Result
  success: true,
  error: null                   // Or error message if failed
}
```

### 10.4 Audit Log Indexes

```javascript
// Created automatically
{ tenant_id: 1, timestamp: -1 }            // Recent logs by tenant
{ tenant_id: 1, user_id: 1, timestamp: -1 } // Logs by user
{ tenant_id: 1, collection: 1, doc_id: 1 }  // Logs by document
{ timestamp: 1 }, { expireAfterSeconds: X } // TTL cleanup
```

### 10.5 Webhook Payload

When webhook is enabled, logs are shipped as:

```json
POST https://logs.example.com/ingest
Content-Type: application/json

{
  "batch_id": "batch-xyz",
  "count": 25,
  "logs": [
    {
      "tenant_id": "acme-corp",
      "user_id": "user-alice",
      "action": "update",
      "collection": "orders",
      "doc_id": "order-123",
      "timestamp": "2026-02-06T14:00:00Z",
      "changes": [...]
    },
    ...
  ]
}
```

### 10.6 Audit Data Lifecycle

Audit logs grow fast at scale. PM supports progressive offloading:

**Strategy 1: TTL Only** (Simple, lossy)
```yaml
audit:
  storage:
    mongodb:
      enabled: true
      ttl_days: 90              # Auto-delete after 90 days
```

**Strategy 2: Webhook + TTL** (Recommended for compliance)
```yaml
audit:
  storage:
    mongodb:
      enabled: true
      ttl_days: 7               # Short local retention
    
    webhook:
      enabled: true             # Ship ALL logs to external
      url: "${ENV.AUDIT_SINK_URL}"
      batch_size: 500
      flush_interval_seconds: 10
      retry: 3
      
      # Optional: only ship, don't store locally
      # mongodb.enabled: false
```

**Strategy 3: Dual-Write with Archival** (Maximum flexibility)
```yaml
audit:
  storage:
    mongodb:
      enabled: true
      ttl_days: 30              # Hot storage for recent queries
    
    webhook:
      enabled: true
      url: "${ENV.AUDIT_ARCHIVE_URL}"  # S3, ClickHouse, BigQuery
      batch_size: 1000
      compression: gzip         # Compress batches
```

**Recommended External Sinks:**

| Sink | Best For | Retention Cost |
|------|----------|----------------|
| **ClickHouse** | Fast queries on historical data | Low |
| **S3 + Athena** | Long-term compliance archival | Very low |
| **Elasticsearch** | Full-text search on logs | Medium |
| **BigQuery** | Analytics on audit data | Low |

---

## 11. Storage Layout

### 11.1 Complete MongoDB Layout

```
MongoDB Database
│
├── orders                      ← Your application data
├── customers                   ← Your application data
├── products                    ← Your application data
├── users                       ← Your application data
│
├── _pm_versions                ← All version history (single collection)
│   Indexes:
│   - { tenant_id: 1, collection: 1, doc_id: 1, version: -1 }
│   - { updated_at: 1 } with TTL (optional)
│
├── _pm_audit                   ← Audit logs (optional)
│   Indexes:
│   - { tenant_id: 1, timestamp: -1 }
│   - { tenant_id: 1, user_id: 1, timestamp: -1 }
│   - { timestamp: 1 } with TTL
│
├── _pm_hierarchy               ← Org chart closure table
│   Indexes:
│   - { tenant_id: 1, ancestor_id: 1 }
│   - { tenant_id: 1, user_id: 1 }
│
└── _pm_policies                ← Compiled policies cache
    Indexes:
    - { tenant_id: 1 } unique
```

### 11.2 Redis Layout

```
Redis
│
├── pm:policy:{tenant_id}:compiled     ← Compiled policy (TTL: 60s)
├── pm:policy:{tenant_id}:version      ← Policy version for invalidation
│
├── pm:hier:{tenant_id}:{user_id}:subs    ← Subordinates list (TTL: 300s)
├── pm:hier:{tenant_id}:{user_id}:direct  ← Direct reports (TTL: 300s)
├── pm:hier:{tenant_id}:{user_id}:anc     ← Ancestors (TTL: 300s)
│
└── pm:schema:compiled                     ← Schema cache (TTL: 60s)
```

### 11.3 Data Flow

```
Write Operation (e.g., PUT /orders/123):

1. Load existing doc from: orders
2. Save snapshot to: _pm_versions
3. Update document in: orders
4. Write audit log to: _pm_audit (and/or webhook)
5. Invalidate cache: pm:* related keys

Read Operation (e.g., GET /orders):

1. Check cache: pm:policy:{tenant}, pm:hier:{tenant}:{user}
2. Query: orders (with RBAC filters)
3. Optionally log to: _pm_audit (if log_reads: true)
```

---

## 12. API Specification

### 12.1 Endpoints Summary

| Method | Endpoint | Description |
|--------|----------|-------------|
| `POST` | `/{collection}` | Create document |
| `GET` | `/{collection}/{id}` | Get document |
| `PUT` | `/{collection}/{id}` | Update document |
| `DELETE` | `/{collection}/{id}` | Delete document |
| `GET` | `/{collection}` | List documents |
| `POST` | `/{collection}/batch` | Batch create |
| `PUT` | `/{collection}/batch` | Batch update |
| `DELETE` | `/{collection}/batch` | Batch delete |
| `POST` | `/{collection}/aggregate` | Aggregation |
| `POST` | `/{collection}/count` | Count documents |
| `GET` | `/{collection}/{id}/versions` | List versions |
| `GET` | `/{collection}/{id}/versions/{v}` | Get version |
| `GET` | `/{collection}/{id}/diff/{v1}/{v2}` | Compare versions |
| `POST` | `/{collection}/{id}/restore/{v}` | Restore version |

### 12.2 Create Document

```http
POST /orders
Authorization: Bearer <jwt>
Content-Type: application/json

{
  "customer_id": "cust-123",
  "items": [{ "product_id": "prod-1", "quantity": 2, "price": 50 }]
}
```

**Response (201):**
```json
{
  "data": {
    "_id": "order-abc",
    "customer_id": "cust-123",
    "items": [...],
    "total": 100,
    "_version": 1,
    "created_at": "2026-02-06T12:00:00Z"
  }
}
```

### 12.3 List Documents

```http
GET /orders?status=pending&_sort=-created_at&_limit=20&_cursor=xxx
Authorization: Bearer <jwt>
```

**Response (200):**
```json
{
  "data": [...],
  "pagination": {
    "cursor": "eyJfaWQiOiJ...",
    "has_more": true,
    "total": 150
  }
}
```

### 12.4 Error Responses

```json
{
  "error": {
    "code": "FORBIDDEN",
    "message": "You don't have permission to perform this action",
    "details": {
      "action": "delete",
      "collection": "orders"
    }
  }
}
```

| Code | HTTP | Description |
|------|------|-------------|
| `UNAUTHORIZED` | 401 | Missing or invalid JWT |
| `FORBIDDEN` | 403 | Permission denied |
| `NOT_FOUND` | 404 | Document not found |
| `VALIDATION_ERROR` | 400 | Schema validation failed |
| `VERSION_NOT_FOUND` | 404 | Version doesn't exist |

---

## 13. Authentication

### 13.1 JWT Structure

```json
{
  "sub": "user-456",
  "tenant_id": "acme-corp",
  "roles": ["manager"],
  "department": "engineering",
  "iat": 1707220800,
  "exp": 1707224400
}
```

### 13.2 Configuration

```yaml
# In server.yml
auth:
  jwt:
    algorithm: RS256
    public_key_file: /etc/pm/jwt-public.pem
    issuer: "https://auth.example.com"
    audience: "permission-mongo"
```

---

## 14. Caching Strategy

### 14.1 Cache Keys

```
pm:policy:{tenant}:compiled     TTL: 60s
pm:hier:{tenant}:{user}:subs    TTL: 300s
pm:schema:compiled              TTL: 60s
```

### 14.2 Invalidation

| Event | Invalidated Keys |
|-------|------------------|
| Policy change | `pm:policy:*` |
| Hierarchy sync | `pm:hier:{tenant}:*` |
| Schema change | `pm:schema:*` |

---

## 15. Python SDK

### 15.1 Installation

```bash
pip install permission-mongo
```

### 15.2 Usage

```python
from permission_mongo import PermissionMongo

pm = PermissionMongo(base_url="http://localhost:8080/api/v1")

# CRUD
order = await pm.create("orders", {...}, token=jwt)
order = await pm.get("orders", "order-123", token=jwt)
order = await pm.update("orders", "order-123", {...}, token=jwt)
await pm.delete("orders", "order-123", token=jwt)

# List with pagination
async for page in pm.paginate("orders", filter={"status": "pending"}, token=jwt):
    for order in page["data"]:
        print(order)

# Versions
versions = await pm.list_versions("orders", "order-123", token=jwt)
old_version = await pm.get_version("orders", "order-123", 2, token=jwt)
diff = await pm.diff_versions("orders", "order-123", 1, 3, token=jwt)
restored = await pm.restore_version("orders", "order-123", 2, token=jwt)

# Aggregate
stats = await pm.aggregate("orders", pipeline=[...], token=jwt)
```

---

## 16. Performance

### 16.1 Targets

| Operation | Target |
|-----------|--------|
| Create | < 25ms |
| Get | < 10ms |
| Update (with versioning) | < 30ms |
| List (100 docs) | < 50ms |
| Version history | < 20ms |
| Restore | < 30ms |

### 16.2 Optimizations

| Technique | Impact |
|-----------|--------|
| Redis caching | 10x faster lookups |
| Single versions collection | Simpler queries, one index set |
| Async audit logging | No write latency impact |
| Connection pooling | Reduced latency |

---

## 17. Scalability & Data Lifecycle

### 17.1 Scalability Targets

Permission Mongo is designed to scale with your data:

| Dimension | Comfortable | Maximum (Single Instance) | With Sharding |
|-----------|-------------|---------------------------|---------------|
| **Docs per collection** | 10M | 50-100M | Billions |
| **Total documents** | 100M | 500M | Unlimited |
| **Collections** | 500 | 5,000+ | 10,000+ |
| **Concurrent requests** | 10k/sec | 25k/sec | 100k+/sec |
| **Users (hierarchy)** | 100k | 1M | 10M+ |
| **Version records** | 100M | 500M | Billions |
| **Audit logs** | 500M | 1B | Unlimited |

### 17.2 Performance at Scale

| Documents per Collection | Indexed Query | List (100 docs) |
|--------------------------|---------------|-----------------|
| 10K | 2-5ms | 5-10ms |
| 100K | 3-8ms | 8-15ms |
| 1M | 5-12ms | 12-25ms |
| 10M | 8-20ms | 20-40ms |
| 50M | 15-35ms | 35-70ms |
| 100M | 25-50ms | 50-100ms |

**Key insight:** Performance scales logarithmically with proper indexes. PM auto-creates optimal indexes.

### 17.3 Data Lifecycle Strategy

PM follows a **"build full, migrate later"** philosophy:

```
┌─────────────────────────────────────────────────────────────────────┐
│  Phase 1: Everything in PM                                          │
│  Scale: 0 - 100M total records                                      │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│  MongoDB:                                                            │
│  ├── {app collections}     ← All your data                          │
│  ├── _pm_versions          ← All version history                    │
│  ├── _pm_audit             ← All audit logs                         │
│  └── _pm_hierarchy         ← Org relationships                      │
│                                                                      │
│  ✓ Simple deployment                                                │
│  ✓ Single query for version history                                 │
│  ✓ Full audit trail locally                                         │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
                                │
                                │ When growth demands
                                ▼
┌─────────────────────────────────────────────────────────────────────┐
│  Phase 2: Hot/Warm/Cold Architecture                                │
│  Scale: 100M+ records                                               │
├─────────────────────────────────────────────────────────────────────┤
│                                                                      │
│  HOT (MongoDB - PM managed):                                         │
│  ├── {app collections}     ← Current data                           │
│  ├── _pm_versions          ← Last 30 days / 20 versions per doc     │
│  ├── _pm_audit             ← Last 7 days                            │
│  └── _pm_hierarchy         ← Always hot                             │
│                                                                      │
│  WARM (Your service - recent history):                              │
│  └── ClickHouse / Elasticsearch                                     │
│      ├── Versions: 30-365 days                                      │
│      └── Audit: 7-90 days                                           │
│                                                                      │
│  COLD (Your service - archival):                                    │
│  └── S3 / Glacier / BigQuery                                        │
│      ├── Versions: 365+ days                                        │
│      └── Audit: 90+ days                                            │
│                                                                      │
└─────────────────────────────────────────────────────────────────────┘
```

### 17.4 Migration Triggers

| Data Type | Migrate When | Recommended Hot Retention |
|-----------|--------------|---------------------------|
| **Versions** | >50M records OR >100GB | 20-50 versions per doc, 30-90 days |
| **Audit logs** | >100M records OR >50GB | 7-30 days |
| **Hierarchy** | >1M users | Keep all (rarely large) |

### 17.5 Resource Scaling Guide

| Scale | MongoDB | Redis | PM Instances | Est. Cost |
|-------|---------|-------|--------------|-----------|
| **Starter** (1M docs) | 4GB RAM, 50GB SSD | 512MB | 1 | $50/mo |
| **Small** (10M docs) | 8GB RAM, 100GB SSD | 1GB | 1 | $100/mo |
| **Medium** (50M docs) | 32GB RAM, 500GB SSD | 2GB | 2 | $400/mo |
| **Large** (200M docs) | 64GB RAM, 1TB SSD | 4GB | 4 | $1000/mo |
| **XL** (1B+ docs) | Sharded cluster | Redis Cluster | 8+ | $5000+/mo |

### 17.6 Scaling Architecture

**Single Instance (up to 200M docs):**
```
┌─────────────┐     ┌─────────────┐     ┌─────────────────┐
│   Clients   │────▶│ PM Server   │────▶│ MongoDB Replica │
└─────────────┘     └──────┬──────┘     └─────────────────┘
                          │
                          ▼
                   ┌─────────────┐
                   │   Redis     │
                   └─────────────┘
```

**Horizontal Scaling (200M+ docs):**
```
┌─────────────┐     ┌────────────────┐
│   Clients   │────▶│ Load Balancer  │
└─────────────┘     └───────┬────────┘
                            │
            ┌───────────────┼───────────────┐
            ▼               ▼               ▼
      ┌──────────┐    ┌──────────┐    ┌──────────┐
      │  PM #1   │    │  PM #2   │    │  PM #3   │
      └────┬─────┘    └────┬─────┘    └────┬─────┘
           │               │               │
           └───────────────┼───────────────┘
                           ▼
              ┌────────────────────────┐
              │ MongoDB Replica/Sharded │
              └────────────────────────┘
                           │
                           ▼
              ┌────────────────────────┐
              │     Redis Cluster      │
              └────────────────────────┘
```

### 17.7 Data Offloading Configuration

**Complete Example - Production Setup:**

```yaml
# server.yml
versioning:
  cleanup_interval_hours: 6       # Check retention every 6 hours
  
  archive:
    enabled: true
    webhook: "${ENV.VERSION_ARCHIVE_WEBHOOK}"
    batch_size: 1000
    before_delete: true           # Archive before TTL deletes
    retry: 3
    timeout_seconds: 30

audit:
  log_reads: false
  log_writes: true
  log_failed: true
  include_changes: true
  
  storage:
    mongodb:
      enabled: true
      ttl_days: 7                 # 7 days hot storage
    
    webhook:
      enabled: true
      url: "${ENV.AUDIT_WEBHOOK_URL}"
      headers:
        Authorization: "Bearer ${ENV.AUDIT_WEBHOOK_TOKEN}"
      batch_size: 500
      flush_interval_seconds: 5
      compression: gzip
      retry: 3

# schema.yml (per-collection overrides)
collections:
  orders:
    versioning:
      enabled: true
      mode: full
      max_versions: 20            # Keep last 20 in PM
      retention_days: 30          # 30 days in PM
  
  audit_logs:
    versioning:
      enabled: false              # Don't version audit logs
```

### 17.8 Monitoring for Scale

PM exposes metrics to know when to scale:

```
# Prometheus metrics
pm_versions_total{collection="orders"}     # Total version records
pm_versions_size_bytes{collection="orders"} # Storage used
pm_audit_total                              # Total audit records
pm_audit_size_bytes                         # Audit storage used
pm_query_latency_p99{collection="orders"}  # Query performance
pm_hierarchy_size{tenant="acme"}           # Hierarchy table size
```

**Alert thresholds:**
- `pm_versions_total > 50M` → Consider archival
- `pm_audit_total > 100M` → Enable webhook offloading
- `pm_query_latency_p99 > 100ms` → Add indexes or scale

---

## 18. Implementation Plan

### 18.1 Phase 1: Core Foundation (Week 1-2)

| Task | Hours |
|------|-------|
| Project setup | 4 |
| Config loader (schema, policy, hooks, server) | 12 |
| Schema parser + validator | 16 |
| Expression language parser | 16 |
| Expression → MongoDB compiler | 12 |
| Unit tests | 12 |

### 18.2 Phase 2: CRUD Engine (Week 2-3)

| Task | Hours |
|------|-------|
| MongoDB connection | 6 |
| RBAC engine | 16 |
| Hierarchy resolver | 12 |
| CRUD handlers | 16 |
| Field projection + masking | 8 |
| Computed fields | 12 |

### 18.3 Phase 3: Versioning + Audit (Week 3-4)

| Task | Hours |
|------|-------|
| Version manager | 12 |
| Snapshot storage | 8 |
| Diff calculation | 8 |
| Restore logic | 6 |
| Version API endpoints | 8 |
| Audit logger (MongoDB) | 8 |
| Audit logger (webhook) | 6 |

### 18.4 Phase 4: Advanced Features (Week 4-5)

| Task | Hours |
|------|-------|
| Batch operations | 12 |
| List + pagination | 12 |
| Aggregation with RBAC | 12 |
| Hooks executor | 16 |
| Redis caching | 10 |

### 18.5 Phase 5: API + SDK (Week 5-6)

| Task | Hours |
|------|-------|
| fasthttp server | 8 |
| JWT authentication | 8 |
| All REST endpoints | 12 |
| Python SDK | 16 |
| FastAPI integration | 8 |

### 18.6 Phase 6: Production (Week 6-7)

| Task | Hours |
|------|-------|
| Metrics (Prometheus) | 6 |
| Health checks | 4 |
| Docker + compose | 6 |
| Load testing | 8 |
| Documentation | 12 |

---

## Appendix A: Server Configuration

```yaml
# server.yml
version: "1.0"

server:
  host: 0.0.0.0
  port: 8080
  read_timeout: 30s
  write_timeout: 30s

mongodb:
  uri: "${ENV.MONGO_URI}"
  database: "${ENV.MONGO_DATABASE}"
  max_pool_size: 100
  min_pool_size: 10

redis:
  url: "${ENV.REDIS_URL}"
  password: "${ENV.REDIS_PASSWORD}"
  db: 0
  pool_size: 10

auth:
  jwt:
    algorithm: RS256
    public_key_file: "${ENV.JWT_PUBLIC_KEY_FILE}"
    issuer: "${ENV.JWT_ISSUER}"

audit:
  log_reads: false
  log_writes: true
  log_failed: true
  include_changes: true
  
  storage:
    mongodb:
      enabled: true
      collection: _pm_audit
      ttl_days: 90
    
    webhook:
      enabled: false
      url: "${ENV.AUDIT_WEBHOOK_URL}"
      headers:
        Authorization: "Bearer ${ENV.AUDIT_WEBHOOK_TOKEN}"
      batch_size: 100
      flush_interval_seconds: 5

cache:
  policy_ttl_seconds: 60
  hierarchy_ttl_seconds: 300
  schema_ttl_seconds: 60

versioning:
  cleanup_interval_hours: 24    # How often to run retention cleanup
  
  # Optional: Archive versions before deletion
  archive:
    enabled: false
    webhook: "${ENV.VERSION_ARCHIVE_WEBHOOK}"
    batch_size: 1000
    before_delete: true         # Archive before TTL cleanup
    retry: 3
    timeout_seconds: 30

# Scalability settings
scalability:
  # Connection limits
  max_concurrent_requests: 10000
  
  # Query limits
  max_batch_size: 1000          # Max docs per batch operation
  max_aggregation_stages: 20    # Max pipeline stages
  max_result_size: 10000        # Max docs per query response
  
  # Memory limits  
  query_memory_limit_mb: 100    # Per-query memory limit
```

---

## Appendix B: Makefile

```makefile
.PHONY: build test bench lint docker run

VERSION := $(shell git describe --tags --always)

build:
	go build -ldflags "-X main.Version=$(VERSION)" -o bin/pm-server ./cmd/server
	go build -o bin/pmctl ./cmd/pmctl

test:
	go test -v -race ./...

bench:
	go test -bench=. -benchmem ./pkg/...

lint:
	golangci-lint run

docker:
	docker build -t permissionmongo/server:$(VERSION) .

run:
	go run ./cmd/server --config ./config

clean:
	rm -rf bin/
```

---

*End of Specification*
