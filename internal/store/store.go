// Package store guarda no SQLite as JDKs, as configurações, o histórico de
// trocas e o registro de mudanças que o uninstall usa para desfazer tudo.
//
// O banco é só para consulta. A fonte da verdade de cada JDK é o arquivo
// release dentro da pasta dela, e as checagens de segurança nunca confiam
// só no banco.
package store

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS jdks (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  vendor          TEXT NOT NULL,
  version         TEXT NOT NULL,
  full_version    TEXT NOT NULL DEFAULT '',
  major           INTEGER NOT NULL,
  arch            TEXT NOT NULL,
  path            TEXT NOT NULL UNIQUE%s,
  source          TEXT NOT NULL CHECK (source IN ('installed','imported')),
  is_lts          INTEGER NOT NULL DEFAULT 0,
  checksum_sha256 TEXT NOT NULL DEFAULT '',
  size_bytes      INTEGER NOT NULL DEFAULT 0,
  installed_at    TEXT NOT NULL,
  last_used_at    TEXT NOT NULL DEFAULT ''
);
CREATE TABLE IF NOT EXISTS settings (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS history (
  id        INTEGER PRIMARY KEY AUTOINCREMENT,
  at        TEXT NOT NULL,
  from_path TEXT NOT NULL DEFAULT '',
  to_path   TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS changes (
  id              INTEGER PRIMARY KEY AUTOINCREMENT,
  at              TEXT NOT NULL,
  kind            TEXT NOT NULL,
  target          TEXT NOT NULL,
  scope           TEXT NOT NULL DEFAULT '',
  previous        TEXT NOT NULL DEFAULT '',
  previous_exists INTEGER NOT NULL DEFAULT 0,
  new_value       TEXT NOT NULL DEFAULT '',
  undone_at       TEXT NOT NULL DEFAULT ''
);
`

// Tipos de mudança registrados.
const (
	ChangeDirCreated      = "dir_created"
	ChangeJDKInstalled    = "jdk_installed"
	ChangeJunctionCreated = "junction_created"
	ChangeEnvSet          = "env_set"
	ChangePathAdded       = "path_added"
	ChangeShellFile       = "shell_file"
)

// JDK é uma linha da tabela jdks.
type JDK struct {
	ID          int64
	Vendor      string
	Version     string
	FullVersion string
	Major       int
	Arch        string
	Path        string
	Source      string
	IsLTS       bool
	Checksum    string
	SizeBytes   int64
	InstalledAt time.Time
	LastUsedAt  time.Time
}

// Change é uma linha da tabela changes.
type Change struct {
	ID             int64
	At             time.Time
	Kind           string
	Target         string
	Scope          string
	Previous       string
	PreviousExists bool
	NewValue       string
	UndoneAt       string
}

// Store é o banco aberto.
type Store struct {
	db        *sql.DB
	changeLog string // cópia em texto do registro de mudanças
	paths     PathCase
}

// PathCase diz se caminhos que só diferem em maiúsculas são a mesma pasta.
type PathCase int

const (
	// FoldCase: são a mesma pasta (Windows).
	FoldCase PathCase = iota
	// KeepCase: são pastas diferentes (Linux).
	KeepCase
)

// Open abre (ou cria) o banco. changeLog é o arquivo de texto que recebe
// uma cópia de cada mudança.
func Open(path, changeLog string, paths PathCase) (*Store, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(path)+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	collate := " COLLATE NOCASE"
	if paths == KeepCase {
		collate = ""
	}
	if _, err := db.Exec(fmt.Sprintf(schema, collate)); err != nil {
		db.Close()
		return nil, fmt.Errorf("criar banco: %w", err)
	}
	return &Store{db: db, changeLog: changeLog, paths: paths}, nil
}

// Close fecha o banco.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	_, _ = s.db.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	err := s.db.Close()
	s.db = nil
	return err
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339, s)
	return t
}

// AddJDK registra uma JDK. Se o caminho já existir, atualiza.
func (s *Store) AddJDK(j *JDK) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO jdks
	  (vendor, version, full_version, major, arch, path, source, is_lts, checksum_sha256, size_bytes, installed_at)
	  VALUES (?,?,?,?,?,?,?,?,?,?,?)
	  ON CONFLICT(path) DO UPDATE SET vendor=excluded.vendor, version=excluded.version,
	    full_version=excluded.full_version, major=excluded.major, arch=excluded.arch,
	    source=excluded.source, is_lts=excluded.is_lts, checksum_sha256=excluded.checksum_sha256,
	    size_bytes=excluded.size_bytes`,
		j.Vendor, j.Version, j.FullVersion, j.Major, j.Arch, filepath.Clean(j.Path), j.Source,
		boolInt(j.IsLTS), j.Checksum, j.SizeBytes, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ListJDKs devolve as JDKs (só as instaladas, ou todas).
func (s *Store) ListJDKs(includeImported bool) ([]JDK, error) {
	q := `SELECT id, vendor, version, full_version, major, arch, path, source, is_lts,
	  checksum_sha256, size_bytes, installed_at, last_used_at FROM jdks`
	if !includeImported {
		q += ` WHERE source = 'installed'`
	}
	rows, err := s.db.Query(q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []JDK
	for rows.Next() {
		var j JDK
		var lts int
		var inst, used string
		if err := rows.Scan(&j.ID, &j.Vendor, &j.Version, &j.FullVersion, &j.Major, &j.Arch,
			&j.Path, &j.Source, &lts, &j.Checksum, &j.SizeBytes, &inst, &used); err != nil {
			return nil, err
		}
		j.IsLTS = lts == 1
		j.InstalledAt = parseTime(inst)
		j.LastUsedAt = parseTime(used)
		out = append(out, j)
	}
	return out, rows.Err()
}

// DeleteJDK tira a JDK do banco.
func (s *Store) DeleteJDK(id int64) error {
	_, err := s.db.Exec(`DELETE FROM jdks WHERE id = ?`, id)
	return err
}

// TouchJDK grava a data do último uso.
func (s *Store) TouchJDK(id int64) error {
	_, err := s.db.Exec(`UPDATE jdks SET last_used_at = ? WHERE id = ?`, now(), id)
	return err
}

// Setting lê uma configuração.
func (s *Store) Setting(key string) (string, bool, error) {
	var v string
	err := s.db.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	return v, err == nil, err
}

// SetSetting grava uma configuração.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.db.Exec(`INSERT INTO settings(key, value) VALUES(?, ?)
	  ON CONFLICT(key) DO UPDATE SET value = excluded.value`, key, value)
	return err
}

// AddHistory registra uma troca de JDK.
func (s *Store) AddHistory(from, to string) error {
	_, err := s.db.Exec(`INSERT INTO history(at, from_path, to_path) VALUES(?,?,?)`, now(), from, to)
	return err
}

// RecordChange registra uma mudança no sistema e copia para o arquivo de
// texto.
func (s *Store) RecordChange(c Change) error {
	at := now()
	_, err := s.db.Exec(`INSERT INTO changes(at, kind, target, scope, previous, previous_exists, new_value)
	  VALUES(?,?,?,?,?,?,?)`, at, c.Kind, c.Target, c.Scope, c.Previous, boolInt(c.PreviousExists), c.NewValue)
	if err != nil {
		return err
	}
	if s.changeLog != "" {
		if err := os.MkdirAll(filepath.Dir(s.changeLog), 0o755); err == nil {
			if f, err := os.OpenFile(s.changeLog, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
				line := fmt.Sprintf("%s\t%s\t%s\t%s\tantes=%q (existia=%v)\tnovo=%q\n",
					at, c.Kind, c.Scope, c.Target, c.Previous, c.PreviousExists, c.NewValue)
				_, _ = f.WriteString(line)
				f.Close()
			}
		}
	}
	return nil
}

// Changes devolve as mudanças ainda não desfeitas de um tipo ("" = todas).
func (s *Store) Changes(kind string) ([]Change, error) {
	q := `SELECT id, at, kind, target, scope, previous, previous_exists, new_value, undone_at
	  FROM changes WHERE undone_at = ''`
	args := []any{}
	if kind != "" {
		q += ` AND kind = ?`
		args = append(args, kind)
	}
	q += ` ORDER BY id`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Change
	for rows.Next() {
		var c Change
		var at string
		var prevEx int
		if err := rows.Scan(&c.ID, &at, &c.Kind, &c.Target, &c.Scope, &c.Previous, &prevEx, &c.NewValue, &c.UndoneAt); err != nil {
			return nil, err
		}
		c.At = parseTime(at)
		c.PreviousExists = prevEx == 1
		out = append(out, c)
	}
	return out, rows.Err()
}

// HasChange diz se existe mudança não desfeita do tipo para o alvo.
func (s *Store) HasChange(kind, target string) (bool, error) {
	cs, err := s.Changes(kind)
	if err != nil {
		return false, err
	}
	for _, c := range cs {
		if s.samePath(c.Target, target) {
			return true, nil
		}
	}
	return false, nil
}

func (s *Store) samePath(a, b string) bool {
	a = strings.TrimRight(filepath.Clean(a), `\/`)
	b = strings.TrimRight(filepath.Clean(b), `\/`)
	if s.paths == KeepCase {
		return a == b
	}
	return strings.EqualFold(a, b)
}

// MarkUndone marca uma mudança como desfeita.
func (s *Store) MarkUndone(id int64) error {
	_, err := s.db.Exec(`UPDATE changes SET undone_at = ? WHERE id = ?`, now(), id)
	return err
}
