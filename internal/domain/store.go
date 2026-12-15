package domain

// Repositories bundles every repository the migration tasks read and write.
type Repositories struct {
	MigrationTaskRepository MigrationTaskRepository
	SchemaVersionRepository SchemaVersionRepository
}

func (s *Repositories) MigrationTask() MigrationTaskRepository {
	return s.MigrationTaskRepository
}

func (s *Repositories) SchemaVersion() SchemaVersionRepository {
	return s.SchemaVersionRepository
}
