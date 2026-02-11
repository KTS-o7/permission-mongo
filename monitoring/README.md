# Monitoring Setup for Permission Mongo

This directory contains the monitoring infrastructure for Permission Mongo, including Prometheus metrics collection and Grafana dashboards.

## Quick Start

```bash
# Start the monitoring stack
docker-compose -f docker-compose.monitoring.yaml up -d

# View logs
docker-compose -f docker-compose.monitoring.yaml logs -f

# Stop the stack
docker-compose -f docker-compose.monitoring.yaml down
```

## Accessing Services

| Service | URL | Credentials |
|---------|-----|-------------|
| Prometheus | http://localhost:9090 | - |
| Grafana | http://localhost:3000 | admin / admin |
| Application Metrics | http://localhost:8080/metrics | - |

## Architecture

```
┌─────────────────┐     ┌─────────────────┐     ┌─────────────────┐
│  Permission     │────▶│   Prometheus    │────▶│    Grafana      │
│  Mongo App      │     │   (scrapes)     │     │  (visualizes)   │
│  :8080/metrics  │     │   :9090         │     │   :3000         │
└─────────────────┘     └─────────────────┘     └─────────────────┘
```

## Metrics Available

### HTTP Metrics
- `permission_mongo_http_requests_total` - Total HTTP requests by method, path, status
- `permission_mongo_http_request_duration_seconds` - Request latency histogram
- `permission_mongo_http_request_size_bytes` - Request body size
- `permission_mongo_http_response_size_bytes` - Response body size
- `permission_mongo_http_active_requests` - Currently active requests

### MongoDB Metrics
- `permission_mongo_mongo_operations_total` - Operations by collection and type
- `permission_mongo_mongo_operation_duration_seconds` - Operation latency
- `permission_mongo_mongo_errors_total` - Errors by collection and operation
- `permission_mongo_mongo_pool_size` - Connection pool size

### Cache Metrics
- `permission_mongo_cache_hits_total` - Cache hits by type (policy, hierarchy, schema)
- `permission_mongo_cache_misses_total` - Cache misses by type
- `permission_mongo_cache_operation_duration_seconds` - Cache operation latency

### RBAC Metrics
- `permission_mongo_rbac_evaluations_total` - Policy evaluations by action and result
- `permission_mongo_rbac_evaluation_duration_seconds` - Evaluation latency
- `permission_mongo_rbac_cache_size` - Cached AST expressions

### Audit Metrics
- `permission_mongo_audit_logs_total` - Audit logs by action and success
- `permission_mongo_audit_logs_dropped_total` - Dropped logs (queue full)
- `permission_mongo_audit_queue_size` - Current queue depth
- `permission_mongo_audit_batch_size` - Batch write sizes

### Server Metrics
- `permission_mongo_server_info` - Build information
- `permission_mongo_server_uptime_seconds` - Server uptime
- `permission_mongo_server_goroutines` - Active goroutines

## Alerting Rules

Alerts are defined in `alerts.yml`:

| Alert | Condition | Severity |
|-------|-----------|----------|
| HighErrorRate | >5% 5xx errors over 5m | critical |
| HighLatency | P95 latency > 500ms | warning |
| ServiceDown | Target unreachable for 1m | critical |
| HighGoroutineCount | >10,000 goroutines | warning |
| MongoDBErrors | Error rate > 1/s | warning |
| MongoDBHighLatency | P95 > 100ms | warning |
| LowCacheHitRate | <50% hit rate | warning |
| AuditQueueBacklog | Queue > 900 entries | warning |
| AuditLogsDropped | Any drops occurring | critical |

## Grafana Dashboard

The pre-built dashboard (`grafana/dashboards/permission-mongo.json`) includes:

### Overview Row
- Request rate (req/s)
- Error rate (%)
- P95 latency
- Active requests
- Goroutines
- Service status

### HTTP Metrics Row
- Request rate by method
- Request rate by status code
- Latency percentiles (P50, P90, P95, P99)
- Request rate by endpoint

### MongoDB Metrics Row
- Operations by type
- Operation latency (P95)

### Cache Metrics Row
- Cache hit rate gauge
- Hits vs misses over time

### RBAC & Audit Row
- RBAC evaluations (allowed vs denied)
- Audit queue metrics

## Configuration Files

```
monitoring/
├── prometheus.yml          # Prometheus scrape configuration
├── alerts.yml              # Alerting rules
├── grafana/
│   ├── provisioning/
│   │   ├── datasources/
│   │   │   └── prometheus.yml  # Auto-configure Prometheus datasource
│   │   └── dashboards/
│   │       └── default.yml     # Dashboard provisioning config
│   └── dashboards/
│       └── permission-mongo.json  # Pre-built dashboard
└── README.md               # This file
```

## Running Locally (Without Docker)

If running the application locally:

1. Start Prometheus:
   ```bash
   docker run -d -p 9090:9090 \
     -v $(pwd)/monitoring/prometheus.yml:/etc/prometheus/prometheus.yml \
     prom/prometheus
   ```

2. Start Grafana:
   ```bash
   docker run -d -p 3000:3000 grafana/grafana
   ```

3. Configure Grafana:
   - Add Prometheus datasource: http://host.docker.internal:9090
   - Import dashboard from `grafana/dashboards/permission-mongo.json`

## Customization

### Adding Custom Metrics

1. Define the metric in `pkg/metrics/metrics.go`:
   ```go
   var MyCustomMetric = promauto.NewCounter(
       prometheus.CounterOpts{
           Namespace: namespace,
           Name:      "my_custom_metric_total",
           Help:      "Description of my metric",
       },
   )
   ```

2. Increment it in your code:
   ```go
   metrics.MyCustomMetric.Inc()
   ```

### Modifying Scrape Interval

Edit `prometheus.yml`:
```yaml
scrape_configs:
  - job_name: 'permission-mongo'
    scrape_interval: 5s  # Change this value
```

### Adding Alert Notifications

Configure Alertmanager by adding to `docker-compose.monitoring.yaml`:
```yaml
alertmanager:
  image: prom/alertmanager
  ports:
    - "9093:9093"
  volumes:
    - ./monitoring/alertmanager.yml:/etc/alertmanager/alertmanager.yml
```

Then update `prometheus.yml`:
```yaml
alerting:
  alertmanagers:
    - static_configs:
        - targets: ['alertmanager:9093']
```

## Troubleshooting

### Prometheus not scraping
- Check target status: http://localhost:9090/targets
- Verify application is running and `/metrics` endpoint is accessible
- Check network connectivity between containers

### Missing metrics in Grafana
- Verify Prometheus datasource is configured correctly
- Check metric names match between code and dashboard queries
- Ensure sufficient time has passed for data collection

### High cardinality warnings
- Path normalization is applied in MetricsMiddleware to prevent cardinality explosion
- Avoid adding high-cardinality labels (user IDs, request IDs, etc.)
