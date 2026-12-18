package repository

// 官网保留不隶属于项目的内容；已关联的内容只随有效且已发布的项目显示。
// 条件在计数和分页前生效。后台查询及后台项目子资源不应用此条件。
const publicProjectAssociation = "(project_id IS NULL OR project_id IN (SELECT id FROM projects WHERE status = 1 AND deleted_at IS NULL))"

// 公开版本和列表遵循同一可见范围。计入关联 ID，避免同时上下架等量项目时版本不变。
func (r *PublicVersionRepo) publicAssociationVersion(table, condition string, args ...any) (PublicVersion, error) {
	return r.VersionFromQuery(`SELECT
		CAST(MAX(GREATEST(c.updated_at, COALESCE(p.updated_at, c.updated_at))) AS DATETIME(6)) AS updated_at,
		COUNT(*) + COALESCE(SUM(CRC32(JSON_ARRAY(c.id, p.id, p.name, p.slug))), 0) AS count
		FROM `+table+` c
		LEFT JOIN projects p ON p.id = c.project_id AND p.status = 1 AND p.deleted_at IS NULL
		WHERE c.deleted_at IS NULL AND (c.project_id IS NULL OR p.id IS NOT NULL)`+condition, args...)
}

func (r *PublicVersionRepo) CasesVersion() (PublicVersion, error) {
	return r.publicAssociationVersion("cases", "")
}

func (r *PublicVersionRepo) CaseVersion(slug string) (PublicVersion, error) {
	return r.publicAssociationVersion("cases", " AND c.slug = ?", slug)
}

func (r *PublicVersionRepo) FAQsVersion() (PublicVersion, error) {
	return r.publicAssociationVersion("faqs", "")
}

func (r *PublicVersionRepo) TestimonialsVersion() (PublicVersion, error) {
	return r.publicAssociationVersion("testimonials", "")
}

// 关联项目的显示字段和旧版 project_id 均应随发布状态变化。先筛选可见的
// 多对多关系，再与文章左连接，避免隐藏项目改变已发布文章的版本。
func (r *PublicVersionRepo) PagesVersion(slug *string) (PublicVersion, error) {
	const query = `SELECT MAX(a.updated_at) AS updated_at,
		COUNT(DISTINCT a.id) + COALESCE(SUM(
			IF(p.id IS NULL, 0, 1 + CRC32(JSON_ARRAY(a.id, p.id, p.name, p.slug))) +
			IF(d.id IS NULL, 0, 1 + CRC32(JSON_ARRAY(a.id, d.id)))
		), 0) AS count
		FROM pages a
		LEFT JOIN projects d ON d.id = a.project_id AND d.status = 1 AND d.deleted_at IS NULL
		LEFT JOIN (project_news n INNER JOIN projects p
			ON p.id = n.project_id AND p.status = 1 AND p.deleted_at IS NULL) ON n.page_id = a.id
		WHERE a.deleted_at IS NULL AND a.status = 'published'`
	if slug != nil {
		return r.VersionFromQuery(query+" AND a.slug = ?", *slug)
	}
	return r.VersionFromQuery(query)
}
