package repository

import (
	"gorm.io/gorm"
)

type Repository struct {
	db               *gorm.DB
	OperationLogs    *OperationLogRepo
	AI               *AIRepo
	Policies         *PolicyRepo
	Project          *ProjectRepo
	ProjectCategory  *ProjectCategoryRepo
	User             *UserRepo
	RBAC             *RBACRepo
	FAQ              *FAQRepo
	Case             *CaseRepo
	Page             *PageRepo
	Lead             *LeadRepo
	Lawyer           *LawyerRepo
	HomeConfig       *HomeConfigRepo
	Media            *MediaRepo
	Nav              *NavRepo
	Requirement      *RequirementRepo
	CostItem         *CostItemRepo
	TimelinePhase    *TimelinePhaseRepo
	CompareConfig    *CompareConfigRepo
	ProjectAdvantage *ProjectAdvantageRepo
	Milestone        *MilestoneRepo
	Testimonial      *TestimonialRepo
	PublicVersion    *PublicVersionRepo
}

// New 将所有子仓储绑定到传入的数据库连接或事务。
func New(db *gorm.DB) *Repository {
	return &Repository{
		db:               db,
		OperationLogs:    &OperationLogRepo{db: db},
		AI:               &AIRepo{db: db},
		Policies:         &PolicyRepo{db: db},
		Project:          &ProjectRepo{db: db},
		ProjectCategory:  &ProjectCategoryRepo{db: db},
		User:             &UserRepo{db: db},
		RBAC:             &RBACRepo{db: db},
		FAQ:              &FAQRepo{db: db},
		Case:             &CaseRepo{db: db},
		Page:             &PageRepo{db: db},
		Lead:             &LeadRepo{db: db},
		Lawyer:           &LawyerRepo{db: db},
		HomeConfig:       &HomeConfigRepo{db: db},
		Media:            &MediaRepo{db: db},
		Nav:              &NavRepo{db: db},
		Requirement:      &RequirementRepo{db: db},
		CostItem:         &CostItemRepo{db: db},
		TimelinePhase:    &TimelinePhaseRepo{db: db},
		CompareConfig:    &CompareConfigRepo{db: db},
		ProjectAdvantage: &ProjectAdvantageRepo{db: db},
		Milestone:        &MilestoneRepo{db: db},
		Testimonial:      &TestimonialRepo{db: db},
		PublicVersion:    &PublicVersionRepo{db: db},
	}
}

// Tx 在当前实例的连接上开启事务，回调内各仓储共享事务，回调出错时回滚。
func (r *Repository) Tx(fn func(txRepo *Repository) error) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		return fn(New(tx))
	})
}
