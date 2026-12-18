package repository

// Only published rows contribute to public list, homepage and navigation
// versions. Include identity and slug so a same-second swap also invalidates.
func (r *PublicVersionRepo) PublishedProjectsVersion() (PublicVersion, error) {
	return r.VersionFromQuery(`SELECT MAX(updated_at) AS updated_at,
		COUNT(*) + COALESCE(SUM(CRC32(JSON_ARRAY(id, slug, name, updated_at))), 0) AS count
		FROM projects WHERE status = 1 AND deleted_at IS NULL`)
}

// Start every branch from the same published project. An unknown slug and a
// withdrawn one have the same empty version, even if child records remain.
func (r *PublicVersionRepo) PublishedProjectVersion(slug string) (PublicVersion, error) {
	const query = `WITH root_project AS (
		SELECT id, updated_at FROM projects WHERE slug = ? AND status = 1 AND deleted_at IS NULL
	)
	SELECT MAX(updated_at) AS updated_at, COUNT(*) + COALESCE(SUM(dependency), 0) AS count FROM (
		SELECT updated_at, CRC32(JSON_ARRAY(id)) AS dependency FROM root_project
		UNION ALL SELECT x.updated_at, 0 FROM requirements x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM cost_items x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM timeline_phases x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM milestones x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM project_advantages x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM cases x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM testimonials x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, 0 FROM faqs x JOIN root_project p ON p.id = x.project_id WHERE x.deleted_at IS NULL
		UNION ALL SELECT x.updated_at, CRC32(x.compare_fields) FROM compare_configs x JOIN root_project p ON p.id = x.project_id
		UNION ALL SELECT peer.updated_at, CRC32(JSON_ARRAY(target.ord, peer.id, peer.slug))
			FROM root_project p JOIN compare_configs x ON p.id = x.project_id
			JOIN JSON_TABLE(x.compare_with, '$[*]' COLUMNS(ord FOR ORDINALITY, slug VARCHAR(255) PATH '$')) AS target
			JOIN projects peer ON peer.slug = CAST(target.slug AS BINARY)
			WHERE peer.status = 1 AND peer.deleted_at IS NULL
		UNION ALL SELECT GREATEST(n.created_at, a.updated_at), CRC32(JSON_ARRAY(a.id, linked.id))
			FROM root_project p JOIN project_news n ON p.id = n.project_id
			JOIN pages a ON a.id = n.page_id AND a.status = 'published' AND a.deleted_at IS NULL
			LEFT JOIN projects linked ON linked.id = a.project_id AND linked.status = 1 AND linked.deleted_at IS NULL
	) AS versions`
	return r.VersionFromQuery(query, slug)
}
