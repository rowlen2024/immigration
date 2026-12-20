package repository

import (
	"gorm.io/gorm"
)

type Repository struct {
	db               *gorm.DB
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

func New(db *gorm.DB) *Repository {
	SetDefaultDB(db)
	return newRepository(db)
}

// A transaction-scoped repository must never replace the default connection.
func newRepository(db *gorm.DB) *Repository {
	return &Repository{
		db:               db,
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

// Tx executes fn within a database transaction, passing a new Repository whose
// repos all share the same tx. If fn returns an error the tx is rolled back.
func (r *Repository) Tx(fn func(txRepo *Repository) error) error {
	return withTransaction(r.db, fn)
}
