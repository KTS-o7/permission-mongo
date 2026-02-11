# Permission Mongo Python SDK

This directory contains the Python SDK for Permission Mongo.

## Installation

```bash
pip install permission-mongo
```

## Usage

```python
from permission_mongo import PermissionMongo

client = PermissionMongo(
    url="http://localhost:8080",
    api_key="your-api-key"
)

# Query with automatic permission filtering
users = client.find("users", {"status": "active"})

# Insert with permission checks
user_id = client.insert("users", {"name": "John", "email": "john@example.com"})
```

## Development

This SDK is a placeholder. Implementation coming soon.
