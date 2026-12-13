# Production VPS Access

## Connection Details

| Field | Value |
|-------|-------|
| **Host** | `203.0.113.10` |
| **User** | `root` |
| **SSH Key Source** | `.github/.secrets` → `VPS_SSH_KEY` |

## Quick Access

```bash
# 1. Extract SSH key from .github/.secrets (VPS_SSH_KEY field)
# 2. Write to temp file:
cat > /tmp/vps_ssh_key << 'EOF'
<paste VPS_SSH_KEY value here>
EOF
chmod 600 /tmp/vps_ssh_key

# 3. SSH to VPS
ssh -o StrictHostKeyChecking=no -o UserKnownHostsFile=/dev/null -i /tmp/vps_ssh_key root@203.0.113.10
```

## Common Commands

```bash
# Docker logs (supervisor)
ssh -i /tmp/vps_ssh_key root@203.0.113.10 "docker logs --tail 100 demo-app"

# API application logs
ssh -i /tmp/vps_ssh_key root@203.0.113.10 "docker exec demo-app tail -100 /app/tmp/logs/api.out.log"

# Cron logs
ssh -i /tmp/vps_ssh_key root@203.0.113.10 "docker exec demo-app tail -100 /app/tmp/logs/cron.out.log"

# Supervisor status
ssh -i /tmp/vps_ssh_key root@203.0.113.10 "docker exec demo-app supervisorctl status"

# Shell into container
ssh -i /tmp/vps_ssh_key root@203.0.113.10 "docker exec -it demo-app /bin/sh"
```

## Container Info

- **Container name**: `demo-app`
- **Processes**: `api` + `cron` managed by supervisord
- **Log paths inside container**:
  - `/app/tmp/logs/api.out.log`
  - `/app/tmp/logs/cron.out.log`
