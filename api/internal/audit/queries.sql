-- name: InsertLog :exec
INSERT INTO audit.audit_logs (
    company_id, actor_user_id, actor_email, actor_role, actor_is_platform,
    action, entity_type, entity_id, before, after, ip, user_agent, request_id
) VALUES (
    sqlc.narg(company_id), sqlc.narg(actor_user_id), sqlc.arg(actor_email), sqlc.arg(actor_role),
    sqlc.arg(actor_is_platform), sqlc.arg(action), sqlc.arg(entity_type), sqlc.narg(entity_id),
    sqlc.narg(before), sqlc.narg(after), NULLIF(sqlc.arg(ip_address)::text, '')::inet,
    sqlc.arg(user_agent), sqlc.arg(request_id)
);

-- name: ListLogs :many
SELECT id, company_id, occurred_at, actor_user_id, actor_email, actor_role, actor_is_platform,
       action, entity_type, entity_id, before, after, COALESCE(host(ip), '')::text AS ip, user_agent, request_id
FROM audit.audit_logs
WHERE (sqlc.narg(company_id)::uuid IS NULL OR company_id = sqlc.narg(company_id))
  AND (sqlc.narg(visible_actor_id)::uuid IS NULL OR actor_user_id = sqlc.narg(visible_actor_id))
  AND (sqlc.narg(user_id)::uuid IS NULL OR actor_user_id = sqlc.narg(user_id))
  AND (sqlc.narg(action)::text IS NULL OR action = sqlc.narg(action))
  AND (sqlc.narg(entity_type)::text IS NULL OR entity_type = sqlc.narg(entity_type))
  AND (sqlc.narg(entity_id)::uuid IS NULL OR entity_id = sqlc.narg(entity_id))
  AND (sqlc.narg(from_time)::timestamptz IS NULL OR occurred_at >= sqlc.narg(from_time))
  AND (sqlc.narg(to_time)::timestamptz IS NULL OR occurred_at < sqlc.narg(to_time))
ORDER BY occurred_at DESC, id DESC
LIMIT sqlc.arg(page_size)::integer OFFSET sqlc.arg(page_offset)::bigint;
