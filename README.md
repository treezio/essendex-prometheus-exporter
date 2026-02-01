# Essendex Prometheus Exporter

A Prometheus exporter that scrapes the [Esendex status page](https://status.esendex.com/) and exposes service availability metrics.

## Metrics

| Metric | Type | Labels | Description |
|--------|------|--------|-------------|
| `essendex_component_status` | Gauge | `group`, `component` | Status of components (1 = operational, 0.5 = degraded, 0 = major outage) |
| `essendex_active_incidents_total` | Gauge | - | Total number of active incidents |
| `essendex_scrape_success` | Gauge | - | Whether the last scrape was successful (1 = success, 0 = failure) |
| `essendex_scrape_duration_seconds` | Gauge | - | Duration of the last scrape in seconds |

## Usage

### Binary

```bash
go build -o essendex-exporter .
./essendex-exporter
```

### Docker

```bash
docker build -t essendex-exporter .
docker run -p 9120:9120 essendex-exporter
```

### Environment Variables

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `9120` | Port to listen on |

## Endpoints

- `/metrics` - Prometheus metrics
- `/health` - Health check endpoint
- `/` - Landing page

## Prometheus Configuration

```yaml
scrape_configs:
  - job_name: 'essendex'
    static_configs:
      - targets: ['localhost:9120']
```

## Example Queries

```promql
# All components with major outages
essendex_component_status == 0

# All degraded components
essendex_component_status == 0.5

# Number of active incidents
essendex_active_incidents_total
```
