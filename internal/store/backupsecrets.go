package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
)

// StripSecretsIn empties the task passwords of the database file at path and
// drops its sign-in, for a backup snapshot that goes without its secrets. It
// returns the tasks that had a password. The file is rebuilt, so neither
// stays behind on a free page. It is never the live database.
func StripSecretsIn(path string) ([]string, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	rows, err := db.Query(`SELECT id FROM tasks WHERE password != '' OR download_password != '' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
	}
	for _, stmt := range []string{
		`PRAGMA secure_delete = ON`,
		`UPDATE tasks SET password = '', download_password = '' WHERE password != '' OR download_password != ''`,
		`DROP TABLE IF EXISTS ` + SignInTable,
		`VACUUM`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			return nil, fmt.Errorf("store: StripSecretsIn: %w", err)
		}
	}
	return ids, nil
}

// TasksWithPasswords lists the tasks that keep an archive or a download
// password.
func (s *Store) TasksWithPasswords() ([]string, error) {
	rows, err := s.db.Query(`SELECT id FROM tasks WHERE password != '' OR download_password != '' ORDER BY id`)
	if err != nil {
		return nil, fmt.Errorf("store: TasksWithPasswords: %w", err)
	}
	ids, err := scanIDs(rows)
	if err != nil {
		return nil, fmt.Errorf("store: TasksWithPasswords: %w", err)
	}
	return ids, nil
}

// KeepPasswordsFrom gives each task here without a password the passwords of
// the same task in the database at path, the store a restore of a backup made
// without them is about to replace. Both are sealed with the same key, the
// running instance's, so the values move as they are.
func (s *Store) KeepPasswordsFrom(path string) error {
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if _, err := s.db.Exec(`ATTACH DATABASE ? AS source`, path); err != nil {
		return fmt.Errorf("store: KeepPasswordsFrom: %w", err)
	}
	defer s.db.Exec(`DETACH DATABASE source`) //nolint:errcheck // the connection closes with the store
	_, err := s.db.Exec(`UPDATE main.tasks SET
	   password = (SELECT l.password FROM source.tasks l WHERE l.id = main.tasks.id),
	   download_password = (SELECT l.download_password FROM source.tasks l WHERE l.id = main.tasks.id)
	 WHERE password = '' AND download_password = ''
	   AND EXISTS (SELECT 1 FROM source.tasks l WHERE l.id = main.tasks.id AND (l.password != '' OR l.download_password != ''))`)
	if err != nil {
		return fmt.Errorf("store: KeepPasswordsFrom: %w", err)
	}
	return nil
}

func scanIDs(rows *sql.Rows) ([]string, error) {
	defer rows.Close()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}
