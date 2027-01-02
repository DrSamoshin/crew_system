-- What /architect reads of production: statistics of the server, no rows of the product. Run with psql.
\pset pager off

\echo '== Statistics are kept since'
SELECT stats_reset FROM pg_stat_statements_info;
SELECT stats_reset FROM pg_stat_database WHERE datname = current_database();

\echo '== Queries that took the most time'
SELECT calls, round(total_exec_time::numeric) AS total_ms, round(mean_exec_time::numeric, 1) AS mean_ms,
       round(max_exec_time::numeric) AS max_ms, rows, shared_blks_read AS disk_blocks, shared_blks_hit AS cached_blocks,
       left(regexp_replace(query, '\s+', ' ', 'g'), 300) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
ORDER BY total_exec_time DESC
LIMIT 25;

\echo '== The slowest on average'
SELECT calls, round(mean_exec_time::numeric, 1) AS mean_ms, round(max_exec_time::numeric) AS max_ms,
       left(regexp_replace(query, '\s+', ' ', 'g'), 300) AS query
FROM pg_stat_statements
WHERE dbid = (SELECT oid FROM pg_database WHERE datname = current_database())
ORDER BY mean_exec_time DESC
LIMIT 25;

\echo '== Tables: size and full reads'
SELECT relname AS "table", pg_size_pretty(pg_total_relation_size(relid)) AS size, n_live_tup AS live_rows,
       n_dead_tup AS dead_rows, seq_scan AS full_reads, seq_tup_read AS rows_in_full_reads, idx_scan AS index_reads,
       greatest(last_analyze, last_autoanalyze) AS analyzed
FROM pg_stat_user_tables
ORDER BY seq_tup_read DESC
LIMIT 40;

\echo '== Indexes never used, unique ones apart'
SELECT s.relname AS "table", s.indexrelname AS "index", pg_size_pretty(pg_relation_size(s.indexrelid)) AS size
FROM pg_stat_user_indexes s
JOIN pg_index i ON i.indexrelid = s.indexrelid
WHERE s.idx_scan = 0 AND NOT i.indisunique
ORDER BY pg_relation_size(s.indexrelid) DESC;

\echo '== Foreign keys no whole index leads with'
SELECT c.conrelid::regclass AS "table", c.conname AS foreign_key, pg_get_constraintdef(c.oid) AS definition,
       t.n_live_tup AS live_rows
FROM pg_constraint c
JOIN pg_stat_user_tables t ON t.relid = c.conrelid
WHERE c.contype = 'f'
  AND NOT EXISTS (
      SELECT 1 FROM pg_index i
      WHERE i.indrelid = c.conrelid AND i.indisvalid AND i.indpred IS NULL
        AND (i.indkey::int2[])[0:cardinality(c.conkey) - 1] @> c.conkey)
ORDER BY t.n_live_tup DESC;
