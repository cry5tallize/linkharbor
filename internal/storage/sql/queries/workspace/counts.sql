SELECT (SELECT COUNT(*) FROM notes),
(SELECT COUNT(*) FROM download_tasks WHERE state IN (1,2,3,5)),
(SELECT COUNT(*) FROM download_tasks WHERE state IN (7,8,10)),
(SELECT COUNT(*) FROM download_tasks WHERE state=6 AND finished_at_ms>=? AND finished_at_ms<?),
(SELECT COUNT(*) FROM parse_groups WHERE state IN (1,2))+(SELECT COUNT(*) FROM parse_jobs WHERE state IN (1,2));
