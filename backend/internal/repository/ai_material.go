package repository

// Deliberately narrower than the admin project DTO. The extra row is only
// used to detect truncation. Do not fetch contacts, costs or long HTML.
type AIProjectMaterial struct {
	ID                                  uint64
	Name, Country, Tagline, TargetCrowd string
}

func (r *AIRepo) CategoryMaterials(id uint64, limit int) ([]AIProjectMaterial, bool, error) {
	var count int64
	if err := r.db.Table("project_categories").Where("id = ?", id).Count(&count).Error; err != nil || count == 0 {
		return nil, false, err
	}
	var rows []AIProjectMaterial
	err := r.db.Table("projects p").Select("p.id,p.name,p.country,p.tagline,p.target_crowd").
		Joins("JOIN project_category_memberships m ON m.project_id=p.id").
		Where("m.category_id=? AND p.status=1 AND p.deleted_at IS NULL", id).
		Order("m.sort_order ASC, m.project_id ASC").Limit(limit + 1).Scan(&rows).Error
	return rows, true, err
}
